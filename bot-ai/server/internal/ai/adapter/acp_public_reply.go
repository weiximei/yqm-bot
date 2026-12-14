package adapter

import (
	"context"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// maxToolTagPrefixBytes 足以覆盖已知工具帧头，限制跨增量保留的候选文本。
const maxToolTagPrefixBytes = 96

// acpPublicReply 仅在 Claude ACP 的公开文本通道使用，阻止误发协议文本进入对话正文。
// 适配器按通知顺序调用 write，正文封口后可调用 finish。
type acpPublicReply struct {
	// deliver 交付已确认的公开正文。
	deliver func(string) error
	// cancel 停止当前 ACP 请求，不取消整条 Bot 或 Agent 轮次的落库。
	cancel context.CancelFunc
	// pending 保留下一个增量才能确定的尾部，最多 maxToolTagPrefixBytes。
	pending string
}

// write 在标记跨多个通知发送时保留可能的帧头，并只转发确认安全的前文。
func (reply *acpPublicReply) write(piece string) error {
	text := reply.pending + piece
	reply.pending = ""
	public, malformed := ai.PublicToolTextPrefix(text)
	if malformed {
		reply.cancel()
		if public != "" {
			if err := reply.deliver(public); err != nil {
				return err
			}
		}
		return ai.ErrToolProtocol
	}
	if start := strings.LastIndexByte(text, '<'); start >= 0 {
		tail := text[start:]
		if len(tail) <= maxToolTagPrefixBytes && !strings.ContainsAny(tail, ">\r\n") {
			token := strings.TrimLeft(strings.TrimPrefix(tail[1:], "/"), " \t")
			if token == "" || strings.HasPrefix(token, "|") || strings.HasPrefix(token, "｜") {
				reply.pending = tail
				text = text[:start]
			}
		}
	}
	if text != "" {
		return reply.deliver(text)
	}
	return nil
}

// finish 只在文本通知封口后交付已正常完成的末尾正文。
func (reply *acpPublicReply) finish() error {
	if reply.pending == "" {
		return nil
	}
	return reply.deliver(reply.pending)
}
