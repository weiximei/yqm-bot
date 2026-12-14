package adapter

import (
	"context"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

// maxACPPendingURLs 限制单条连接上等待用户决定或 CLI 完成通知的网页授权数量。
const maxACPPendingURLs = 16

// createURLElicitation 将当前会话的网页授权交给所属的工作台轮次，回送用户决定。
// 在本轮等待期间响应取消。浏览器只回传动作，链接和协议 ID 不随答案回传。
func (c *textACPClient) createURLElicitation(ctx context.Context, request *acp.CreateElicitationUrl) (acp.CreateElicitationResponse, error) {
	prompt := publicToolText(request.Message, 1024)
	if request.Session == nil || request.Request != nil || request.Session.SessionId == "" ||
		request.ElicitationId == "" || len(request.ElicitationId) > 256 || prompt == "" || !validACPElicitationURL(request.Url) {
		return acp.CreateElicitationResponse{}, acp.NewInvalidParams("网页授权需要当前会话、有效链接和说明")
	}
	if !c.beginURLElicitation(request.Session.SessionId, request.ElicitationId) {
		return cancelledURLElicitation(), nil
	}
	accepted := false
	defer func() {
		c.mu.Lock()
		if !accepted || c.closed {
			delete(c.urlElicitations, request.ElicitationId)
		} else {
			c.urlElicitations[request.ElicitationId] = true
		}
		c.mu.Unlock()
		c.interactions.Done()
	}()

	wait, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(c.replyContext, cancel)
	defer stop()
	answer, err := c.consent.Ask(wait, ai.NativeQuestion{
		Purpose: ai.NativeQuestionURL, Title: acpURLRequester(c.brand) + " 请求打开授权网页",
		Prompt: prompt, URL: request.Url,
	})
	if err != nil || wait.Err() != nil || c.replyContext.Err() != nil {
		return cancelledURLElicitation(), nil
	}
	switch answer.URLDecision {
	case ai.NativeURLAccept:
		accepted = true
		return acp.CreateElicitationResponse{Accept: &acp.CreateElicitationAccept{Action: string(answer.URLDecision)}}, nil
	case ai.NativeURLDecline:
		return acp.CreateElicitationResponse{Decline: &acp.CreateElicitationDecline{Action: string(answer.URLDecision)}}, nil
	default:
		return cancelledURLElicitation(), nil
	}
}

// beginURLElicitation 在有效轮次内登记一次请求，拒绝并发复用的协议 ID。
func (c *textACPClient) beginURLElicitation(session acp.SessionId, id acp.ElicitationId) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.failure != nil || c.consent == nil || c.session != session ||
		c.replyContext.Err() != nil || len(c.urlElicitations) >= maxACPPendingURLs {
		return false
	}
	if _, exists := c.urlElicitations[id]; exists {
		return false
	}
	if c.urlElicitations == nil {
		c.urlElicitations = make(map[acp.ElicitationId]bool)
	}
	c.urlElicitations[id] = false
	c.interactions.Add(1)
	return true
}

// CompleteElicitation 只确认本连接已获用户同意的请求，完成提示不含链接、凭据或协议 ID。
func (c *textACPClient) CompleteElicitation(_ context.Context, notice acp.CompleteElicitationNotification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.failure != nil || !c.urlElicitations[notice.ElicitationId] {
		return nil
	}
	delete(c.urlElicitations, notice.ElicitationId)
	c.failure = c.consent.Publish(ai.NativeEvent{Kind: ai.NativeNotice, Notice: &ai.NativeSessionNotice{
		Level: ai.NativeNoticeInfo, Title: "CLI 已确认网页授权流程结束",
	}})
	return c.failure
}

// cancelledURLElicitation 在用户取消、问题失效或轮次停止时生成协议回复。
func cancelledURLElicitation() acp.CreateElicitationResponse {
	return acp.CreateElicitationResponse{Cancel: &acp.CreateElicitationCancel{Action: string(ai.NativeURLCancel)}}
}

// validACPElicitationURL 仅允许 HTTPS 和回环开发地址。保留完整原文供用户确认。
// 含凭据、隐形字符和浏览器可能解释为路径分隔符的反斜杠一律拒绝。
func validACPElicitationURL(value string) bool {
	if len(value) > 4096 || strings.ContainsFunc(value, func(r rune) bool {
		return r == '\\' || unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}) {
		return false
	}
	target, err := url.Parse(value)
	if err != nil || target.Hostname() == "" || target.User != nil || target.Opaque != "" || strings.Contains(target.Host, "%") {
		return false
	}
	if port := target.Port(); port != "" {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return false
		}
	}
	ip, _ := netip.ParseAddr(target.Hostname())
	if !ip.IsValid() && strings.Contains(target.Hostname(), ":") {
		return false
	}
	if target.Scheme == "https" {
		return true
	}
	return target.Scheme == "http" && (strings.EqualFold(target.Hostname(), "localhost") || ip.IsLoopback())
}

// acpURLRequester 使用本机连接选定的品牌名称标明授权发起方。
func acpURLRequester(brand acpBrand) string {
	switch brand {
	case acpCodex:
		return "Codex"
	case acpClaude:
		return "Claude Code"
	case acpGoogle:
		return "Antigravity"
	default:
		return "当前外部 CLI"
	}
}
