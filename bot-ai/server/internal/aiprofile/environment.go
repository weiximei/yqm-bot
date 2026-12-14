package aiprofile

import (
	"regexp"
	"strings"
)

// claudeCustomHeaders 是 Claude Code 使用的换行分隔请求头变量。
const claudeCustomHeaders = "ANTHROPIC_CUSTOM_HEADERS"

// documentedVariable 表示已明确支持的模型、认证和网关设置。
var documentedVariable = regexp.MustCompile(`^(ANTHROPIC_(API_KEY|AUTH_TOKEN|BASE_URL|MODEL|DEFAULT_(SONNET|OPUS|HAIKU)_MODEL)|OPENAI_(API_KEY|BASE_URL)|GOOGLE_(API_KEY|GEMINI_BASE_URL|VERTEX_BASE_URL|GENAI_API_VERSION)|GEMINI_API_KEY|OPENROUTER_API_KEY|DEEPSEEK_API_KEY)$`)

// variableName 限制自定义名称在 Windows 和 Unix 均可传给同一个子进程。
var variableName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,127}$`)

// runtimeVariable 保留 Go 管理的进程、路径、加载器、代理与配置作用域。
var runtimeVariable = regexp.MustCompile(`^(?:PATH$|PATHEXT$|HOME$|USERPROFILE$|APPDATA$|LOCALAPPDATA$|SYSTEMROOT$|COMSPEC$|SHELL$|ENV$|BASH_ENV$|IFS$|PROMPT_COMMAND$|(?:TMP|TEMP|TMPDIR)$|(?:NODE|NPM|PNPM|YARN|DYLD|LD|GIT|XDG|CODEX|CLAUDE|YQM|RUBY|PERL|JAVA|ANTIGRAVITY|SSH|ELECTRON|VSCODE)_|PYTHON|(?:HTTP|HTTPS|ALL|NO)_PROXY$|SSL_CERT_|REQUESTS_CA_BUNDLE$|CURL_CA_BUNDLE$|GEMINI_.*(?:PATH|SANDBOX))`)

// knownProfileVariable 区分预先核验的字段和需要用户确认的自定义变量。
func knownProfileVariable(name string) bool {
	return name == claudeCustomHeaders || documentedVariable.MatchString(name)
}

// allowsProfileVariable 允许自定义 API 别名及受信任外部 CLI 变量，禁止改变宿主管理的启动配置。
func allowsProfileVariable(name string) bool {
	if knownProfileVariable(name) {
		return true
	}
	return variableName.MatchString(name) && !runtimeVariable.MatchString(name)
}

// headerName 匹配 HTTP 字段名允许的 token 字符。
var headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

// normalizeGatewayHeaders 逐行校验请求头，规范化换行并拒绝重名或控制字符。
func normalizeGatewayHeaders(value string) (string, error) {
	lines := strings.Split(strings.ReplaceAll(value, "\r\n", "\n"), "\n")
	headers := make([]string, 0, len(lines))
	seen := make(map[string]bool)
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, content, found := strings.Cut(line, ":")
		key := strings.ToLower(strings.TrimSpace(name))
		content = strings.Trim(content, " \t")
		validValue := !strings.ContainsFunc(content, func(r rune) bool { return (r < 32 && r != '\t') || r == 127 || r > 255 })
		if !found || !headerName.MatchString(key) || seen[key] || !validValue || len(headers) >= 32 {
			return "", bad("请求头需按每行一个名称和值填写，且不能重名或包含无效字符")
		}
		seen[key] = true
		headers = append(headers, strings.TrimSpace(name)+": "+content)
	}
	return strings.Join(headers, "\n"), nil
}
