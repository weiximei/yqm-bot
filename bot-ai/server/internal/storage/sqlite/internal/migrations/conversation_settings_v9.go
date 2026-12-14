package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// conversationSettingsV9 在原会话表增加已验证的设置快照，复用公共 revision 列。
type conversationSettingsV9 struct {
	// SettingsJSON 是当前会话偏好的 JSON。NULL 沿用文本聊天的默认能力与配置。
	SettingsJSON *string `gorm:"column:settings_json;type:text"`
}

// TableName 定位已有会话表，保留原主键、公共字段和消息关联。
func (conversationSettingsV9) TableName() string { return "bot_conversations" }

// turnSettingsV9 记录受理时实际使用的会话设置版本。
type turnSettingsV9 struct {
	// SettingsRevision 是运行时会话设置的版本，旧轮次和未设置的会话为 0。
	SettingsRevision int64 `gorm:"not null;default:0"`
}

// TableName 定位已有运行轮次表。
func (turnSettingsV9) TableName() string { return "bot_chat_turns" }

// migrateConversationSettings 在同一 SQLite 事务追加偏好字段与运行版本。
func migrateConversationSettings(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&conversationSettingsV9{}, &turnSettingsV9{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移会话设置: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 9"); err != nil {
		return fmt.Errorf("记录会话设置库版本: %w", err)
	}
	return nil
}
