package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// agentExecutionV24 为已有 Agent 轮次保存公开工具过程与结算用时。
type agentExecutionV24 struct {
	// ExecutionRecords 是公开动作的有界 JSON 数组，旧轮次默认为空。
	ExecutionRecords string `gorm:"not null;default:'[]'"`
	// ElapsedMS 是从受理到结算的毫秒数，运行中或旧轮次为 NULL。
	ElapsedMS *int64 `gorm:"column:elapsed_ms"`
}

// TableName 返回原有 Agent 轮次表。
func (agentExecutionV24) TableName() string { return "agent_turns" }

// migrateAgentExecutionV24 添加过程归档列，兼容已有正文和结果状态。
func migrateAgentExecutionV24(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &agentExecutionV24{}); err != nil {
		return fmt.Errorf("迁移 Agent 执行记录: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 24"); err != nil {
		return fmt.Errorf("记录 Agent 执行过程版本: %w", err)
	}
	return nil
}
