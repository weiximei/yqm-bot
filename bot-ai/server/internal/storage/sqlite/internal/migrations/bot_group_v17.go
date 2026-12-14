package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// botGroupMessageV17 增加用户消息附属的群负责人记录。
type botGroupMessageV17 struct {
	// Dispatch 是调度快照 JSON。普通消息留空，原文单独保存。
	Dispatch *string `gorm:"column:group_dispatch_json;type:text"`
}

// TableName 返回既有消息表。
func (botGroupMessageV17) TableName() string { return "bot_messages" }

// botGroupTurnV17 保存每次分配尝试及其原消息身份。
type botGroupTurnV17 struct {
	// GroupSourceID 是首次提交的用户消息 ID，旧式手动发送留空。
	GroupSourceID *string `gorm:"type:text;index:bot_dispatch_source"`
	// GroupDispatchJSON 保存本次分配尝试，重新安排后仍可读旧步骤。
	GroupDispatchJSON *string `gorm:"column:group_dispatch_json;type:text"`
}

// TableName 返回既有轮次表。
func (botGroupTurnV17) TableName() string { return "bot_chat_turns" }

// migrateBotGroupV17 保留旧消息并新增群调度快照。
func migrateBotGroupV17(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&botGroupMessageV17{}, &botGroupTurnV17{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移群调度记录: %w", err)
		}
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 17")
	return err
}
