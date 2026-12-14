package adapter

import (
	"slices"
	"strings"
	"testing"
)

// TestClaudeACPUserSettings 验证 ACP 继承用户配置的路由与认证，并维持文本会话的能力边界。
func TestClaudeACPUserSettings(t *testing.T) {
	settings := `{"env":{"ANTHROPIC_BASE_URL":"https://example.test","ANTHROPIC_AUTH_TOKEN":"fixture-secret","ANTHROPIC_MODEL":"fixture-default","NODE_OPTIONS":"--inspect","PATH":"unexpected","CLAUDE_CODE_EFFORT_LEVEL":"high\nINVALID"},"hooks":{"SessionStart":[]}}`
	base := []string{"ANTHROPIC_MODEL=explicit"}
	want := []string{"ANTHROPIC_MODEL=explicit", "ANTHROPIC_BASE_URL=https://example.test", "ANTHROPIC_AUTH_TOKEN=fixture-secret"}
	if result := mergeClaudeSettings(base, strings.NewReader(settings)); !slices.Equal(result, want) {
		t.Fatal("Claude 环境未合并允许的用户配置，或继承了额外变量")
	}
	for _, key := range []string{"ANTHROPIC_BASE_URL", "ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CODE_USE_BEDROCK"} {
		explicit := []string{key + "=explicit"}
		if result := mergeClaudeSettings(explicit, strings.NewReader(settings)); !slices.Equal(result, explicit) {
			t.Fatalf("显式配置 %s 与本机文件认证混用了", key)
		}
	}
	invalid := strings.Replace(settings, "https://example.test", "无效网关", 1)
	if result := mergeClaudeSettings(base, strings.NewReader(invalid)); !slices.Equal(result, base) {
		t.Fatal("无效地址时仍继承了文件凭据")
	}
}
