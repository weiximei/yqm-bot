package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// botAIProfileV12 为已有 Bot 保存可选的命名 AI 连接。
type botAIProfileV12 struct {
	// ConnectionID 为独立助手所选的连接 UUID，空字符串沿用旧品牌配置。
	ConnectionID string `gorm:"column:ai_connection_id;not null;default:''"`
}

// TableName 指定原有 Bot 表。
func (botAIProfileV12) TableName() string { return "bots" }

// agentAIProfileV12 为已有 Agent 标签保存可选的命名 AI 连接。
type agentAIProfileV12 struct {
	// ConnectionID 为标签所选的连接 UUID，空字符串沿用旧品牌配置。
	ConnectionID string `gorm:"column:ai_connection_id;not null;default:''"`
}

// TableName 指定原有 Agent 会话表。
func (agentAIProfileV12) TableName() string { return "agent_sessions" }

// migrateAIProfilesV12 在原表保留历史记录的同时加入命名连接引用。
func migrateAIProfilesV12(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&botAIProfileV12{}, &agentAIProfileV12{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移 AI 连接引用: %w", err)
		}
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 12")
	return err
}
