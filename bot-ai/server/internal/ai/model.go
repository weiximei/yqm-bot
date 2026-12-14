// Package ai 定义 Bot 与 Agent 工作台使用的模型、工具交互及连接契约。
package ai

import (
	"context"
	"errors"
)

// Mode 是连接方式快照。运行失败后保持用户选择的方式。
type Mode string

const (
	// ModeCLI 通过本机已配置的 Codex CLI，默认使用。
	ModeCLI Mode = "cli"
	// ModeHTTP 通过用户显式启用的兼容 HTTP 流接口。
	ModeHTTP Mode = "http"
	// ModeACP 通过已安装的 Agent Client Protocol 适配器。
	ModeACP Mode = "acp"
	// ModeAppServer 为用户显式选择的 Codex 原生文本协议。
	ModeAppServer Mode = "app-server"
	// ModeSDK 是用户显式选择的官方 SDK 文本策略。
	ModeSDK Mode = "sdk"
	// ModeNativeCLI 为后续原生交互终端预留，不参与当前对话策略。
	ModeNativeCLI Mode = "native-cli"
)

var (
	// ErrUnavailable 表示本机缺少选定连接的必要配置或程序。
	ErrUnavailable = errors.New("此 AI 连接暂不可用。请在「设置 → AI 设置」中检查连接后重试。")
	// ErrUpstream 表示实际模型请求没有确认完整回复，细节不向页面透传。
	ErrUpstream = errors.New("AI 回复未完成，请检查连接后重新发送")
	// ErrToolProtocol 表示连接把内部工具调用发成了普通文本。
	ErrToolProtocol = errors.New("AI 连接返回了无法识别的工具调用，本轮未完成")
	// ErrAuthenticationRequired 表示适配器明确要求先完成账号授权。
	ErrAuthenticationRequired = errors.New("此 AI 连接尚未授权，请在 AI 设置中完成登录后重新发送")
	// ErrImageInput 表示当前连接未声明接收图片的能力。
	ErrImageInput = errors.New("当前 AI 连接不支持图片，请切换连接或移除图片")
)

// Role 是模型输入的限定文本身份。
type Role string

const (
	// RoleSystem 是由 Go 提供的 Bot 指令。
	RoleSystem Role = "system"
	// RoleUser 是当前会话的用户输入。
	RoleUser Role = "user"
	// RoleAssistant 是当前会话的既往完整回复。
	RoleAssistant Role = "assistant"
)

// Text 是纯文本模型请求的单条上下文。
type Text struct {
	// Role 由 Go 根据来源赋值。
	Role Role `json:"role"`
	// Body 是原始正文。
	Body string `json:"content"`
}

// ImageInput 是已校验并明确绑定到当前消息的单张原图。
type ImageInput struct {
	// MediaType 是 Go 从原图确认的 MIME 类型。
	MediaType string
	// Data 是有界的原始图片字节。
	Data []byte
}

// ImageModel 表示能够在实际请求前与工具协商图片输入能力的适配器。
type ImageModel interface {
	Model
	// StreamWithImages 在可信工作区或临时目录中协商图片能力，继续使用原有单次授权。
	StreamWithImages(context.Context, string, string, []Text, []ImageInput, *NativeControl, func(string) error) error
}

// Model 是固定连接方式的文本策略。返回 nil 表示模型明确完成回复。
type Model interface {
	// Mode 返回本轮可持久化的连接方式。
	Mode() Mode
	// Name 是已配置模型名，空串表示 CLI 自身默认。
	Name() string
	// Stream 有序传递正文增量，并在取消或回调失败时结束本次调用。
	Stream(ctx context.Context, messages []Text, delta func(string) error) error
}

// WorkspaceModel 是支持显式工作目录的本机执行策略。
// 兼容 HTTP 模型不接收本机路径。
type WorkspaceModel interface {
	Model
	// StreamInWorkspace 在已选定的项目目录生成正文。verified 非空时必须匹配之前确认的实际路径。
	StreamInWorkspace(ctx context.Context, directory, verified string, messages []Text, delta func(string) error) error
}

// ConsentModel 表示能把本轮原生工具交互和执行记录传回当前工作台会话的策略。
type ConsentModel interface {
	Model
	// StreamWithConsent 执行文本任务，并把工具在本轮提出的交互交给当前会话处理。
	StreamWithConsent(context.Context, string, string, []Text, *NativeControl, func(string) error) error
}
