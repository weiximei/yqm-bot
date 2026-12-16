package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// dialogueScopesV36 保存会话序号。
type dialogueScopesV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Sequence 是流内单调递增的正序号，初始为零。
	Sequence int64 `gorm:"not null"`
}

// TableName 固定会话序号的表名。
func (dialogueScopesV36) TableName() string { return "dialogue_scopes" }

// dialogueRequestsV36 保存幂等受理。
type dialogueRequestsV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Scope 是会话或运行的稳定作用域。
	Scope string `gorm:"not null;index"`
	// Digest 是规范输入或内容的 SHA-256。
	Digest string `gorm:"not null"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定幂等受理的表名。
func (dialogueRequestsV36) TableName() string { return "dialogue_requests" }

// dialogueMessagesV36 保存有序消息。
type dialogueMessagesV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Scope 是会话或运行的稳定作用域。
	Scope string `gorm:"type:text REFERENCES dialogue_scopes(id) DEFERRABLE INITIALLY DEFERRED;not null;uniqueIndex:seq_dialogue_messages"`
	// Sequence 是流内单调递增的正序号，初始为零。
	Sequence int64 `gorm:"not null;uniqueIndex:seq_dialogue_messages"`
	// TaskID 是所属任务 ID，无关联的消息使用空串。
	TaskID string `gorm:"not null;index"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定有序消息的表名。
func (dialogueMessagesV36) TableName() string { return "dialogue_messages" }

// dialoguePreferencesV36 保存发言偏好。
type dialoguePreferencesV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定发言偏好的表名。
func (dialoguePreferencesV36) TableName() string { return "dialogue_preferences" }

// dialogueAttachmentsV36 保存受控资料副本。
type dialogueAttachmentsV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Scope 是会话或运行的稳定作用域。
	Scope string `gorm:"not null;index"`
	// Digest 是规范输入或内容的 SHA-256。
	Digest string `gorm:"not null"`
	// FileName 是仅供展示的文件名。
	FileName string `gorm:"not null"`
	// Data 是已验证的不可变内容。
	Data []byte `gorm:"not null"`
	// Expires 是临时资料过期 Unix 毫秒，零表示已绑定。
	Expires int64 `gorm:"not null;index"`
}

// TableName 固定受控资料副本的表名。
func (dialogueAttachmentsV36) TableName() string { return "dialogue_attachments" }

// dialogueMessageFilesV36 保存已受理的附件引用。
type dialogueMessageFilesV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// MessageID 是关联的持久消息 ID。
	MessageID string `gorm:"type:text REFERENCES dialogue_messages(id) DEFERRABLE INITIALLY DEFERRED;not null"`
	// FileID 是已验证的资料身份。
	FileID string `gorm:"type:text REFERENCES dialogue_attachments(id) DEFERRABLE INITIALLY DEFERRED;not null;index"`
}

// TableName 固定已受理的附件引用的表名。
func (dialogueMessageFilesV36) TableName() string { return "dialogue_message_files" }

// tasksV36 保存任务当前投影。
type tasksV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Scope 是会话或运行的稳定作用域。
	Scope string `gorm:"not null;index"`
	// Phase 是独立于公共状态的执行阶段。
	Phase string `gorm:"not null;index"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定任务当前投影的表名。
func (tasksV36) TableName() string { return "tasks" }

// taskMessagesV36 保存任务与消息关联。
type taskMessagesV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// TaskID 是所属任务 ID，无关联的消息使用空串。
	TaskID string `gorm:"type:text REFERENCES tasks(id) DEFERRABLE INITIALLY DEFERRED;not null;index"`
	// MessageID 是关联的持久消息 ID。
	MessageID string `gorm:"type:text REFERENCES dialogue_messages(id) DEFERRABLE INITIALLY DEFERRED;not null"`
}

// TableName 固定任务与消息关联的表名。
func (taskMessagesV36) TableName() string { return "task_messages" }

// taskCommandsV36 保存目标修订与控制回执。
type taskCommandsV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// TaskID 是所属任务 ID，无关联的消息使用空串。
	TaskID string `gorm:"type:text REFERENCES tasks(id) DEFERRABLE INITIALLY DEFERRED;not null;index"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定目标修订与控制回执的表名。
func (taskCommandsV36) TableName() string { return "task_commands" }

// workflowRunsV36 保存运行历史。
type workflowRunsV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// TaskID 是所属任务 ID，无关联的消息使用空串。
	TaskID string `gorm:"type:text REFERENCES tasks(id) DEFERRABLE INITIALLY DEFERRED;not null;index"`
	// Phase 是独立于公共状态的执行阶段。
	Phase string `gorm:"not null;index"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定运行历史的表名。
func (workflowRunsV36) TableName() string { return "workflow_runs" }

// workflowPlansV36 保存不可变计划。
type workflowPlansV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// RunID 是所属运行 ID。
	RunID string `gorm:"type:text REFERENCES workflow_runs(id) DEFERRABLE INITIALLY DEFERRED;not null;index"`
	// Number 是从一开始的计划修订号。
	Number int64 `gorm:"not null"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定不可变计划的表名。
