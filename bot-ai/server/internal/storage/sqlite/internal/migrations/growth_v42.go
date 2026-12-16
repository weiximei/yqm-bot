package migrations

import (
	"context"
	"database/sql"
)

// dailysettingsV42 主对话主动消息日程，主键为会话，修订用于并发保存。
type dailysettingsV42 struct {
	// Common 包含字符串主键、修订、创建及更新毫秒等十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Payload 只保存该记录的类型化业务字段 JSON，不保存认证凭据。
	Payload string `gorm:"not null"`
	// Seen 已读的最后一条主动消息序号，初始为零。
	Seen int64 `gorm:"not null;default:0"`
}

// TableName 固定主对话主动消息日程，主键为会话，修订用于并发保存。
func (dailysettingsV42) TableName() string { return "main_bot_proactive_settings" }

// followV42 用户关注或已联系话题，主键为来源消息，不复制原文。
type followV42 struct {
	// Common 包含字符串主键、修订、创建及更新毫秒等十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Payload 只保存该记录的类型化业务字段 JSON，不保存认证凭据。
	Payload string `gorm:"not null"`
}

// TableName 固定用户关注或已联系话题，主键为来源消息，不复制原文。
func (followV42) TableName() string { return "main_bot_followups" }

// deliveryV42 单主会话按计划日期去重，主键为本地日期。
type deliveryV42 struct {
	// Common 包含字符串主键、修订、创建及更新毫秒等十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Payload 只保存该记录的类型化业务字段 JSON，不保存认证凭据。
	Payload string `gorm:"not null"`
	// Message 成功后关联公开消息，未投递为空。
	Message string `gorm:"not null;default:'';index"`
}

// TableName 固定单主会话按计划日期去重，主键为本地日期。
func (deliveryV42) TableName() string { return "main_bot_daily_deliveries" }

// reminderV42 项目内提示开关，主键为项目范围。
type reminderV42 struct {
	// Common 包含字符串主键、修订、创建及更新毫秒等十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Payload 只保存该记录的类型化业务字段 JSON，不保存认证凭据。
	Payload string `gorm:"not null"`
}

// TableName 固定项目内提示开关，主键为项目范围。
func (reminderV42) TableName() string { return "memory_reminder_preferences" }

// decisionV42 待办的忽略证据与暂缓截止毫秒，主键为事项 ID。
type decisionV42 struct {
	// Common 包含字符串主键、修订、创建及更新毫秒等十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Payload 只保存该记录的类型化业务字段 JSON，不保存认证凭据。
	Payload string `gorm:"not null"`
	// Owner 关联记忆或流程，便于撤回清理。
	Owner string `gorm:"not null;index"`
}

// TableName 固定待办的忽略证据与暂缓截止毫秒，主键为事项 ID。
func (decisionV42) TableName() string { return "memory_reminder_states" }

// linkV42 两条项目记忆的有向关系，主键是范围和排序后端点的摘要。
type linkV42 struct {
	// Common 包含字符串主键、修订、创建及更新毫秒等十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Payload 只保存该记录的类型化业务字段 JSON，不保存认证凭据。
	Payload string `gorm:"not null"`
	// Source 例外或关联的发起记忆。
	Source string `gorm:"not null;index"`
	// Target 通则或另一条相关记忆。
	Target string `gorm:"not null;index"`
}

// TableName 固定两条项目记忆的有向关系，主键是范围和排序后端点的摘要。
func (linkV42) TableName() string { return "memory_relations" }

// ratingV42 用户对一次提供的反馈，主键为使用记录 ID。
type ratingV42 struct {
	// Common 包含字符串主键、修订、创建及更新毫秒等十一列。
	Common localFieldsV11 `gorm:"embedded"`
	// Payload 只保存该记录的类型化业务字段 JSON，不保存认证凭据。
	Payload string `gorm:"not null"`
}

// TableName 固定用户对一次提供的反馈，主键为使用记录 ID。
func (ratingV42) TableName() string { return "memory_usage_feedback" }

// migrateGrowth 在升级事务内建立日程、关系和评价，不自动开启或回填旧内容。
func migrateGrowth(ctx context.Context, tx *sql.Tx) error {
	for _, m := range []any{&dailysettingsV42{}, &followV42{}, &deliveryV42{}, &reminderV42{}, &decisionV42{}, &linkV42{}, &ratingV42{}} {
		if err := migrateModel(ctx, tx, m); err != nil {
			return err
		}
	}
	for _, q := range []string{
		"CREATE INDEX IF NOT EXISTS growth_source_time ON learning_sources(scope,create_time,origin)",
		"CREATE INDEX IF NOT EXISTS growth_review_state ON learning_reviews(scope,status,update_time)",
		"CREATE INDEX IF NOT EXISTS growth_usage_turn ON memory_usage(turn,sent,memory_id)",
		`CREATE TRIGGER IF NOT EXISTS growth_forget AFTER DELETE ON memories BEGIN
 DELETE FROM memory_relations WHERE source=OLD.id OR target=OLD.id;
 DELETE FROM memory_reminder_states WHERE owner=OLD.id; END`,
		`CREATE TRIGGER IF NOT EXISTS growth_forget_usage AFTER DELETE ON memory_usage BEGIN DELETE FROM memory_usage_feedback WHERE id=OLD.id; END`,
		`CREATE TRIGGER IF NOT EXISTS growth_remove_draft AFTER DELETE ON learning_reviews BEGIN DELETE FROM memory_reminder_states WHERE owner=OLD.id; END`,
		"PRAGMA user_version=42",
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}
