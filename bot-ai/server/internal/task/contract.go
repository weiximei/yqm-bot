// Package task 维护目标、执行修订与控制命令。宿主负责将状态变化原子保存。
//
// if record.Live() { return record.Apply(command) }
package task

import (
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
)

// Phase 是一次任务或步骤的公开阶段。
type Phase string

const (
	// Accepted 表示已保存输入。
	Accepted Phase = "accepted"
	// Planning 正在生成方案。
	Planning Phase = "planning"
	// Queued 正在等待资源。
	Queued Phase = "queued"
	// Running 正在执行。
	Running Phase = "running"
	// Waiting 需要外部输入。
	Waiting Phase = "waiting"
	// Pausing 等待安全点。
	Pausing Phase = "pausing"
	// Paused 已暂停领取。
	Paused Phase = "paused"
	// Stopping 等待停止结算。
	Stopping Phase = "stopping"
	// Succeeded 表示已完成。
	Succeeded Phase = "succeeded"
	// Failed 记录已确认的失败。
	Failed Phase = "failed"
	// Cancelled 表示确认取消。
	Cancelled Phase = "cancelled"
	// Unknown 表示需核对结果。
	Unknown Phase = "unknown"
)

// Action 是有限的用户命令。
type Action string

const (
	// Stop 停止指定运行。
	Stop Action = "stop"
	// Pause 暂停新领取。
	Pause Action = "pause"
	// Resume 继续执行。
	Resume Action = "resume"
	// Retry 显式创建新尝试。
	Retry Action = "retry"
	// Amend 补充要求。
	Amend Action = "amend"
	// Answer 回答问题。
	Answer Action = "answer"
	// SelectTarget 确认目标。
	SelectTarget Action = "select_target"
	// Query 读取进度。
	Query Action = "query"
)

// Delivery 是命令投递的真实状态。
type Delivery string

const (
	// Received 已记录。
	Received Delivery = "accepted"
	// Submitted 已送交执行器。
	Submitted Delivery = "submitted"
	// Confirmed 已确认生效。
	Confirmed Delivery = "confirmed"
	// Rejected 明确拒绝。
	Rejected Delivery = "rejected"
	// Uncertain 未确认。
	Uncertain Delivery = "unknown"
)

// Kind 是目标执行域。
type Kind string

const (
	// Bot 表示单聊。
	Bot Kind = "bot"
	// Group 表示群会话。
	Group Kind = "group"
	// Agent 表示文本会话。
	Agent Kind = "agent"
)

// Reason 是等待或阻塞原因。
type Reason string

const (
	// Capacity 表示资源等待。
	Capacity Reason = "capacity"
	// Material 表示需要资料。
	Material Reason = "material"
	// Input 表示需要回答。
	Input Reason = "input"
	// Permission 表示权限等待。
	Permission Reason = "permission"
	// Receipt 表示等待外部回执。
	Receipt Reason = "receipt"
	// TargetRequired 表示需要选择目标。
	TargetRequired Reason = "target"
)

// Target 是已登记的执行位置。
type Target struct {
	// Kind 指定目标域。
	Kind Kind `json:"kind"`
	// Owner 是执行主体标识。
	Owner string `json:"ownerId"`
	// Conversation 指定已有会话。
	Conversation string `json:"conversationId,omitempty"`
	// New 明确新建会话。
	New bool `json:"newConversation,omitempty"`
	// Members 是群聊受众。
	Members []string `json:"memberIds,omitempty"`
	// All 明确提及全员。
	All bool `json:"all,omitempty"`
}

// Model 保留本次选择。
type Model struct {
	// aiprofile.Selection 指定连接。
	aiprofile.Selection
	// Preferences 保留模型和等级。
	Preferences ai.Preferences `json:"preferences"`
}

// File 是已准备资料的引用。
type File struct {
	// ID 关联本会话资料。
	ID string `json:"id"`
	// Version 是内容摘要。
	Version string `json:"version"`
}

// Request 是受理输入。
type Request struct {
	// SkillSelection 仅接收用户选择的版本，旧客户端省略。
	SkillSelection *contract.Selection `json:"skillSelection,omitempty"`
	// MCPSelection 为用户本轮选择的工具子集，不包含任何凭据。
	MCPSelection *policy.Selection `json:"mcpSelection,omitempty"`
	// ID 是重试复用的请求 UUID。
	ID string `json:"requestId"`
	// Text 为用户原文。
	Text string `json:"text"`
	// Model 为空时使用默认值。
	Model *Model `json:"modelSelection,omitempty"`
	// Target 为空时使用受限规划。
	Target *Target `json:"target,omitempty"`
	// Files 按选择顺序传入。
	Files []File `json:"attachments,omitempty"`
	// TaskID 指定关联任务。
	TaskID string `json:"taskId,omitempty"`
	// ProactiveID 仅引用主对话的每日消息，不复用任务控制关联。
	ProactiveID string `json:"proactiveMessageId,omitempty"`
	// ReplyTo 指定来源消息。
	ReplyTo string `json:"replyTo,omitempty"`
}

