package feedback

import (
	"strings"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
)

// TestControlledExpression 严格拒绝额外字段、伪造事实、指令和不可公开内容。
func TestControlledExpression(t *testing.T) {
	f := Facts{Purpose: Ack, Preferences: persona.Default()}
	for _, s := range []string{`{}`, `{"text":"收到，我来处理。","text":"收到，我来处理。"}`, `{"text":"收到，我来处理。"}{}`, `{"text":"收到，我来处理。","tool":"shell"}`, `{"text":"收到，🙂 我来处理。"}`, `{"text":"好的，我先看看这份文档。"}`, `{"text":"已完成 80%"}`, `{"text":"https://x"}`, strings.Repeat(" ", Limit) + `{"text":"收到，我来处理。"}`} {
		if f.Validate(s) != "" {
			t.Errorf("接受了非法内容 %q", s)
		}
	}
	if f.Validate(`{"text":"收到，我来处理。"}`) == "" {
		t.Fatal("合法回执未通过")
	}
	f.Purpose, f.Stage, f.Left = MilestonePurpose, "内部名称", 3
	if strings.Contains(f.Prompt()[0].Body, f.Stage) || f.Validate(`{"text":"已完成{stage}，还有{left}项待处理。"}`) != "已完成内部名称，还有3项待处理。" || f.Validate(`{"text":"已完成{stage}，还有3项待处理。"}`) != "" {
		t.Fatal("占位符边界失效")
	}
}
