package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// botExecutionReplyV19 扩展单条 Bot 回复的公开执行记录。
type botExecutionReplyV19 struct {
	// ExecutionRecords 是有界的工具动作和授权结果数组，旧回复默认为空数组。
	ExecutionRecords string `gorm:"type:text;not null;default:'[]'"`
}

// TableName 返回既有独立回复表。
func (botExecutionReplyV19) TableName() string { return "bot_chat_replies" }

// migrateBotExecutionV19 添加可归档的执行记录字段。
func migrateBotExecutionV19(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &botExecutionReplyV19{}); err != nil {
		return fmt.Errorf("迁移 Bot 执行记录: %w", err)
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 19")
	return err
}
