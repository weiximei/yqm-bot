package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// chatTurnV5 保存一次单聊的归属、连接方式和可恢复的持久状态。
type chatTurnV5 struct {
	HistoryFieldsV4
	// ConversationID 是本轮用户消息及助手回复共同所属的会话。
	ConversationID string `gorm:"type:text;not null;uniqueIndex:chat_one_running,where:state = 'running'"`
	// Conversation 声明轮次归属的会话外键。
	Conversation botConversationV4 `gorm:"foreignKey:ConversationID;references:ID;constraint:OnDelete:RESTRICT"`
	// AssistantID 是本轮回复消息 ID，用于向历史返回终态。
	AssistantID string `gorm:"type:text;not null;uniqueIndex:chat_turn_assistant"`
	// State 是运行、完成、失败或中断，和通用 status 含义独立。
	State string `gorm:"type:text;not null;check:chat_turn_state,state IN ('running','completed','failed','interrupted')"`
	// Deadline 是崩溃时判定轮次已失去跟踪的 Unix 毫秒上界。
	Deadline int64 `gorm:"not null"`
	// Mode 是发送时确认的连接方式，固定为 cli 或 http。
	Mode string `gorm:"type:text;not null;check:chat_turn_mode,mode IN ('cli','http')"`
	// Model 是明确指定的模型名，CLI 自身默认值保存为空。
	Model string `gorm:"type:text;not null;default:''"`
	// ConfigurationVersion 是发送所用 Bot 配置的版本。
	ConfigurationVersion int64 `gorm:"not null"`
}

// TableName 固定已发送轮次的持久表名。
func (chatTurnV5) TableName() string { return "bot_chat_turns" }

// migrateChatTurns 使用 GORM 建立轮次表，成功后记录版本 5。
func migrateChatTurns(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &chatTurnV5{}); err != nil {
		return fmt.Errorf("迁移单聊轮次表: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 5"); err != nil {
		return fmt.Errorf("记录单聊轮次库版本: %w", err)
	}
	return nil
}
