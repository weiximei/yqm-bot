// Package mainbot 管理内置对话、派发到独立 Bot 的任务和任务内工具授权。
package mainbot

import (
	"errors"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// Phase 是主对话轮次及步骤的持久状态。
type Phase string

const (
	// Queued 表示尚未启动。
	Queued Phase = "queued"
	// Running 表示正规划或执行。
	Running Phase = "running"
	// Waiting 表示目标正在等待外部操作或可用资源。
	Waiting Phase = "waiting"
	// Succeeded 表示目标服务已落库确认完成。
	Succeeded Phase = "succeeded"
	// Failed 表示执行失败或依赖未完成。
	Failed Phase = "failed"
	// Interrupted 表示停止或失去执行进程，保留已知输出。
	Interrupted Phase = "interrupted"
	// Unknown 表示上次服务退出后无法核实正在执行的轮次是否结算。
	Unknown Phase = "unknown"
)

var (
	// ErrInput 表示字段无效或目标不在工作台。
	ErrInput = errors.New("主 Bot 请求无效，请检查名称、任务和目标")
	// ErrConflict 表示同一身份已用于其他输入或名称版本已变化。
	ErrConflict = errors.New("记录已更新，请刷新后重试")
)

// Profile 投影独立于普通 Bot 列表的内置身份。
type Profile struct {
	// ID 是本地工作台中固定的内置会话 ID。
	ID string `json:"id"`
	// Name 是用户可编辑的显示名。
	Name string `json:"displayName"`
	// Revision 是名称修订，改名时核对。
	Revision int `json:"nameRevision"`
}

// Input 是从主对话受理的一次请求。
type Input struct {
	// Skill 是服务端按用户首词核验的平台技能别名，仅用于选择一个独立助手。
	Skill string `json:"-"`
	// Images 为本轮受理的有限原图，不进入历史 JSON。
	Images []ai.ImageInput `json:"-"`
	// Material 仅来自服务端已核验的资料，不参与目标匹配。
	Material string `json:"-"`
	// ID 是同一次发送重试时使用的 UUID。
	ID string `json:"requestId"`
	// Text 是用户提交的原文。
	Text string `json:"text"`
	// TargetID 为空时由主 Bot 分析。
	TargetID string `json:"targetId"`
	// ConversationID 是用户选定的目标历史会话，空值沿用目标默认会话。
	ConversationID string `json:"conversationId"`
	// NewConversation 仅在显式目标且未选择历史会话时创建新对话。
	NewConversation bool `json:"newConversation"`
	// Model 为空时使用工作台默认受限连接，否则按本轮选择规划。
	Model *ModelSelection `json:"modelSelection,omitempty"`
}

// ModelSelection 保存一轮主对话选中的现有连接、模型和思考等级。
type ModelSelection = task.Model

// Approval 是目标轮次工具授权的公开记录。
type Approval struct {
	// ID 为目标工具的一次性问题标识。
	ID string `json:"id"`
	// Title 是工具公开的动作说明。
	Title string `json:"title"`
	// Scope 是连接公开的资源描述，可为空。
	Scope string `json:"scope,omitempty"`
	// Decision 是原生工具选项，尚未提交时为空。
	Decision ai.NativePermissionChoice `json:"decision,omitempty"`
	// Submitted 表示活动控制器已经接收决定。
	Submitted bool `json:"submitted"`
	// At 为记录时间，Unix 毫秒。
	At int64 `json:"at"`
}

// Step 保存一次目标发送的身份、当前状态和有限结果。
type Step struct {
	// After 是上游分工的零起始下标；旧计划按前一步依赖。
	After []int `json:"after,omitempty"`
	// ID 是目标执行的稳定轮次 ID。
	ID string `json:"id"`
	// TargetID 是独立 Bot 的服务端 ID。
	TargetID string `json:"targetId"`
	// TargetName 是派发时的名称快照。
	TargetName string `json:"targetName"`
	// ConversationID 由目标会话确认。
	ConversationID string `json:"conversationId"`
	// NewConversation 为 true 时先由原 Bot 服务幂等建立会话。
	NewConversation bool `json:"newConversation,omitempty"`
	// Text 是给目标的任务说明。
	Text string `json:"text"`
	// Phase 是步骤当前阶段。
	Phase Phase `json:"phase"`
	// Note 是排队或失败的可读原因。
	Note string `json:"note,omitempty"`
	// Result 是由实际回复累积的有限摘要。
	Result string `json:"result,omitempty"`
	// Approvals 保存目标工具的自动答复记录。
	Approvals []Approval `json:"approvals,omitempty"`
}

// Turn 投影主对话原文和在同一记录上累积的任务及结果。
type Turn struct {
	// ID 复用本轮幂等请求标识。
	ID string `json:"id"`
	// Text 是主对话用户原文。
	Text string `json:"text"`
	// At 是受理时间，Unix 毫秒。
	At int64 `json:"at"`
	// Phase 是整轮阶段。
	Phase Phase `json:"phase"`
	// Reply 是直接回答、规划说明或失败原因。
	Reply string `json:"reply,omitempty"`
	// Steps 按依赖顺序排列，直接回答时为空。
	Steps []Step `json:"steps,omitempty"`
	// model 是用于持久化重试校验的本轮选择，不在公开消息历史中返回。
	model *ModelSelection
}
