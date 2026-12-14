package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// chatReplyV7 保存一次对话轮次下某位成员的独立回复状态和配置版本。
type chatReplyV7 struct {
	HistoryFieldsV4
	// TurnID 是父轮次的稳定请求 ID。
	TurnID string `gorm:"type:text;not null;uniqueIndex:chat_reply_member,priority:1"`
	// ResponderID 是受理时确认的成员身份，同一轮内唯一。
	ResponderID string `gorm:"type:text;not null;uniqueIndex:chat_reply_member,priority:2"`
	// State 是排队、生成或已结算状态，不影响其他成员的结果。
	State string `gorm:"type:text;not null;check:chat_reply_state,state IN ('queued','running','completed','failed','interrupted')"`
	// ConfigurationVersion 是收到请求时使用的成员配置版本。
	ConfigurationVersion int64 `gorm:"not null"`
}

// TableName 固定独立回复表名，ID 对应 bot_messages 的回复记录。
func (chatReplyV7) TableName() string { return "bot_chat_replies" }

// migrateChatReplies 在同一事务用 GORM 建表并升级版本，原轮次和消息继续保留。
func migrateChatReplies(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &chatReplyV7{}); err != nil {
		return fmt.Errorf("迁移群聊独立回复: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 7"); err != nil {
		return fmt.Errorf("记录独立回复库版本: %w", err)
	}
	return nil
}
