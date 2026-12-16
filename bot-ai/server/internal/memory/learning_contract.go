package memory

import (
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/consolidation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/extraction"
)

// LearningAction 仅限当前范围的整理动作。
type LearningAction string

const (
	// SetPlan 配置独立授权。
	SetPlan LearningAction = "configure"
	// Organize 立即整理。
	Organize LearningAction = "run"
	// StopJob 取消指定作业。
	StopJob LearningAction = "cancel"
	// Acknowledge 核对不明调用。
	Acknowledge LearningAction = "acknowledge"
	// Accept 确认并独立保存。
	Accept LearningAction = "accept"
	// Reject 驳回并删除候选正文。
	Reject LearningAction = "reject"
	// Verify 核实本次成功复用。
	Verify LearningAction = "verify"
	// Counter 登记反例。
	Counter LearningAction = "counter"
	// ResolveCounter 解除已核对反例。
	ResolveCounter LearningAction = "resolve"
	// ArchiveDraft 标记草案已处理。
	ArchiveDraft LearningAction = "archive"
)

// JobState 持久化的整理作业状态。
type JobState string

const (
	// Queued 等待领取。
	Queued JobState = "queued"
	// Running 持有短租约。
	Running JobState = "running"
	// RetryWait 等待重试。
	RetryWait JobState = "retry_wait"
	// NeedsReview 调用结果待核对。
	NeedsReview JobState = "needs_review"
	// Cancelled 用户取消或授权变化。
	Cancelled JobState = "cancelled"
	// Failed 本地处理失败。
	Failed JobState = "failed"
	// Succeeded 已原子提交。
	Succeeded JobState = "succeeded"
)

// ReviewState 知识候选与流程的审核状态。
type ReviewState string

const (
	// Adopted 由两个独立回执生成的项目记忆。
	Adopted ReviewState = "adopted"
	// Suspended 自动记忆暂停，必须人工复核。
	Suspended ReviewState = "suspended"
	// Pending 未确认。
	Pending ReviewState = "pending"
	// Accepted 用户独立保存。
	Accepted ReviewState = "accepted"
	// Rejected 已拒绝或过期。
	Rejected ReviewState = "rejected"
	// Verified 人工核实步骤或工具报告成功。
	Verified ReviewState = "verified"
	// Disputed 存在未决反例。
	Disputed ReviewState = "disputed"
	// Archived 草案已处理或自动记忆已转为人工管理。
	Archived ReviewState = "archived"
)

// LearningPlan 独立于前台读取的学习授权。
type LearningPlan struct {
	// AutoAdopt 仅授权项目内预设的低风险检查方法，旧配置默认关闭。
	AutoAdopt bool `json:"autoAdopt,omitempty"`
	// AdoptSince 服务端记录的本次授权起始毫秒，关闭为零。
	AdoptSince int64 `json:"adoptSince,omitempty"`
	// Version 范围策略修订，初始零。
	Version int `json:"version"`
	// Automatic 自动处理新内容，默认关闭。
	Automatic bool `json:"automatic"`
	// Connection 显式授权的连接修订，空时仅本地规则。
	Connection string `json:"connection"`
	// Model 受限模型标识，不跟随主模型。
	Model string `json:"model"`
	// Limit 每日最大调用次数，默认五次。
	Limit int `json:"limit"`
	// Bytes 每日最大输入字节，默认65536。
	Bytes int `json:"bytes"`
}

// LearningCommand 一次带幂等身份的操作。
type LearningCommand struct {
	// RequestID 重试复用的UUID。
	RequestID string `json:"requestId"`
	// Scope 当前目录中的范围键。
	Scope string `json:"scope"`
	// Action 本次请求的唯一动作。
	Action LearningAction `json:"action"`
	// ID 目标作业或候选标识。
	ID string `json:"id"`
	// Version 预期修订。
	Version int `json:"version"`
	// Plan 配置时使用的完整授权。
	Plan LearningPlan `json:"plan"`
	// Since 主动回填起点毫秒，零表示仅增量。
	Since int64 `json:"since"`
	// Title 确认时的名称或核验条件。
	Title string `json:"title"`
	// Statement 确认正文或有序步骤。
	Statement string `json:"statement"`
}

