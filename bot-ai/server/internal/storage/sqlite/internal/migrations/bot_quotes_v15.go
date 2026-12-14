package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// botMessageQuoteV15 在既有消息表保存用户本次主动引用的关系。
type botMessageQuoteV15 struct {
	// QuotedMessageID 是同会话旧消息的稳定 ID，没引用的旧消息或 Bot 回复留空。
	QuotedMessageID *string `gorm:"column:quoted_message_id;type:text"`
}

// TableName 返回既有消息表，字段由事务内的迁移添加。
func (botMessageQuoteV15) TableName() string { return "bot_messages" }

// migrateBotQuotesV15 增加可空引用字段，不填造旧消息的来源关系。
func migrateBotQuotesV15(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &botMessageQuoteV15{}); err != nil {
		return fmt.Errorf("迁移 Bot 消息引用: %w", err)
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 15")
	return err
}
