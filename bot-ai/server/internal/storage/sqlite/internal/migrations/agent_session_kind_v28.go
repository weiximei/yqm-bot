package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// agentSessionKindV28 为既有 Agent 会话添加来源。
type agentSessionKindV28 struct {
	// Kind 为 chat 或 terminal，旧会话和普通 ACP 聊天默认使用 chat。
	Kind string `gorm:"type:text;not null;default:chat"`
}

// TableName 固定既有 Agent 会话表。
func (agentSessionKindV28) TableName() string { return "agent_sessions" }

// migrateAgentSessionKindV28 保留已存对话的原有身份、正文和发送能力。
func migrateAgentSessionKindV28(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &agentSessionKindV28{}); err != nil {
		return fmt.Errorf("迁移 Agent 会话来源: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 28"); err != nil {
		return fmt.Errorf("记录 Agent 会话来源版本: %w", err)
	}
	return nil
}