// Job 一个可恢复批次的公开进度。
type Job struct {
	// Model 实际预留的提炼型号，空表示规则处理。
	Model string `json:"model"`
	// Connection 实际预留时的连接修订标识，无密钥。
	Connection string `json:"connection"`
	// ID 批次标识。
	ID string `json:"id"`
	// State 当前状态。
	State JobState `json:"state"`
	// At 创建毫秒。
	At int64 `json:"at"`
	// Since 回填起点毫秒，零为增量。
	Since int64 `json:"since"`
	// Attempts 本地尝试次数。
	Attempts int `json:"attempts"`
	// Added 新增候选数。
	Added int `json:"added"`
	// Checks 本批按任务和检查去重的有效工具回执数。
	Checks int `json:"checks"`
	// Merged 合并数。
	Merged int `json:"merged"`
	// Skipped 跳过的普通候选数。
	Skipped int `json:"skipped"`
	// Bytes 已预留的输入字节。
	Bytes int `json:"bytes"`
	// Usage 模型实际用量，空表示未知或未调用。
	Usage *ai.Usage `json:"usage"`
	// Note 降级或需核对原因，无原文。
	Note string `json:"note"`
}

// Review 当前范围的一项复盘，确认前不参与召回。
type Review struct {
	// Check 只由执行回执产生，普通手动或模型候选为空。
	Check consolidation.Check `json:"check,omitempty"`
	// ID 主题标识。
	ID string `json:"id"`
	// Version 审核版本。
	Version int `json:"version"`
	// State 审核状态。
	State ReviewState `json:"state"`
	// Kind 提炼类别。
	Kind extraction.Kind `json:"kind"`
	// Statement 建议正文或流程预览。
	Statement string `json:"statement"`
	// At 最近变更毫秒。
	At int64 `json:"at"`
	// Condition 人工核验条件或工具检查类别。
	Condition string `json:"condition"`
	// Steps 人工核验的顺序步骤或固定检查名。
	Steps string `json:"steps"`
	// Origins 对应原始轮次。
	Origins []string `json:"origins"`
	// Evidence 为每个原始任务提供当前可见的原话与可核验结果。
	Evidence []Observation `json:"evidence,omitempty"`
	// Failed 原任务或对应检查失败，不能视为验证。
	Failed bool `json:"failed"`
	// Semantic 是否使用模型建议。
	Semantic bool `json:"semantic"`
	// Job 提炼批次标识。
	Job string `json:"job"`
}

// Summary 按证据日期聚合的成长记录。
type Summary struct {
	// Failures 原始任务未完成的次数，不能推断根因。
	Failures int `json:"failures"`
	// Repeated 同一结论的额外证据次数。
	Repeated int `json:"repeated"`
	// Window 本地日或周。
	Window string `json:"window"`
	// Total 已复盘原始任务。
	Total int `json:"total"`
	// Confirmed 已确认条数。
	Confirmed int `json:"confirmed"`
	// Verified 独立验证数。
	Verified int `json:"verified"`
	// Negative 未解决反例数。
	Negative int `json:"negative"`
}

// LearningView 按范围只读返回近期作业与审核清单。
type LearningView struct {
	// Due 下次计划时间，毫秒，零表示暂停。
	Due int64 `json:"due"`
	// Next 下一页游标，零表示末页。
	Next int64 `json:"next"`
	// Plan 当前学习策略。
	Plan LearningPlan `json:"plan"`
	// Jobs 最近批次。
	Jobs []Job `json:"jobs"`
	// Reviews 可见候选和流程。
	Reviews []Review `json:"reviews"`
	// Reports 按日和周归纳。
	Reports []Summary `json:"reports"`
	// Count 本次可处理条数，上限二十。
	Count int `json:"count"`
	// Used 本日已调用次数。
	Used int `json:"used"`
	// Bytes 本日已预留字节。
	Bytes int `json:"bytes"`
}

// Observation 仅按需显示的来源摘要，不持久化回复或向模型转发。
type Observation struct {
	// Origin 原始轮次。
	Origin string `json:"origin"`
	// At 原始任务创建时间，毫秒。
	At int64 `json:"at"`
	// Input 已过滤的用户输入。
	Input string `json:"input"`
	// Outcome 公开结果摘录，敏感或无正文时为空。
	Outcome string `json:"outcome"`
	// Failed 请求终态失败，不代表具体根因。
	Failed bool `json:"failed"`
}
