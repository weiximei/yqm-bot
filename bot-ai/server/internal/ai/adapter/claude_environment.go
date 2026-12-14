package adapter

import (
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// claudeRoutingKeys 是 Claude Code 同一连接使用的地址及认证配置，按来源整体继承。
var claudeRoutingKeys = [...]string{"ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"}

// claudeExplicitProviderKeys 表示由服务环境指定的 OAuth 或云服务登录路径。
var claudeExplicitProviderKeys = [...]string{
	"CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
}

// claudeModelKeys 是本机 Claude 用户允许继承的模型默认值。
var claudeModelKeys = [...]string{
	"ANTHROPIC_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_DEFAULT_HAIKU_MODEL",
	"CLAUDE_CODE_EFFORT_LEVEL",
}

// claudeSettingsEnvironment 为隔离的 ACP 会话带入本机用户的 Claude 连接设置。
// 只传递允许的字符串给适配器子进程。项目设置、hooks、工具许可与其他变量不参与合并。
func claudeSettingsEnvironment(env []string) []string {
	dir := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR"))
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return env
		}
		dir = filepath.Join(home, ".claude")
	}
	if !filepath.IsAbs(dir) {
		return env
	}
	file, err := os.Open(filepath.Join(dir, "settings.json"))
	if err != nil {
		return env
	}
	defer file.Close()
	return mergeClaudeSettings(env, file)
}

// mergeClaudeSettings 读取不超过 1 MiB 的用户设置。无效配置沿用适配器现有登录方式。
// 显式服务环境优先。地址或认证已由服务配置时，跳过整套文件路由与模型默认值，避免跨来源组合凭据。
func mergeClaudeSettings(env []string, reader io.Reader) []string {
	const maxSettingsBytes = 1 << 20
	keys := make(map[string]bool, len(env))
	for _, item := range env {
		key, _, _ := strings.Cut(item, "=")
		keys[strings.ToUpper(key)] = true
	}
	for _, group := range [][]string{claudeRoutingKeys[:], claudeExplicitProviderKeys[:]} {
		for _, key := range group {
			if keys[key] {
				return env
			}
		}
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxSettingsBytes+1))
	if err != nil || len(data) > maxSettingsBytes {
		return env
	}
	var settings struct {
		// Env 仅解析下方显式读取的连接与模型变量。
		Env map[string]json.RawMessage `json:"env"`
	}
	if json.Unmarshal(data, &settings) != nil {
		return env
	}
	if raw, ok := settings.Env["ANTHROPIC_BASE_URL"]; ok {
		var value string
		if json.Unmarshal(raw, &value) != nil {
			return env
		}
		address, err := url.Parse(value)
		if err != nil || address.Hostname() == "" || address.User != nil || (address.Scheme != "https" && address.Scheme != "http") {
			return env
		}
	}
	for _, group := range [][]string{claudeRoutingKeys[:], claudeModelKeys[:]} {
		for _, key := range group {
			var value string
			if !keys[key] && json.Unmarshal(settings.Env[key], &value) == nil &&
				strings.TrimSpace(value) != "" && !strings.ContainsAny(value, "\x00\r\n") {
				env = append(env, key+"="+value)
			}
		}
	}
	return env
}
