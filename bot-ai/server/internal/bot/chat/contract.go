package chat

import (
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
)

// ChatAudience 表示由 Go 解析的群聊受众，空串沿用单聊或指定成员。
type ChatAudience string

const (
	// ChatAudienceAll 在受理时使用 SQLite 中的当前群成员及其顺序。
	ChatAudienceAll ChatAudience = "all"
	// ChatAudienceAuto 由群负责人的模型理解对话、收集目标或安排成员。
	ChatAudienceAuto ChatAudience = "auto"
)

// TurnInput 是 Web 发送的单聊或明确选择回复对象的群聊请求。
type TurnInput struct {
	// SkillSelection 仅接收用户选择的版本，旧客户端省略。
	SkillSelection *contract.Selection `json:"skillSelection,omitempty"`
	// MCPSelection 为用户本轮选择的工具子集，不包含任何凭据。
	MCPSelection *policy.Selection `json:"mcpSelection,omitempty"`
	// Dispatched 仅内部派发可置位，禁止再次解析拼装后的输入。
	Dispatched bool `json:"-"`
	// ID 是浏览器本次发送生成的幂等 UUID v4。
	ID string `json:"id"`
	// ConversationID 是打开的会话，空串由 Go 选择或创建默认会话。
	ConversationID string `json:"conversationId"`
	// WorktreeID 明确选择已登记的任务目录，重试由持久化快照恢复。
	WorktreeID string `json:"worktreeId,omitempty"`
	// Text 是用户填写的正文，最多 20,000 个 UTF-16 单元。
	Text string `json:"text"`
	// QuotedMessageID 指向用户主动引用的同会话旧消息；没有引用时省略。
	QuotedMessageID string `json:"quotedMessageId,omitempty"`
	// ImageIDs 是已成功上传、仍归属当前 Bot 的本轮图片，依用户选择排序。
	ImageIDs []string `json:"imageIds,omitempty"`
	// GroupSourceID 指定需要重新安排的原用户消息。Go 会核对会话和调度终态。
	GroupSourceID string `json:"groupSourceId,omitempty"`
	// GroupRetryReplyID 在群原消息下重新处理指定的已结算回复。
	GroupRetryReplyID string `json:"groupRetryReplyId,omitempty"`
	// ResultRequested 要求独立助手生成待用户确认的结果。
	ResultRequested bool `json:"resultRequested"`
	// Preferences 覆盖当前独立助手下一轮的模型与等级；省略沿用连接偏好。
	Preferences *ai.Preferences `json:"preferences"`
	// Runtime 为显式选择的既有连接；未设置时沿用 Bot 的连接。
	Runtime *TurnRuntime `json:"runtime"`
	// Permissions 按独立助手或群成员 ID 保存本轮已选的原生权限设置。
	Permissions map[string]TurnPermission `json:"permissions,omitempty"`
	// MemberID 仅用于群聊，指定一个由 Go 校验的独立成员身份。
	MemberID string `json:"memberId"`
	// MemberIDs 用于指定多位群成员，须保持唯一且与 MemberID 互斥。
	MemberIDs []string `json:"memberIds"`
	// Audience 为 all 时选择当前群的全员，不传指定成员字段。
	Audience ChatAudience `json:"audience"`
	// RetryReplyID 指定当前单聊的上一条失败或已结算中断的回复，重试时省略正文和群成员字段。
	RetryReplyID string `json:"retryReplyId"`
}

// TurnRuntime 引用本机已有连接，不接收程序、凭据或运行权限。
type TurnRuntime struct {
	// Provider 是共享工具品牌，必须已启用。
	Provider bot.Provider `json:"provider"`
	// ConnectionID 指向可选的命名连接，空串使用该品牌的固定连接。
	ConnectionID string `json:"connectionId,omitempty"`
}

// TurnPermission 将原生选项绑定到用户在界面核对过的具体连接。
type TurnPermission struct {
	TurnRuntime
	ai.PermissionSelection
}

// TurnState 是 SQLite 与 Web 共用的轮次状态。
type TurnState = conversation.TurnState

const (
	// TurnQueued 表示回复尚未调用模型。
	TurnQueued = conversation.TurnQueued
	// TurnRunning 表示回复正在运行。
	TurnRunning = conversation.TurnRunning
	// TurnCompleted 表示已保存完整正文。
	TurnCompleted = conversation.TurnCompleted
	// TurnFailed 表示模型执行失败。
	TurnFailed = conversation.TurnFailed
	// TurnInterrupted 表示已停止或未收到终态确认。
	TurnInterrupted = conversation.TurnInterrupted
)

// TurnEvent 是对话发送接口使用的 NDJSON 事件。
type TurnEvent = conversation.TurnEvent

// TurnReply 是流中的回复位置。
type TurnReply = conversation.TurnReply

// ReplySpeaker 是受理时保存的回复者身份。
type ReplySpeaker = conversation.ReplySpeaker

const (
	// ChatStarted 表示本轮已受理。
	ChatStarted = conversation.ChatStarted
	// ChatDelta 表示收到正文增量。
	ChatDelta = conversation.ChatDelta
	// ChatReplyStarted 表示群成员开始回复。
	ChatReplyStarted = conversation.ChatReplyStarted
	// ChatReplyFinished 表示成员终态已保存。
	ChatReplyFinished = conversation.ChatReplyFinished
	// ChatFinished 表示轮次终态已保存。
	ChatFinished = conversation.ChatFinished
)
