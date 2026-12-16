package migrations

import (
	"context"
	"database/sql"
)

// feedbackModelSettingsV37 保存每连接独立表达设置。
type feedbackModelSettingsV37 struct {
	// Common 复用本地十一列，revision 为设置或事实修订。
	Common localFieldsV11 `gorm:"embedded"`
	// Mode 是选择策略，缺省 auto。
	Mode string `gorm:"not null"`
	// ModelID 是手动型号，其他模式为空。
	ModelID string `gorm:"not null"`
}

// TableName 固定每连接独立表达设置对应表名。
func (feedbackModelSettingsV37) TableName() string { return "feedback_model_settings" }

// feedbackSettingRequestsV37 保存幂等设置响应。
type feedbackSettingRequestsV37 struct {
	// Common 复用本地十一列，revision 为设置或事实修订。
	Common localFieldsV11 `gorm:"embedded"`
	// ConnectionKey 是原连接键，删除时同步清理。
	ConnectionKey string `gorm:"not null;index"`
	// Digest 是规范请求的 SHA256。
	Digest string `gorm:"not null"`
	// Payload 是首次成功响应 JSON。
	Payload string `gorm:"not null"`
}

// TableName 固定幂等设置响应对应表名。
func (feedbackSettingRequestsV37) TableName() string { return "feedback_setting_requests" }

// dialogueFeedbackV37 保存唯一发布记录，主键沿用消息 ID。
type dialogueFeedbackV37 struct {
	// Common 复用本地十一列，revision 为设置或事实修订。
	Common localFieldsV11 `gorm:"embedded"`
	// Scope 是对话作用域。
	Scope string `gorm:"not null;index"`
	// TaskID 是任务身份。
	TaskID string `gorm:"not null;type:text REFERENCES tasks(id) DEFERRABLE INITIALLY DEFERRED;index"`
	// RunID 是原始运行。
	RunID string `gorm:"not null;type:text REFERENCES workflow_runs(id) DEFERRABLE INITIALLY DEFERRED;index:feedback_run"`
	// Purpose 是回执 ack 或阶段 milestone。
	Purpose string `gorm:"not null;index:feedback_run"`
	// Phase 是发布状态，终态不可逆。
	Phase string `gorm:"not null;index:feedback_due"`
	// Deadline 是候选截止 Unix 毫秒。
	Deadline int64 `gorm:"not null;index:feedback_due"`
	// Payload 是事实与冻结的表达设置 JSON，终态清空。
	Payload string `gorm:"not null"`
	// Source 是发布来源，未发布为空。
	Source string `gorm:"not null"`
	// Reason 是无敏感信息的结果码。
	Reason string `gorm:"not null"`
}

// TableName 固定反馈发布表名，主键沿用消息 ID。
func (dialogueFeedbackV37) TableName() string { return "dialogue_feedback" }

// feedbackModelCallsV37 保存实际表达调用，主键为调用 ID。
type feedbackModelCallsV37 struct {
	// Common 复用本地十一列，revision 为设置或事实修订。
	Common localFieldsV11 `gorm:"embedded"`
	// FeedbackID 是唯一反馈记录。
	FeedbackID string `gorm:"not null;type:text REFERENCES dialogue_feedback(id);uniqueIndex"`
	// ConnectionKey 是计费连接键。
	ConnectionKey string `gorm:"not null;index"`
	// Provider 是发言品牌。
	Provider string `gorm:"not null"`
	// ModelID 是已确认的模型。
	ModelID string `gorm:"not null"`
	// SessionID 是 Bot 或 Agent 会话 ID，主会话为 main-bot。
	SessionID string `gorm:"not null;index"`
	// Agent 为来源标记，1 对应 Agent，0 对应 Bot。
	Agent int `gorm:"not null"`
	// Purpose 是用途 ack 或 milestone。
	Purpose string `gorm:"not null"`
	// StartedAt 是启动 Unix 毫秒。
	StartedAt int64 `gorm:"not null;index"`
	// Outcome 是调用结果，未结为 unknown。
	Outcome string `gorm:"not null"`
	// DurationMs 是调用到返回毫秒数，未知为零。
	DurationMs int64 `gorm:"not null"`
	// CandidateAt 是完整候选的 Unix 毫秒，缺失为空。
	CandidateAt *int64
	// CleanupMs 是取消至实际退出的毫秒，未取消为空。
	CleanupMs *int64
	// InputTokens 是输入量，未上报为空。
	InputTokens *int64
	// OutputTokens 是输出量，未上报为空。
	OutputTokens *int64
	// CachedTokens 是缓存量，未上报为空。
	CachedTokens *int64
	// CostMicroUSD 是百万分之一美元，未上报为空。
	CostMicroUSD *int64
}

// TableName 固定表达调用表名，主键为调用 ID。
func (feedbackModelCallsV37) TableName() string { return "feedback_model_calls" }

// feedbackModelHealthV37 保存按连接代次、设置与型号隔离的暂停状态。
type feedbackModelHealthV37 struct {
	// Common 复用本地十一列，revision 为设置或事实修订。
	Common localFieldsV11 `gorm:"embedded"`
	// ConnectionKey 是连接键，删除时同步清理。
	ConnectionKey string `gorm:"not null;index"`
	// Failures 是连续失败次数，成功归零。
	Failures int `gorm:"not null"`
	// RetryAt 是暂停至 Unix 毫秒，零表示未暂停，负值表示不可用。
	RetryAt int64 `gorm:"not null"`
}

// TableName 固定连接暂停状态表名。
func (feedbackModelHealthV37) TableName() string { return "feedback_model_health" }

// migrateFeedbackV37 仅创建新表，旧会话、连接偏好及已发消息保持原状。
func migrateFeedbackV37(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&feedbackModelSettingsV37{}, &feedbackSettingRequestsV37{}, &dialogueFeedbackV37{}, &feedbackModelCallsV37{}, &feedbackModelHealthV37{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version=37")
	return err
}
