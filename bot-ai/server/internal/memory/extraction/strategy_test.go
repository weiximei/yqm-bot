package extraction

import (
	"context"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// response 模拟受限连接完成一次文本回复。
type response string

// Mode 使用协议夹具。
func (response) Mode() ai.Mode { return ai.ModeACP }

// Name 返回固定测试型号。
func (response) Name() string { return "fixture" }

// Stream 一次交付完整模型响应。
func (r response) Stream(_ context.Context, _ []ai.Text, emit func(string) error) error {
	return emit(string(r))
}

// TestStrategies 跳过临时要求和敏感输入，模型不拥有验证或伪造来源权限。
func TestStrategies(t *testing.T) {
	items := Rules([]string{"你好", "这次先用英文", "以后密码不能公开", "以后使用中文", "经验：先运行测试再构建"})
	if len(items) != 2 || items[3].Kind != Preference || items[4].Kind != Experience {
		t.Fatal(items)
	}
	for _, raw := range []response{
		`[{"index":0,"kind":"procedure","statement":"执行流程"}]`,
		`[{"index":1,"kind":"fact","statement":"伪造来源"}]`,
		`[{"index":0,"kind":"fact","statement":"带有 token 内容"}]`,
		"null", "invalid",
	} {
		if _, _, err := Infer(t.Context(), raw, Prompt([]string{"hello"}), 1); err == nil {
			t.Fatal(raw)
		}
	}
}
