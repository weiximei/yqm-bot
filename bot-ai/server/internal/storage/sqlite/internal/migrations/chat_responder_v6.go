package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// chatResponderV6 定义已有轮次表的新增列，沿用版本 5 的公共字段、索引和外键。
type chatResponderV6 struct {
	// ResponderID 是受理时选定的回复 Bot ID。旧轮次没有该值时保留 NULL。
	ResponderID *string `gorm:"type:text"`
}

// TableName 固定目标为现有轮次表。
func (chatResponderV6) TableName() string { return "bot_chat_turns" }

// migrateChatResponder 在版本事务内用 GORM 补充回复者列。
func migrateChatResponder(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &chatResponderV6{}); err != nil {
		return fmt.Errorf("迁移群聊回复身份: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 6"); err != nil {
		return fmt.Errorf("记录回复身份库版本: %w", err)
	}
	return nil
}
