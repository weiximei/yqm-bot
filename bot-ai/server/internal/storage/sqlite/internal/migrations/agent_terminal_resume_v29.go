package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// agentTerminalResumeV29 在已有会话上登记经核验的原生恢复来源。
type agentTerminalResumeV29 struct {
	// TerminalResume 是服务端使用的原生来源 JSON。旧会话和普通聊天为空。
	TerminalResume string `gorm:"type:text;not null;default:''"`
}

// TableName 固定既有 Agent 会话表。
func (agentTerminalResumeV29) TableName() string { return "agent_sessions" }

// migrateAgentTerminalResumeV29 增加原生会话引用，保留历史行及其轮次。
func migrateAgentTerminalResumeV29(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &agentTerminalResumeV29{}); err != nil {
		return fmt.Errorf("迁移 Agent 终端恢复来源: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 29"); err != nil {
		return fmt.Errorf("记录 Agent 终端恢复版本: %w", err)
	}
	return nil
}