// Command 限制动作的适用范围。
type Command struct {
	// ID 为去重身份。
	ID string `json:"requestId"`
	// Action 指定动作。
	Action Action `json:"action"`
	// Version 为读取时的任务版本。
	Version int `json:"expectedTaskVersion"`
	// RunID 限制运行归属。
	RunID string `json:"runId,omitempty"`
	// NodeID 指定重试节点。
	NodeID string `json:"nodeId,omitempty"`
	// Text 用于补充要求。
	Text string `json:"text,omitempty"`
	// Question 为一次性问题。
	Question string `json:"questionId,omitempty"`
	// Attempt 为原执行尝试。
	Attempt string `json:"attemptId,omitempty"`
	// Answer 为结构化原生回答。
	Answer *ai.NativeAnswer `json:"answer,omitempty"`
	// Files 用于补充资料。
	Files []File `json:"attachments,omitempty"`
	// Target 为确认目标。
	Target *Target `json:"target,omitempty"`
}

// Approval 是可公开的授权回执。
type Approval struct {
	// ID 指向原问题。
	ID string `json:"id"`
	// Title 为公开提示。
	Title string `json:"title"`
	// Scope 为授权范围。
	Scope string `json:"scope,omitempty"`
	// Decision 为实际决定。
	Decision ai.NativePermissionChoice `json:"decision,omitempty"`
	// Submitted 表示控制器已接收。
	Submitted bool `json:"submitted"`
	// At 为决定时间毫秒。
	At int64 `json:"at"`
}

// Step 是领域执行器对应的单步交付。
type Step struct {
	// SkillSelection 是确认给当前执行步骤的锁定引用。
	SkillSelection *contract.Selection `json:"skillSelection,omitempty"`
	// MCPSelection 为用户本轮选择的工具子集，不包含任何凭据。
	MCPSelection *policy.Selection `json:"mcpSelection,omitempty"`
	// ID 为稳定目标轮次。
	ID string `json:"id"`
	// Unclaimed 该节点在开始执行之前被取消，无实际尝试。
	Unclaimed bool `json:"unclaimed,omitempty"`
	// NodeID 为图中节点。
	NodeID string `json:"nodeId"`
	// After 为必需前驱。
	After []string `json:"after,omitempty"`
	// Kind 为执行域。
	Kind Kind `json:"kind"`
	// TargetID 为目标 ID。
	TargetID string `json:"targetId"`
	// TargetName 为名称快照。
	TargetName string `json:"targetName"`
	// ConversationID 为真实会话。
	ConversationID string `json:"conversationId"`
	// NewConversation 为新建意图。
	NewConversation bool `json:"newConversation,omitempty"`
	// Text 为分工内容。
	Text string `json:"text"`
	// Phase 表示当前进度。
	Phase Phase `json:"phase"`
	// Note 表示阻塞原因。
	Note string `json:"note,omitempty"`
	// Result 保留有界摘要。
	Result string `json:"result,omitempty"`
	// Approvals 为本次已登记审批。
	Approvals []Approval `json:"approvals,omitempty"`
	// Question 关联有效原生问题。
	Question string `json:"questionId,omitempty"`
	// PrivateQuestion 登录、敏感输入只能通过目标域原生入口回答。
	PrivateQuestion bool `json:"privateQuestion,omitempty"`
	// ReplyID 关联原生回复。
	ReplyID string `json:"replyId,omitempty"`
	// Steering 标识追加能力。
	Steering ai.NativeSteering `json:"steering,omitempty"`
}

// Choice 是一条服务端复核过的候选执行位置。
type Choice struct {
	// Label 是名称和区分重名所需的公开信息。
	Label string `json:"label"`
	// Target 限定可提交的目标。
	Target Target `json:"target"`
}

// View 是可跨窗口读取的任务投影。
type View struct {
	// Adopted 表示接管已有任务，只能在此查看和停止，其他操作回原对话。
	Adopted bool `json:"adopted,omitempty"`
	// ID 为稳定任务身份。
	ID string `json:"taskId"`
	// Scope 为来源会话。
	Scope string `json:"conversationId"`
	// Version 用于并发控制。
	Version int `json:"taskVersion"`
	// RunID 为当前运行。
	RunID string `json:"runId"`
	// Revision 为计划修订。
	Revision int `json:"planRevision"`
	// Phase 为当前阶段。
	Phase Phase `json:"phase"`
	// Reason 显示等待原因。
	Reason Reason `json:"reason,omitempty"`
	// Steps 为实际交付。
	Steps []Step `json:"steps,omitempty"`
	// Choices 只在明确请求选择执行位置时提供。
	Choices []Choice `json:"choices,omitempty"`
	// TargetQuestion 是当前选择问题身份。
	TargetQuestion string `json:"targetQuestion,omitempty"`
	// Summary 为进度或最终答复。
	Summary string `json:"summary,omitempty"`
	// Title 为公开目标摘要。
	Title string `json:"title"`
	// At 为受理毫秒时间。
	At int64 `json:"at"`
}

