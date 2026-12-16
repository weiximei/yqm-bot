package adapter

import (
	"context"
	"strings"
	"unicode"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

// RequestPermission 将当前工具提供的授权选项映射到浏览器索引，回送选项 ID 由 CLI 处理记忆范围。
func (c *textACPClient) RequestPermission(ctx context.Context, request acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	cancelled := acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeCancelled()}
	c.mu.Lock()
	if c.expectedModel != "" && !c.closed {
		c.failure = ai.ErrToolProtocol
	}
	active := c.consent != nil && c.session != "" && !c.closed && c.session == request.SessionId
	if active {
		c.interactions.Add(1)
	}
	c.mu.Unlock()
	if !active {
		return cancelled, nil
	}
	defer c.interactions.Done()
	if request.ToolCall.ToolCallId == "" || len(request.Options) > 16 || c.replyContext.Err() != nil {
		return cancelled, nil
	}

	var options []ai.NativeOption
	var ids []acp.PermissionOptionId
	seen := make(map[acp.PermissionOptionId]bool, len(request.Options))
	for _, option := range request.Options {
		if option.OptionId == "" || seen[option.OptionId] {
			return cancelled, nil
		}
		seen[option.OptionId] = true
		choice := ai.NativeOption{}
		switch option.Kind {
		case acp.PermissionOptionKindAllowOnce:
			choice.Label, choice.Permission = "允许本次", ai.NativeAllowOnce
		case acp.PermissionOptionKindRejectOnce:
			choice.Label, choice.Permission = "拒绝本次", ai.NativeRejectOnce
		case acp.PermissionOptionKindAllowAlways:
			choice.Label, choice.Permission = "以后都允许", ai.NativeAllowAlways
		case acp.PermissionOptionKindRejectAlways:
			choice.Label, choice.Permission = "以后都拒绝", ai.NativeRejectAlways
		default:
			continue
		}
		if choice.Permission == ai.NativeAllowAlways || choice.Permission == ai.NativeRejectAlways {
			// 持久决定必须保留厂商显示的范围，过长的范围不可截断后授权。
			if len(option.Name) > 1000 {
				continue
			}
			choice.Description = publicToolText(option.Name, 1024)
			if choice.Description == "" {
				continue
			}
		}
		options = append(options, choice)
		ids = append(ids, option.OptionId)
	}
	if len(options) == 0 || len(options) > 12 {
		return cancelled, nil
	}
	title, _ := request.ToolCall.Title.Value()
	title = publicToolText(title, 1024)
	if title == "" {
		return cancelled, nil
	}
	var paths []string
	if locations, ok := request.ToolCall.Locations.Value(); ok {
		for _, location := range locations[:min(3, len(locations))] {
			if path := publicToolText(location.Path, 640); path != "" {
				paths = append(paths, path)
			}
		}
	}
	wait, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(c.replyContext, cancel)
	defer stop()
	decision, err := c.consent.Ask(wait, ai.NativeQuestion{
		Purpose: ai.NativeQuestionPermission, Title: "需要你确认", Prompt: title,
		Detail: strings.Join(paths, "\n"), Options: options,
	})
	if err != nil || wait.Err() != nil || decision.Cancel || len(decision.Selected) != 1 {
		return cancelled, nil
	}
	return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeSelected(ids[decision.Selected[0]])}, nil
}

// publicToolText 只显示有界的可读标题和路径，不发送原始输入或输出。
func publicToolText(value string, limit int) string {
	text := strings.Builder{}
	for _, part := range value {
		if !unicode.IsControl(part) && !unicode.Is(unicode.Cf, part) {
			text.WriteRune(part)
		}
		if text.Len() >= limit-4 {
			break
		}
	}
	return strings.TrimSpace(text.String())
}
