// Package handoff 定义主 Bot 和本机测试服务之间的有限交接协议。只传任务引用和授权文字。
// 例如由启动入口调用 testingService.ConnectHandoffs(engine, authorize)，生命周期随测试服务。
package handoff

import (
	"context"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// Phase 区分模型交付、用户审批及真实浏览器终态。
type Phase string

const (
	Idle      Phase = "idle"      // 尚无交接。
	Preparing Phase = "preparing" // 已登记开发和测试准备任务。
	Ready     Phase = "ready"     // 等待部署和用户核对。
	Running   Phase = "running"   // 已绑定本轮测试请求。
	Defect    Phase = "defect"    // 业务断言失败，等待分享决定。
	Repairing Phase = "repairing" // 等待开发答复，不能据此认定部署成功。
	Passed    Phase = "passed"    // 全部规则均有有效证据。
	Blocked   Phase = "blocked"   // 需要人工排查，禁止自动继续。
	Stopping  Phase = "stopping"  // 已冻结派发，等待明确归属的任务收尾。
	Stopped   Phase = "stopped"   // 已终止，保留历史。
)

// Action 是可信工作台可发起的有限操作，模型无此入口。
type Action string

const (
	Read    Action = "read"    // 仅查询。
	Begin   Action = "begin"   // 明确授权向群内两位成员派发。
	Confirm Action = "confirm" // 确认一次完整任务验收。
	Repair  Action = "repair"  // 确认发送当前脱敏缺陷。
	Stop    Action = "stop"    // 拒绝继续分享或停止整项协作。
)

// Command 绑定当前群会话和乐观版本。参数只随确认传递，不写入交接记录。
type Command struct {
	Action     Action            `json:"action"`         // 操作。
	Group      string            `json:"groupId"`        // 群身份。
	Session    string            `json:"conversationId"` // 真实会话。
	Task       string            `json:"testTaskId"`     // 已关联任务。
	Revision   int               `json:"revision"`       // 上次读取版本。
	Developer  string            `json:"developerId"`    // 开发成员。
	Tester     string            `json:"testerId"`       // 测试成员。
	Brief      string            `json:"brief"`          // 本轮批准分享到群的需求。
	Token      string            `json:"token"`          // 提交时的验收预览。
	Parameters map[string]string `json:"parameters"`     // 本轮非敏感参数。
	Auto       bool              `json:"auto"`           // 明确授权自动分享失败坐标。
	Limit      int               `json:"limit"`          // 修复次数，1 到 2。
	Minutes    int               `json:"minutes"`        // 总预算，1 到 30 分钟。
}

// Job 只记录真实主 Bot 任务及子图引用，不复制成员答复。
type Job struct {
	ID      string     `json:"taskId"`     // 同时是主对话消息身份。
	Member  string     `json:"memberId"`   // 指定群成员。
	Graph   string     `json:"graphRunId"` // 主任务首次运行身份。
	Node    string     `json:"nodeId"`     // 群内派发节点。
	Attempt string     `json:"attemptId"`  // 真实目标轮次。
	Phase   task.Phase `json:"phase"`      // 服务端回读的阶段。
}

// Record 是每个群会话关联任务的最新交接。历史测试证据沿运行号读取。
type Record struct {
	Pending bool   `json:"receiptPending,omitempty"` // 终态已落库，主对话摘要尚待送达。
	Detail  string `json:"detail,omitempty"`         // 仅在工作台查看的本机缺陷摘要。

	ID          string    `json:"id"`                  // 唯一协作身份。
	Group       string    `json:"groupId"`             // 本轮群。
	Session     string    `json:"conversationId"`      // 原始群会话。
	Task        string    `json:"testTaskId"`          // 关联验收任务。
	Project     string    `json:"projectId"`           // 冻结项目。
	Environment string    `json:"environmentId"`       // 冻结环境。
	Requirement int       `json:"requirementRevision"` // 需求版本。
	Revision    int       `json:"revision"`            // 每次变更递增。
	Phase       Phase     `json:"phase"`               // 当前等待边界。
	Note        string    `json:"note"`                // 用户可见原因。
	Jobs        []Job     `json:"jobs"`                // 开发、准备及历次修复。
	Deadline    time.Time `json:"deadline"`            // 首次授权开始的硬截止时间。
	Limit       int       `json:"limit"`               // 修复上限。
	Auto        bool      `json:"auto"`                // 仅允许发送固定格式的坐标。
	Digest      string    `json:"assetRefs"`           // 已确认规则、执行定义和输入摘要。
	Version     string    `json:"deploymentVersion"`   // 最近一次验收部署。
	Proposal    string    `json:"proposalId"`          // 本轮验收幂等请求身份。
	Run         string    `json:"testRunId"`           // 当前或最近一次真实运行。
	Previous    string    `json:"previousRunId"`       // 上次验收，首轮为空。
	Failures    []string  `json:"failures"`            // 已见失败指纹，禁止重复修复。
	Share       string    `json:"share"`               // 当前可批准的最小脱敏内容。
}

// Terminal 判断是否可明确新开一项协作。
func (r Record) Terminal() bool {
	return r.Phase == Idle || r.Phase == Passed || r.Phase == Stopped || r.Phase == Blocked
}

// CanRepair 在派发前重新检查更严格的用户额度和系统上限。
func (r Record) CanRepair(now time.Time) bool {
	return r.Phase == Defect && r.Share != "" && len(r.Jobs) >= 2 && len(r.Jobs) < 2+min(2, r.Limit) && now.Before(r.Deadline)
}

// Bridge 由主 Bot 适配器实现。派发走现有 Graph，读取和停止只允许相同运行。
type Bridge interface {
	// Report 为本机主对话追加同一交接的唯一终态，不发给群成员。
	Report(context.Context, Record) error
	// Dispatch 仅提交新任务，不等待模型。
	Dispatch(context.Context, Record, Job, string) error
	// Inspect 回读并可申请停止明确归属的首次运行。
	Inspect(context.Context, Record, Job, bool) (Job, error)
}

// Authorize 由启动入口实时核验群、成员、会话和工具授权，失败关闭新派发。
type Authorize func(context.Context, Record) bool