func (workflowPlansV36) TableName() string { return "workflow_plans" }

// workflowNodesV36 保存当前节点检查点。
type workflowNodesV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// RunID 是所属运行 ID。
	RunID string `gorm:"type:text REFERENCES workflow_runs(id) DEFERRABLE INITIALLY DEFERRED;not null;index"`
	// Phase 是独立于公共状态的执行阶段。
	Phase string `gorm:"not null;index"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定当前节点检查点的表名。
func (workflowNodesV36) TableName() string { return "workflow_nodes" }

// workflowAttemptsV36 保存执行尝试。
type workflowAttemptsV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// RunID 是所属运行 ID。
	RunID string `gorm:"type:text REFERENCES workflow_runs(id) DEFERRABLE INITIALLY DEFERRED;not null;index"`
	// NodeID 是本次尝试所属节点。
	NodeID string `gorm:"type:text REFERENCES workflow_nodes(id) DEFERRABLE INITIALLY DEFERRED;not null"`
	// Phase 是独立于公共状态的执行阶段。
	Phase string `gorm:"not null;index"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定执行尝试的表名。
func (workflowAttemptsV36) TableName() string { return "workflow_attempts" }

// taskBindingsV36 保存目标执行归属。
type taskBindingsV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// TaskID 是所属任务 ID，无关联的消息使用空串。
	TaskID string `gorm:"type:text REFERENCES tasks(id) DEFERRABLE INITIALLY DEFERRED;not null;index"`
	// RunID 是所属运行 ID。
	RunID string `gorm:"type:text REFERENCES workflow_runs(id) DEFERRABLE INITIALLY DEFERRED;not null;index"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定目标执行归属的表名。
func (taskBindingsV36) TableName() string { return "task_bindings" }

// taskReceiptsV36 保存问题消费与审批记录。
type taskReceiptsV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// TaskID 是所属任务 ID，无关联的消息使用空串。
	TaskID string `gorm:"type:text REFERENCES tasks(id) DEFERRABLE INITIALLY DEFERRED;not null;index"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定问题消费与审批记录的表名。
func (taskReceiptsV36) TableName() string { return "task_receipts" }

// workflowWaitsV36 保存等待原因与回复令牌。
type workflowWaitsV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// RunID 是所属运行 ID。
	RunID string `gorm:"type:text REFERENCES workflow_runs(id) DEFERRABLE INITIALLY DEFERRED;not null;index"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定等待原因与回复令牌的表名。
func (workflowWaitsV36) TableName() string { return "workflow_waits" }

// workflowEventsV36 保存有序事件日志。
type workflowEventsV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Scope 是会话或运行的稳定作用域。
	Scope string `gorm:"type:text REFERENCES workflow_cursors(id) DEFERRABLE INITIALLY DEFERRED;not null;uniqueIndex:seq_workflow_events"`
	// Sequence 是流内单调递增的正序号，初始为零。
	Sequence int64 `gorm:"not null;uniqueIndex:seq_workflow_events"`
	// Payload 是事务内编码的 JSON 快照。
	Payload string `gorm:"not null"`
}

// TableName 固定有序事件日志的表名。
func (workflowEventsV36) TableName() string { return "workflow_events" }

// workflowCursorsV36 保存有界日志高水位。
type workflowCursorsV36 struct {
	// Common 是本机统一的十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Sequence 是流内单调递增的正序号，初始为零。
	Sequence int64 `gorm:"not null"`
}

// TableName 固定有界日志高水位的表名。
func (workflowCursorsV36) TableName() string { return "workflow_cursors" }

// migrateWorkflowV36 在同一事务内建立对话、执行、恢复及事件结构，保留旧轮次供投影。
// 消息、附件关联和计划可能先于任务或运行写入。使用列级延迟外键在提交时检查完整归属，
// 保留事务内的事件生成顺序，也让恢复时的孤立关联无法提交。
func migrateWorkflowV36(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&dialogueScopesV36{}, &dialogueRequestsV36{}, &dialogueMessagesV36{}, &dialoguePreferencesV36{}, &dialogueAttachmentsV36{}, &dialogueMessageFilesV36{}, &tasksV36{}, &taskMessagesV36{}, &taskCommandsV36{}, &workflowRunsV36{}, &workflowPlansV36{}, &workflowNodesV36{}, &workflowAttemptsV36{}, &taskBindingsV36{}, &taskReceiptsV36{}, &workflowWaitsV36{}, &workflowEventsV36{}, &workflowCursorsV36{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("初始化任务运行时 %T: %w", model, err)
		}
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version=36")
	return err
}
