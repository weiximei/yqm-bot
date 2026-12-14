package ai

import (
	"slices"
)

// CatalogID 是目录身份，与持久化的运行品牌分开，避免已有 Bot 的品牌值改变。
type CatalogID string

const (
	// CatalogCodex 复用 Codex CLI 与工作台适配器。
	CatalogCodex CatalogID = "codex"
	// CatalogClaude 复用 Claude Code CLI 与工作台适配器。
	CatalogClaude CatalogID = "claude"
	// CatalogGemini 使用独立的 Gemini CLI ACP 入口。
	CatalogGemini CatalogID = "gemini"
	// CatalogOpenCode 使用 OpenCode 原生 ACP 子命令。
	CatalogOpenCode CatalogID = "opencode"
	// CatalogCopilot 使用 Copilot CLI 的 stdio ACP。
	CatalogCopilot CatalogID = "copilot"
	// CatalogQwen 使用 Qwen Code 的 ACP 模式。
	CatalogQwen CatalogID = "qwen"
	// CatalogKimi 使用 Kimi Code CLI 的 ACP 子命令。
	CatalogKimi CatalogID = "kimi"
	// CatalogPi 使用 ACP Registry 收录的 Pi 适配器。
	CatalogPi CatalogID = "pi"
)

// CatalogTool 定义固定发行来源、可执行文件和参数，由 Go 维护，浏览器只能选择 ID。
type CatalogTool struct {
	// ID 是目录中的唯一选项。
	ID CatalogID
	// Name 是设置与默认命名连接使用的品牌显示名。
	Name string
	// Description 是目录中说明该工具用途的文字。
	Description string
	// Provider 是实际保存到 Bot 和 Agent 的现有品牌。
	Provider Provider
	// Command 是本机 CLI 的标准程序名。
	Command string
	// Package 是 npm 固定发行包。空值沿用原生安装器。
	Package string
	// Bin 是包声明的固定启动名。Pi 使用独立适配器。
	Bin string
	// Args 是所选工具公开的 stdio ACP 参数。
	Args []string
	// LoginArgs 是目录工具在临时目录内交互授权时的固定参数，空表示进入工具界面。
	LoginArgs []string
	// LoginHint 是终端授权操作说明，空表示目录没有提供授权入口。
	LoginHint string
	// Guide 是厂商或 ACP Registry 的公开文档。
	Guide string
}

// catalogTools 的顺序与 Web Figma 目录一致。Antigravity 保留在已有连接的设置中。
var catalogTools = []CatalogTool{
	{ID: CatalogCodex, Name: "Codex", Description: "OpenAI 编程 Agent", Provider: ProviderCodex, Command: "codex", Guide: "https://developers.openai.com/codex/cli/"},
	{ID: CatalogClaude, Name: "Claude Code", Description: "Anthropic 编程 Agent", Provider: ProviderClaude, Command: "claude", Guide: "https://code.claude.com/docs/en/quickstart"},
	{ID: CatalogGemini, Name: "Gemini CLI", Description: "Google Gemini 命令行 Agent", Provider: ProviderExternal, Command: "gemini", Package: "@google/gemini-cli", Bin: "gemini", Args: []string{"--acp"}, LoginHint: "按终端提示选择认证方式。已进入工具时可输入 /auth。", Guide: "https://geminicli.com/docs/cli/acp-mode/"},
	{ID: CatalogOpenCode, Name: "OpenCode", Description: "开源编程 Agent · 支持多家模型", Provider: ProviderExternal, Command: "opencode", Args: []string{"acp"}, LoginArgs: []string{"auth", "login"}, LoginHint: "在终端选择模型服务商，并按提示完成授权。", Guide: "https://opencode.ai/docs/cli/acp/"},
	{ID: CatalogCopilot, Name: "GitHub Copilot CLI", Description: "GitHub 官方 Agent", Provider: ProviderExternal, Command: "copilot", Package: "@github/copilot", Bin: "copilot", Args: []string{"--acp", "--stdio"}, LoginArgs: []string{"login"}, LoginHint: "按终端提示在浏览器中授权 GitHub Copilot。", Guide: "https://docs.github.com/en/copilot/reference/copilot-cli-reference/acp-server"},
	{ID: CatalogQwen, Name: "Qwen Code", Description: "Qwen 编程 Agent", Provider: ProviderExternal, Command: "qwen", Package: "@qwen-code/qwen-code", Bin: "qwen", Args: []string{"--acp"}, LoginHint: "按终端提示选择认证方式。已进入工具时可输入 /auth。", Guide: "https://qwenlm.github.io/qwen-code-docs/en/developers/architecture/"},
	{ID: CatalogKimi, Name: "Kimi Code CLI", Description: "Kimi 编程 Agent", Provider: ProviderExternal, Command: "kimi", Package: "@moonshot-ai/kimi-code", Bin: "kimi", Args: []string{"acp"}, LoginArgs: []string{"login"}, LoginHint: "按终端提示完成 Kimi 授权。", Guide: "https://moonshotai.github.io/kimi-code/en/guides/ides.html"},
	{ID: CatalogPi, Name: "Pi", Description: "可扩展的编程 Agent · 通过 Pi ACP 适配器接入", Provider: ProviderExternal, Command: "pi", Package: "pi-acp", Bin: "pi-acp", LoginHint: "在 Pi 中输入 /login，再选择需要授权的模型服务商。", Guide: "https://zed.dev/acp/agent/pi"},
}

// CatalogTools 返回有序工具目录。调用方可装配安装状态，不公开本地程序路径。
//
//	tools := ai.CatalogTools()
func CatalogTools() []CatalogTool { return slices.Clone(catalogTools) }

// FindCatalogTool 按受信任目录 ID 查找。未知项不能触发安装或启动。
func FindCatalogTool(id CatalogID) (CatalogTool, bool) {
	for _, tool := range catalogTools {
		if tool.ID == id {
			return tool, true
		}
	}
	return CatalogTool{}, false
}

// CatalogProgram 是 Go 确认的本机启动入口与可静态读取的版本。
type CatalogProgram struct {
	// Installed 表示已找到 CLI 或 ACP 入口，原生 Pi 可单独存在。
	Installed bool
	// Command 是可用于 ACP 的绝对程序路径，空值表示还缺适配器或运行时。
	Command string
	// Args 为结构化参数，JavaScript 入口通过 Node 运行。
	Args []string
	// Version 是本机包元数据可确认的版本，空值代表未知。
	Version string
	// NeedsNode 表示已找到 JavaScript 入口，补齐 Node.js 后即可组装命令。
	NeedsNode bool
}
