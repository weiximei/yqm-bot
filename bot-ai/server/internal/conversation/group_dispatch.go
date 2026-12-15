package conversation

// GroupPhase 是群负责人的公开状态。
type GroupPhase string

const (
	// GroupRouting 等待第一个成员接手。
	GroupRouting GroupPhase = "routing"
	// GroupAssigned 表示至少一位成员确实开始。
	GroupAssigned GroupPhase = "assigned"
	// GroupReviewing 根据已保存的步骤结果核对交付。
	GroupReviewing GroupPhase = "reviewing"
	// GroupComplete 表示必要步骤全部提交有效结果。
	GroupComplete GroupPhase = "complete"
	// GroupAnswered 表示负责人已直接答复，本轮无需启动成员。
	GroupAnswered GroupPhase = "answered"
	// GroupNeedsGoal 表示负责人需要用户补充目标，再决定如何分工。
	GroupNeedsGoal GroupPhase = "needs-goal"
	// GroupNeedsMember 表示分工存在冲突或超出自动接力范围，需要用户指定成员。
	GroupNeedsMember GroupPhase = "needs-member"
	// GroupUnavailable 表示选定的成员无法启动。
	GroupUnavailable GroupPhase = "unavailable"
	// GroupIncomplete 表示已有步骤结束但交付不完整。
	GroupIncomplete GroupPhase = "incomplete"
	// GroupCancelled 表示整轮已取消，剩余步骤不再启动。
	GroupCancelled GroupPhase = "cancelled"
)

// GroupStepState 是计划内成员的公开接手状态。
type GroupStepState string

const (
	// GroupStepWaiting 等待依赖确认或等待首次接手。
	GroupStepWaiting GroupStepState = "waiting"
	// GroupStepQueued 等待正在使用该成员的其他任务结束。
	GroupStepQueued GroupStepState = "queued"
	// GroupStepRunning 该成员已开始处理其步骤。
	GroupStepRunning GroupStepState = "running"
	// GroupStepComplete 该步骤已保存可供后续使用的结果。
	GroupStepComplete GroupStepState = "complete"
	// GroupStepFailed 该步骤未取得可用结果。
	GroupStepFailed GroupStepState = "failed"
	// GroupStepUnavailable 表示指定成员暂时无法领取这项接力。
	GroupStepUnavailable GroupStepState = "unavailable"
	// GroupStepCancelled 该步骤已取消或依赖未完成。
	GroupStepCancelled GroupStepState = "cancelled"
)

// GroupQueueCause 区分等待设备额度与等待指定成员空闲。
type GroupQueueCause string

const (
	// GroupQueueCapacity 表示本机模型额度暂满。
	GroupQueueCapacity GroupQueueCause = "capacity"
	// GroupQueueMember 表示指定成员正在处理其他任务。
	GroupQueueMember GroupQueueCause = "member"
)

// GroupDispatch 保存负责人答复或分工进度，随原始用户消息归档。
type GroupDispatch struct {
	// Phase 是负责人的实际协调状态。
	Phase GroupPhase `json:"phase"`
	// Steps 保存受理时冻结的成员及其执行顺序。
	Steps []GroupStep `json:"steps"`
	// Reason 是负责人直接回复的正文或需要处理的公开原因，无说明时省略。
	Reason string `json:"reason,omitempty"`
}

// GroupStep 通过本轮回复身份和依赖身份标识一项分工。
type GroupStep struct {
	// ReplyID 指向本轮独立回复。
	ReplyID string `json:"replyId"`
	// Speaker 是已确认的实际成员。
	Speaker ReplySpeaker `json:"speaker"`
	// Task 是这位成员承担的用户目标片段。
	Task string `json:"task"`
	// After 指向本轮唯一直接上游回复，首项省略。
	After string `json:"after,omitempty"`
	// State 是实际接手和结算状态。
	State GroupStepState `json:"state"`
	// QueueCause 仅排队中提供，说明实际阻塞来源。
	QueueCause GroupQueueCause `json:"queueCause,omitempty"`
}
