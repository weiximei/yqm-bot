package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// chatRetryV8 在已有轮次表增加重试归属，沿用原公共字段和会话约束。
type chatRetryV8 struct {
	// RetryOf 是同一会话首次回复的消息 ID，普通发送默认为 NULL。
	RetryOf *string `gorm:"type:text"`
}

// TableName 固定重试字段写入原轮次表。
func (chatRetryV8) TableName() string { return "bot_chat_turns" }

// migrateChatRetry 使用 GORM 增加可空的重试字段，保留原轮次和消息。
func migrateChatRetry(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &chatRetryV8{}); err != nil {
		return fmt.Errorf("迁移单聊重试归属: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 8"); err != nil {
		return fmt.Errorf("记录单聊重试库版本: %w", err)
	}
	return nil
}
