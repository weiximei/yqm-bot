package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// botContextSnapshotV16 保存 Bot 会话的内部历史摘录及其覆盖位置。
type botContextSnapshotV16 struct {
	// 复用历史表公共列。ID 是摘要快照身份，创建和更新时间为 Unix 毫秒。
	HistoryFieldsV4
	// ConversationID 是该快照唯一所属的 Bot 会话。
	ConversationID string `gorm:"type:text;not null;uniqueIndex:bot_context_checkpoint,priority:1"`
	// Conversation 让数据库校验会话归属。
	Conversation botConversationV4 `gorm:"foreignKey:ConversationID;references:ID;constraint:OnDelete:CASCADE"`
	// ThroughSequence 是已压缩的末尾消息序号，包含该位置。
	ThroughSequence int64 `gorm:"not null;check:bot_context_sequence,through_sequence>0;uniqueIndex:bot_context_checkpoint,priority:2"`
	// Excerpts 是有界 JSON 摘录，附带源消息身份、顺序和公开发言角色。
	Excerpts string `gorm:"type:text;not null"`
}

// TableName 固定本地摘要快照使用的表。
func (botContextSnapshotV16) TableName() string { return "bot_context_snapshots" }

// migrateBotContextV16 增加内部摘要表，旧会话在后续对话中按需生成摘要。
func migrateBotContextV16(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &botContextSnapshotV16{}); err != nil {
		return fmt.Errorf("迁移 Bot 上下文摘要: %w", err)
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 16")
	return err
}
