// Package agent 处理独立于 Bot 的 ACP 会话、草稿和模型轮次。
package agent

import (
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
)

// TurnIssue 是可以安全展示并影响后续上下文的轮次问题。
type TurnIssue string

const (
	// TurnIssueToolProtocol 表示连接误把工具协议当作正文，用户指令仍可用于续接。
	TurnIssueToolProtocol TurnIssue = "tool_protocol"
	// TurnIssueManualApproval 表示适配器没有确认手动审批，任务未交给模型。
	TurnIssueManualApproval TurnIssue = "manual_approval_unconfirmed"
	// TurnIssuePermissionUnconfirmed 表示本轮选择的原生权限值未生效。
	TurnIssuePermissionUnconfirmed TurnIssue = "permission_unconfirmed"
)

// PermissionMode 是用户对本轮工具权限模式的选择，旧客户端可省略。
type PermissionMode string

const (
	// PermissionModeToolDefault 由当前工具应用自己的默认权限策略。
	PermissionModeToolDefault PermissionMode = "tool_default"
	// PermissionModeManual 要求 Claude ACP 在接收任务前确认手动审批。
	PermissionModeManual PermissionMode = "manual"
)

// SessionActivity 表示目录中的最近轮次活动，空会话为 Draft。
type SessionActivity string

const (
	// ActivityDraft 尚未发送任务。
	ActivityDraft SessionActivity = "draft"
	// ActivityRunning 表示 ACP 轮次仍在有效租约内，或原生终端正在执行。
	ActivityRunning SessionActivity = "running"
	// ActivityWaitingPermission 表示原生终端等待用户授权。
	ActivityWaitingPermission SessionActivity = "waiting_permission"
	// ActivityWaitingAnswer 表示原生终端等待用户回答。
	ActivityWaitingAnswer SessionActivity = "waiting_answer"
	// ActivityWaitingInput 表示原生终端等待其他用户操作。
	ActivityWaitingInput SessionActivity = "waiting_input"
	// ActivityIdle 最近一轮已结算。
	ActivityIdle SessionActivity = "idle"
)

// Session 是项目目录中的独立 Agent 聊天或原生终端归档。
type Session struct {
	// ID 是稳定会话 UUID。
	ID string `json:"id"`
	// WorkspaceID 指向已登记的工作空间，空串使用临时目录。
	WorkspaceID string `json:"workspaceId"`
	// Provider 是创建标签时选择的 ACP 品牌。
	Provider ai.Provider `json:"provider"`
	// ConnectionID 为空时使用旧品牌连接。
	ConnectionID string `json:"connectionId,omitempty"`
	// Kind 指明普通聊天或只读终端归档。
	Kind conversation.AgentSessionKind `json:"kind"`
	// Title 由首条任务生成，省略放在开头的项目根路径，空会话显示新对话。
	Title string `json:"title"`
	// Summary 截取最近轮次的公开回复或任务正文，供历史预览。
	Summary string `json:"summary"`
	// Description 是最近已完成轮次的公开回复摘录，无可用回复时省略。
	Description string `json:"description,omitempty"`
	// Revision 是草稿的保存版本。
	Revision int64 `json:"revision"`
	// Draft 是已经明确保存的草稿。
	Draft string `json:"draft"`
	// DraftAttachments 是与交接草稿同时落库的文件。
	DraftAttachments []Attachment `json:"draftAttachments,omitempty"`
	// UpdatedAt 是最近一次会话或轮次更新的 Unix 毫秒。
	UpdatedAt int64 `json:"updatedAt"`
	// Activity 是最近任务在目录中的可操作状态。
	Activity SessionActivity `json:"activity"`
	// TerminalHasReply 表示原生终端仍在执行，最近一轮已保存公开回复。
	TerminalHasReply bool `json:"terminalHasReply,omitempty"`
	// Archived 表示已移出项目侧栏，历史中仍可恢复。
	Archived bool `json:"archived"`
	// latestWaitingReply 记录最近轮次尚无终端回复，进程是否存活由 Service 检查。
	latestWaitingReply bool
}