// Record 是服务侧检查点，包含重建运行的私有参数。
type Record struct {
	// AsyncFeedback 冻结首次受理协议，旧客户端和重放沿用首次行为。
	AsyncFeedback bool
	// View 为公开投影。
	View
	// Request 保存首次选择。
	Request Request
	// Instructions 按接收顺序保存追加内容。
	Instructions []string
	// Applied 为已应用的指令数。
	Applied int
	// Question 为待补资料的问题。
	Question string
	// LastFeedback 为上一次主动反馈的毫秒时间。
	LastFeedback int64
	// RetryOf 为上一次运行。
	RetryOf string
	// StopIntent 在待核对期间保留停止意图。
	StopIntent bool
	// Pending 保存尚未收到原生确认的指令，不向模型自动重发。
	Pending *Command
	// Direct 由用户通过领域流直接发起。
	Direct bool
	// AgentSession 为创建新 Agent 会话前持久化的幂等标识。
	AgentSession string
}

// ErrConflict 表示动作与当前运行或请求身份冲突。
var ErrConflict = errors.New("任务或指令已变化，请刷新后核对")

// Live 表示仍可接收控制命令。
func (v View) Live() bool {
	switch v.Phase {
	case Accepted, Planning, Queued, Running, Waiting, Pausing, Paused, Stopping:
		return true
	}
	return false
}

// Apply 核对操作前提并更新任务意图，命令保存后再发出实际取消或唤醒信号。
func (r *Record) Apply(c Command) error {
	if c.Version != r.Version || c.RunID != "" && c.RunID != r.RunID {
		return ErrConflict
	}
	if (r.Direct || r.Adopted) && c.Action != Stop {
		return ErrConflict
	}
	switch c.Action {
	case Stop:
		if !r.Live() || c.RunID == "" {
			return ErrConflict
		}
		r.Choices, r.TargetQuestion = nil, ""
		r.StopIntent = true
		r.Phase = Stopping
	case Pause:
		if c.RunID == "" || !r.Live() || r.Phase == Waiting || r.Phase == Stopping || r.Phase == Paused {
			return ErrConflict
		}
		r.Phase = Pausing
	case Resume:
		if c.RunID == "" || r.Phase != Paused && r.Phase != Pausing {
			return ErrConflict
		}
		r.Phase = Queued
	case Retry:
		// 原许可不跨尝试延续。使用受管工具的任务须重新预览后以新请求提交。
		if r.Request.MCPSelection != nil || c.RunID == "" || r.Live() || r.Phase == Unknown || r.Adopted {
			return ErrConflict
		}
		r.RetryOf, r.RunID, r.Revision, r.StopIntent = r.RunID, uuid.NewString(), r.Revision+1, false
		r.Phase, r.Reason, r.Summary = Queued, "", ""
		dirty := map[string]bool{}
		found := c.NodeID == ""
		for i, step := range r.Steps {
			if step.NodeID == c.NodeID {
				found = true
				dirty[step.NodeID] = true
			}
			for _, id := range step.After {
				if dirty[id] {
					dirty[step.NodeID] = true
				}
			}
			if step.Phase == Succeeded && !dirty[step.NodeID] {
				continue
			}
			dirty[step.NodeID] = true
			step.ID, step.Phase, step.Result, step.Note, step.Approvals = uuid.NewString(), Queued, "", "", nil
			step.Unclaimed, step.PrivateQuestion = false, false
			step.Question, step.ReplyID, step.Steering = "", "", ""
			r.Steps[i] = step
		}
		if !found {
			return ErrConflict
		}
	case Amend, SelectTarget:
		if !r.Live() || r.StopIntent || r.Adopted {
			return ErrConflict
		}
		if c.Action == SelectTarget {
			if r.Reason != TargetRequired || c.Target == nil {
				return ErrConflict
			}
			if c.Question == "" || c.Question != r.TargetQuestion || len(c.Target.Members) > 0 || c.Target.All {
				return ErrConflict
			}
			for _, candidate := range r.Choices {
				target := candidate.Target
				if target.Kind == c.Target.Kind && target.Owner == c.Target.Owner && target.Conversation == c.Target.Conversation && target.New == c.Target.New {
					r.Request.Target = &target
					r.Phase, r.Reason, r.Choices, r.TargetQuestion = Queued, "", nil, ""
					return nil
				}
			}
			return ErrConflict
		} else if c.Text == "" && len(c.Files) == 0 {
			return ErrConflict
		}
		if len(r.Instructions) >= 32 {
			return ErrConflict
		}
		r.Request.Files = append(r.Request.Files, c.Files...)
		r.Instructions = append(r.Instructions, c.Text)
		if r.Phase == Waiting && r.Reason == Material && len(c.Files) > 0 {
			r.Phase, r.Reason, r.Question = Queued, "", ""
		}
	default:
		return ErrConflict
	}
	return nil
}
