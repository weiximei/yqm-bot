package adapter

import (
	"context"
	"errors"
	"strings"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// TestClaudeReplyStopsMalformedToolText 验证内部帧在任意字符边界分片时都不会进入正文。
func TestClaudeReplyStopsMalformedToolText(t *testing.T) {
	const front = "这是已收到的正文。\n"
	for _, frame := range []string{
		"<｜｜DSML｜｜ calls>隐藏的工具内容",
		"<| | DSML | |tool_calls>隐藏的工具内容",
		"</｜DSML｜ invoke>隐藏的工具内容",
	} {
		for boundary := range frame {
			ctx, cancel := context.WithCancel(t.Context())
			var body strings.Builder
			reply := acpPublicReply{
				cancel: cancel,
				deliver: func(piece string) error {
					body.WriteString(piece)
					return nil
				},
			}
			err := reply.write(front + frame[:boundary])
			if err == nil {
				err = reply.write(frame[boundary:])
			}
			if !errors.Is(err, ai.ErrToolProtocol) || ctx.Err() == nil || body.String() != front {
				t.Errorf("分片 %q 给出 %q (%v)，取消状态 %v", frame[:boundary], body.String(), err, ctx.Err())
			}
			cancel()
		}
	}
}

// TestClaudeReplyKeepsOrdinaryMarkdown 验证普通 HTML、代码比较符号和末尾文本完整交付。
func TestClaudeReplyKeepsOrdinaryMarkdown(t *testing.T) {
	var body strings.Builder
	reply := acpPublicReply{deliver: func(piece string) error { body.WriteString(piece); return nil }}
	for _, piece := range []string{"<", "mark>普通标签</mark>，`x < y`，", "结尾 <"} {
		if err := reply.write(piece); err != nil {
			t.Fatal(err)
		}
	}
	if err := reply.finish(); err != nil || body.String() != "<mark>普通标签</mark>，`x < y`，结尾 <" {
		t.Fatalf("公开内容被改变: %q (%v)", body.String(), err)
	}
}
