package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// botTurnResultV14 为既有轮次保存显式的结果确认开关。
type botTurnResultV14 struct {
	// Requested 为 true 时完成后显示待确认结果，旧轮次默认 false。
	Requested int `gorm:"column:result_requested;type:integer;not null;default:0"`
	// RuntimeOverride 为 1 时禁止用当前 Bot 默认快照重试原请求。
	RuntimeOverride int `gorm:"column:runtime_override;type:integer;not null;default:0"`
}

// TableName 返回已存在的轮次表。
func (botTurnResultV14) TableName() string { return "bot_chat_turns" }

// botReplyResultV14 为现有回复增加确认时刻。
type botReplyResultV14 struct {
	// AcceptedAt 是首次接受的 Unix 毫秒，未接受时为空。
	AcceptedAt *int64 `gorm:"column:result_accepted_at"`
}

// TableName 返回已存在的回复表。
func (botReplyResultV14) TableName() string { return "bot_chat_replies" }

// migrateBotResultsV14 保存用户显式开启的结果确认与接受时刻。旧轮次保留普通正文语义。
func migrateBotResultsV14(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&botTurnResultV14{}, &botReplyResultV14{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移 Bot 结果确认: %w", err)
		}
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 14")
	return err
}
