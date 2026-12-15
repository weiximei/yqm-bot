package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// mainBotProfileV34 保存本机主对话的显示配置及稳定身份。
type mainBotProfileV34 struct {
	// Common 提供固定 ID、名称修订及时间等公共字段。
	Common localFieldsV11 `gorm:"embedded"`
	// DisplayName 默认 YQM Bot，可由用户修改。
	DisplayName string `gorm:"type:text;not null"`
}

// TableName 固定主对话配置表名。
func (mainBotProfileV34) TableName() string { return "main_bot_profiles" }

// mainBotTurnV34 保存主对话每轮输入和由同一执行者更新的任务快照。
type mainBotTurnV34 struct {
	// Common 提供幂等请求 ID、时间及公共字段。
	Common localFieldsV11 `gorm:"embedded"`
	// Body 是用户在主对话提交的正文。
	Body string `gorm:"type:text;not null"`
	// TargetID 是用户显式选择的助手，未选时为空。
	TargetID string `gorm:"type:text;not null"`
	// ConversationID 是显式目标会话，未选时由目标服务确定。
	ConversationID string `gorm:"type:text;not null"`
	// NewConversation 指示目标服务新建一个普通对话再发送。
	NewConversation bool `gorm:"type:integer;not null;default:0"`
	// Snapshot 保存状态、结果及审批回执 JSON。
	Snapshot string `gorm:"type:text;not null"`
	// Phase 是供查询及重启清理使用的持久化业务状态。
	Phase string `gorm:"type:text;not null;index"`
}

// TableName 固定主对话轮次表名。
func (mainBotTurnV34) TableName() string { return "main_bot_turns" }

// migrateMainBotV34 新增主对话数据，普通 Bot 库无需改写。
func migrateMainBotV34(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&mainBotProfileV34{}, &mainBotTurnV34{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移主 Bot: %w", err)
		}
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 34")
	return err
}
