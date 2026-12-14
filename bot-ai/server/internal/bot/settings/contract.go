// Package settings 定义并读写 Bot 会话的回复风格、上下文和工作目录偏好。
package settings

import (
	"errors"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// ReplyStyle 沿用 Desktop 的会话级回复风格值。
type ReplyStyle string

const (
	// StyleConcise 是缺省的简洁清晰风格。
	StyleConcise ReplyStyle = "concise"
	// StyleDetailed 要求解释细节。
	StyleDetailed ReplyStyle = "detailed"
	// StyleStructured 要求组织成清晰结构。
	StyleStructured ReplyStyle = "structured"
)

// FileAccess 是会话文件访问方式。
type FileAccess string

const (
	// FileAccessNative 为缺省策略，使用当前本机连接自己的工具和审批。
	FileAccessNative FileAccess = "native"
	// FileAccessReadOnly 保留 Claude 和 Codex ACP 的受限文本策略。
	FileAccessReadOnly FileAccess = "read-only"
)

// ErrConflict 表示待保存的设置版本或未建立的空会话已经变化。
var ErrConflict = errors.New("对话设置已变化，请重新打开后编辑")

// ConversationSettings 是本会话在后续文本聊天中使用的已保存偏好。
type ConversationSettings struct {
	// Instructions 是最多 20,000 个 UTF-16 单元的补充指令，默认空。
	Instructions string `json:"instructions"`
	// Style 是回复风格，默认简洁清晰。
	Style ReplyStyle `json:"style"`
	// Context 为 true 时读取本会话已保存的历史，默认 true。
	Context bool `json:"context"`
	// Directory 是已登记的覆盖目录。空串跟随 Bot 默认，群聊必须为空。
	Directory string `json:"directory"`
	// FileAccess 决定后续回复使用原生工具还是受限文本策略。
	FileAccess FileAccess `json:"fileAccess"`
}

// SaveConversationSettings 是浏览器提交的一份完整会话设置和对应版本。
type SaveConversationSettings struct {
	// ConversationID 是已打开的会话。空串仅用于尚无会话的 Bot。
	ConversationID string `json:"conversationId"`
	// Version 是打开侧栏时 Go 返回的版本，默认值为 0。
	Version int64 `json:"version"`
	// Settings 是要保存的完整偏好。
	Settings ConversationSettings `json:"settings"`
}

// WorkspaceChoice 是已登记的本机工作目录选项。
type WorkspaceChoice struct {
	// Name 是提供该目录的 Bot 名称。
	Name string `json:"name"`
	// Path 是该 Bot 配置里的本机目录。
	Path string `json:"path"`
}

// ConversationSettingsView 是侧栏的当前偏好、版本和连接能力。
type ConversationSettingsView struct {
	// ConversationID 是绑定会话，空串表示还未保存首会话。
	ConversationID string `json:"conversationId"`
	// Version 是独立于 Bot 配置的会话修订。
	Version int64 `json:"version"`
	// Settings 是当前偏好或默认值。
	Settings ConversationSettings `json:"settings"`
	// Workspaces 是已登记的可选目录，按工作台名称排序。
	Workspaces []WorkspaceChoice `json:"workspaces"`
	// LocalWorkspace 为 true 时本机 CLI 支持使用已登记的工作目录。
	LocalWorkspace bool `json:"localWorkspace"`
	// RestrictedTools 为 true 时可设置受限文本。群聊设置由支持该策略的成员应用。
	RestrictedTools bool `json:"restrictedTools"`
	// Mode 是服务已配置的文本连接方式，未配置时为空。
	Mode ai.Mode `json:"mode"`
	// Model 是已配置模型名，空串表示工具默认。
	Model string `json:"model"`
}

// Persisted 保存浏览器可见设置和 Go 校验过的实际路径。
type Persisted struct {
	ConversationSettings
	// VerifiedDirectory 是覆盖目录解析后的本机路径，跟随默认时为空。
	VerifiedDirectory string `json:"verifiedDirectory,omitempty"`
}

// Record 是本轮读取的偏好及其乐观锁。
type Record struct {
	Persisted
	// Version 是会话公共 revision 的当前整数版本。
	Version int64
}

// Default 启用原生工具并沿用既有的上下文和回复风格默认值。
//
//	initial := settings.Default()
func Default() ConversationSettings {
	return ConversationSettings{Style: StyleConcise, Context: true, FileAccess: FileAccessNative}
}

// ValidFileAccess 拒绝传输协议中未定义的文件访问策略。
func ValidFileAccess(value FileAccess) bool {
	return value == FileAccessNative || value == FileAccessReadOnly
}

// HasWorkspace 检查提交的选项仍属于当前 Go 可见的已登记目录。
func HasWorkspace(items []WorkspaceChoice, path string) bool {
	return slices.ContainsFunc(items, func(item WorkspaceChoice) bool { return item.Path == path })
}

// ValidStyle 拒绝传输协议中未定义的回复风格。
func ValidStyle(value ReplyStyle) bool {
	return value == StyleConcise || value == StyleDetailed || value == StyleStructured
}

// SupplementInstructions 拼接固定的回复风格与当前会话的补充指令。
func SupplementInstructions(base string, settings ConversationSettings) string {
	note := "回复风格：简洁清晰。"
	switch settings.Style {
	case StyleDetailed:
		note = "回复风格：详细解释，提供必要的背景、理由和示例。"
	case StyleStructured:
		note = "回复风格：结构化呈现，按主题分段，适合时使用列表。"
	}
	if strings.TrimSpace(settings.Instructions) == "" {
		return base + "\n\n" + note
	}
	return base + "\n\n" + note + "\n\n本次补充指令：\n" + settings.Instructions
}
