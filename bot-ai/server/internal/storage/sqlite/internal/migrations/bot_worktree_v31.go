package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// botWorktreeV31 固定 Bot 每轮实际使用的独立工作区身份。
type botWorktreeV31 struct {
	// WorktreeID 为空时沿用旧会话目录逻辑。
	WorktreeID string `gorm:"column:worktree_id;type:text;not null;default:''"`
}

// TableName 选择既有 Bot 对话轮次表。
func (botWorktreeV31) TableName() string { return "bot_chat_turns" }

// migrateBotWorktreeV31 在原轮次上追加绑定并保留历史。
func migrateBotWorktreeV31(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &botWorktreeV31{}); err != nil {
		return fmt.Errorf("迁移 Bot 工作区绑定: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 31"); err != nil {
		return fmt.Errorf("记录 Bot 工作区版本: %w", err)
	}
	return nil
}
