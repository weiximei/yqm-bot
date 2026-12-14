package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// agentTurnIssueV25 为已有 Agent 轮次保存可公开的连接问题。
type agentTurnIssueV25 struct {
	// Issue 为可公开的轮次问题代码，旧轮次与普通轮次固定使用空串。
	Issue string `gorm:"not null;default:''"`
}

// TableName 返回原有 Agent 轮次表。
func (agentTurnIssueV25) TableName() string { return "agent_turns" }

// migrateAgentTurnIssueV25 添加可选问题代码，保留已有轮次正文和用户输入。
func migrateAgentTurnIssueV25(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &agentTurnIssueV25{}); err != nil {
		return fmt.Errorf("迁移 Agent 轮次问题: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 25"); err != nil {
		return fmt.Errorf("记录 Agent 轮次问题版本: %w", err)
	}
	return nil
}
