package ai

// Provider 表示模型工具品牌，协议值固定且接入方式独立建模。
type Provider string

const (
	// ProviderCodex Codex 工具品牌；接入形式单独建模。
	ProviderCodex Provider = "codex"
	// ProviderClaude Claude Code。
	ProviderClaude Provider = "claude"
	// ProviderGoogle Google Antigravity 编码 Agent。
	ProviderGoogle Provider = "antigravity"
	// ProviderExternal 使用 ACP 接入的外部 Agent；每条连接的 ID 区分具体工具。
	ProviderExternal Provider = "external"
)
