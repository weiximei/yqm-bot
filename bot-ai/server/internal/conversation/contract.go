// Package conversation 定义 Bot 和 Agent 共用的对话流契约及运行边界。
package conversation

import (
	"context"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// Avatar 是回复者展示用的稳定头像资源标识。
type Avatar string

// AvatarResearch 是独立 Agent 的默认研究头像。
const AvatarResearch Avatar = "research"

// TurnState 是对话轮次的持久化状态。
type TurnState string

const (
	// TurnQueued 表示群聊成员已受理，按选择顺序等待调用模型。
	TurnQueued TurnState = "queued"
	// TurnRunning 表示本轮已保存输入，等待模型确认终态。
	TurnRunning TurnState = "running"
	// TurnWaitingReply 表示原生终端已提交消息，仍未收到公开回复或中断事件。
	TurnWaitingReply TurnState = "waiting_reply"
	// TurnCompleted 表示完整回复已写入 SQLite。
	TurnCompleted TurnState = "completed"
	// TurnFailed 表示模型请求失败，已收到的正文作为部分回复保留。
	TurnFailed TurnState = "failed"
	// TurnInterrupted 表示停止生成或失去完整结束确认，保留已收到的正文。
	TurnInterrupted TurnState = "interrupted"
)

// TurnEventKind 是 Go 推送给 Web 的对话流事件类型。
type TurnEventKind string

const (
	// ChatStarted 表示本轮回复占位已存储，普通发送同时保存用户消息。
	ChatStarted TurnEventKind = "started"
	// ChatDelta 附加一段回复文本。
	ChatDelta TurnEventKind = "delta"
	// ChatNative 附加原生问答或追加事件。
	ChatNative TurnEventKind = "native"
	// ChatReplyStarted 表示队列中的一位成员开始生成。
	ChatReplyStarted TurnEventKind = "replyStarted"
	// ChatReplyFinished 表示一位成员的正文和终态已保存。
	ChatReplyFinished TurnEventKind = "replyFinished"
	// ChatDispatch 更新当前群调度或接力记录。
	ChatDispatch TurnEventKind = "dispatch"
	// ChatFinished 带来持久化后的轮次终态。
	ChatFinished TurnEventKind = "finished"
)

// TurnEvent 是同一个 POST 流中有序传送的事件。
type TurnEvent struct {
	// Connection 仅用于编排层核对本轮实际连接，不向浏览器暴露。
	Connection FeedbackStart `json:"-"`
	// Feedback 仅用于支持异步反馈的受理首帧。
	Feedback *PendingFeedback `json:"feedback,omitempty"`
	// Kind 是事件类型。
	Kind TurnEventKind `json:"kind"`
	// Native 仅用于原生问答和追加控制。
	Native *ai.NativeEvent `json:"native,omitempty"`
	// ConversationID 是最终确认的会话，仅开始时提供。
	ConversationID string `json:"conversationId,omitempty"`
	// ConversationTitle 是 Agent 开始事件确认的会话标题，Bot 流省略。
	ConversationTitle string `json:"conversationTitle,omitempty"`
	// Acknowledgement 是受理事务已保存的简短反馈，只随 started 发送。
	Acknowledgement string `json:"acknowledgement,omitempty"`
	// UserText 是原用户正文，群聊包含 @ 名称或 @全员，重试时沿用已存正文。
	UserText string `json:"userText,omitempty"`
	// FirstSequence 是本次新增的首条记录位置，用于并行回复时维持对话顺序。
	FirstSequence int64 `json:"firstSequence,omitempty"`
	// SourceID 是复用的原始用户消息，重新安排时提供。
	SourceID string `json:"sourceId,omitempty"`
	// SourceSequence 是复用原始消息的会话序号，用于历史定位。
	SourceSequence int64 `json:"sourceSequence,omitempty"`
	// RetryOf 是重试沿用的首条回复 ID，普通发送省略。
	RetryOf string `json:"retryOf,omitempty"`
	// Speaker 是回复者快照，仅在开始事件中提供。
	Speaker *ReplySpeaker `json:"speaker,omitempty"`
	// Replies 按请求选择或群成员顺序列出多个回复位置，单人请求使用 Speaker 字段。
	Replies []TurnReply `json:"replies,omitempty"`
	// ReplyID 将多成员轮次中的开始、增量和终态关联到同一回复。
	ReplyID string `json:"replyId,omitempty"`
	// Text 是正文增量，仅在 delta 时提供。
	Text string `json:"text,omitempty"`
	// State 是 SQLite 确认的成员或整轮终态，在 replyFinished 或 finished 中提供。
	State TurnState `json:"state,omitempty"`
	// Dispatch 是本轮群调度公开状态，独立助手和显式提及省略。
	Dispatch *GroupDispatch `json:"dispatch,omitempty"`
}

// TurnReply 是多成员轮次中单份回复及其身份。
type TurnReply struct {
	// ID 是助手消息的稳定 ID。
	ID string `json:"id"`
	// Speaker 是受理时确认的展示与成员身份。
	Speaker ReplySpeaker `json:"speaker"`
}

// ReplySpeaker 是发起模型调用时确认的 Bot 身份和展示信息。
type ReplySpeaker struct {
	// ID 是稳定的 Bot 记录身份。
	ID string `json:"id"`
	// Name 是本轮开始时的展示名。
	Name string `json:"name"`
	// Avatar 是本轮开始时的头像。
	Avatar Avatar `json:"avatar"`
	// Provider 是本次实际使用的工具品牌，早期记录省略。
	Provider ai.Provider `json:"provider,omitempty"`
}

// TestingCollector 在用户消息持久化后登记测试规则或运行提案。返回非空时由工作台回复，避免原生工具提前执行。
type TestingCollector func(ctx context.Context, session, messageID, text string, prior []ai.Text) string

// TerminalTestingCollector 附带厂商档案中已确认的用户提交时间，供规则收集校验生效区间。
type TerminalTestingCollector func(ctx context.Context, session, messageID, text string, submitted time.Time, prior []ai.Text)
