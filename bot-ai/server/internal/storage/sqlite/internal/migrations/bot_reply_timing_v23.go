package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// botReplyTimingV23 为独立 Bot 回复保留离开队列的实际时间。
type botReplyTimingV23 struct {
	// StartedAt 是开始执行的 Unix 毫秒；0 表示旧回复或尚未离开队列。
	StartedAt int64 `gorm:"not null;default:0"`
}

// TableName 返回原有独立回复表。
func (botReplyTimingV23) TableName() string { return "bot_chat_replies" }

// migrateBotReplyTimingV23 添加可缺省的开始时间，用于从已结算回复恢复耗时。
func migrateBotReplyTimingV23(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &botReplyTimingV23{}); err != nil {
		return fmt.Errorf("迁移 Bot 回复开始时间: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 23"); err != nil {
		return fmt.Errorf("记录 Bot 回复时间版本: %w", err)
	}
	return nil
}