// Turn 是一条真实 ACP 任务与逐步收齐的回复。
type Turn struct {
	// ID 是本轮幂等 UUID。
	ID string `json:"id"`
	// Request 是已保存的用户输入。
	Request string `json:"request"`
	// Attachments 是本轮已保存的原文件元数据。
	Attachments []Attachment `json:"attachments,omitempty"`
	// NativeInputs 是工具已确认接收的追加文字。
	NativeInputs []string `json:"nativeInputs,omitempty"`
	// Reply 是已保存的公开回复。
	Reply string `json:"reply"`
	// ExecutionRecords 是本轮公开的工具进度与授权回执，按首次发生顺序。
	ExecutionRecords []ai.ExecutionRecord `json:"executionRecords,omitempty"`
	// ElapsedMS 是从受理到结算的毫秒数，运行时或旧记录省略。
	ElapsedMS *int64 `json:"elapsedMs,omitempty"`
	// State 表示本轮 SQLite 状态。
	State conversation.TurnState `json:"state"`
	// Issue 描述已明确识别的轮次问题。普通错误和成功轮次省略。
	Issue TurnIssue `json:"issue,omitempty"`
	// Accepted 表示已收到用户对本轮结果的明确确认。
	Accepted bool `json:"accepted"`
}

// TurnPage 是 Agent 正文当前一页，保留原时间顺序。
type TurnPage struct {
	// Items 最多保存 40 轮用户任务及回复。
	Items []Turn `json:"items"`
	// NextBefore 是下一次读取更早轮次的会话内排他游标，末页省略。
	NextBefore string `json:"nextBefore,omitempty"`
}

// Input 包含本轮明确发送的内容，不包含命令、地址或凭据。
type Input struct {
	// SkillSelection 仅接收用户选择的版本，旧客户端省略。
	SkillSelection *contract.Selection `json:"skillSelection,omitempty"`
	// MCPSelection 为用户本轮选择的工具子集，不包含任何凭据。
	MCPSelection *policy.Selection `json:"mcpSelection,omitempty"`
	// Dispatched 仅内部派发可置位，禁止再次解析拼装后的输入。
	Dispatched bool `json:"-"`
	// ID 是浏览器此次发送的 UUID。
	ID string `json:"id"`
	// Text 是用户确认输入的正文。
	Text string `json:"text"`
	// Preferences 仅对此轮生效，缺省使用存储的连接设置。
	Preferences *ai.Preferences `json:"preferences,omitempty"`
	// PermissionMode 仅对此轮生效，空值沿用工具默认。
	PermissionMode PermissionMode `json:"permissionMode,omitempty"`
	// Permission 是当前连接宣告的本轮选择，缺省使用工具自己的规则。
	Permission *ai.PermissionSelection `json:"permission,omitempty"`
	// ClearDraftRevision 确认发送的是这个已保存草稿版本，0 不修改已保存草稿。
	ClearDraftRevision int64 `json:"clearDraftRevision,omitempty"`
	// Attachments 是本轮明确发送的原文件。
	Attachments []Upload `json:"attachments,omitempty"`
}

// Connection 表示与 Go 服务启动时绑定的 ACP 可用性。
type Connection struct {
	// ID 是命名连接 UUID。旧品牌的固定连接为空。
	ID string `json:"id,omitempty"`
	// Name 仅用于提供命名连接的自定义标签。
	Name string `json:"name,omitempty"`
	// Preferred 为设置中的命名默认连接。
	Preferred bool `json:"preferred,omitempty"`
	// Provider 是连接品牌。
	Provider ai.Provider `json:"provider"`
	// Available 为已配置适配器，认证在工具端确认。
	Available bool `json:"available"`
	// LocalWorkspace 表示可使用已登记的真实项目。
	LocalWorkspace bool `json:"localWorkspace"`
	// TerminalAvailable 表示已启用的品牌或命名连接支持显式开启原生 CLI。
	TerminalAvailable bool `json:"terminalAvailable"`
	// ManualApprovalSelectable 表示当前本机策略可以向 Claude ACP 请求手动审批。
	ManualApprovalSelectable bool `json:"manualApprovalSelectable,omitempty"`
	// Preferences 是已保存的连接默认偏好。
	Preferences ai.Preferences `json:"preferences"`
}
