package ai

import (
	"context"
	"errors"
)

// ErrChatMCPUnsupported 表示选中的 MCP 传输未由当前 CLI 公布。
var ErrChatMCPUnsupported = errors.New("当前 CLI 不支持所选 MCP 的连接方式")

// ErrChatSkillFiles 表示当前轮次无法向 CLI 提供所选 Skill 的完整文件。
var ErrChatSkillFiles = errors.New("无法提供完整的平台 Skill 文件，请检查工作目录或切换到原生工具模式")

// ChatSkillFiles 是本轮从平台库取得的一个 Skill 文件快照。
type ChatSkillFiles interface {
	// Stage 在可信工作目录的 .yqm-bot 下创建 Git 忽略的私有副本，工作目录为空时使用系统临时目录。
	// 调用方须在工具退出后执行清理。
	Stage(ctx context.Context, workspace string) (directory string, cleanup func(), err error)
}

// ChatResourceOrigin 表示聊天候选资源的管理位置。
type ChatResourceOrigin string

const (
	// ChatOriginCLI 是 CLI 的用户配置、插件或内置目录。
	ChatOriginCLI ChatResourceOrigin = "cli"
	// ChatOriginBuiltin 为内置技能。
	ChatOriginBuiltin ChatResourceOrigin = "builtin"
	// ChatOriginPlatform 是工作台设置维护的资源。
	ChatOriginPlatform ChatResourceOrigin = "platform"
	// ChatOriginProject 是当前已登记项目内发现的资源。
	ChatOriginProject ChatResourceOrigin = "project"
)

// ChatMCP 是 Go 解析后交给本机 ACP 的连接快照。凭据只用于启动请求。
type ChatMCP struct {
	// Managed 表示地址仅指向当轮本机代理，允许使用受管桥接。
	Managed bool
	// Offered 在交付 ACP 时登记公开信息。
	Offered func() error
	// Succeeded 在上游成功且流水已提交后返回真，不用模型正文推断。
	Succeeded func() bool
	// Name 是提供给适配器的稳定服务器标识。
	Name string
	// DisplayName 是设置中的公开名称。
	DisplayName string
	// URL 指定远程 HTTP 传输，空串使用 stdio。
	URL string
	// Command 是 stdio 的绝对可执行路径。
	Command string
	// Args 是应用设置中已核准的原始启动参数。
	Args []string
	// Credentials 是 HTTP 认证头或 stdio 环境变量。
	Credentials map[string]string
}

// ChatMCPSuggestion 是可公开插入聊天的 MCP 服务器引用。
type ChatMCPSuggestion struct {
	// Name 是本机设置中可显示的服务器名称。
	Name string `json:"name"`
	// Insert 是按稳定身份选择该服务的文本。
	Insert string `json:"insert"`
	// Origin 说明服务器在哪里维护。
	Origin ChatResourceOrigin `json:"origin"`
}
