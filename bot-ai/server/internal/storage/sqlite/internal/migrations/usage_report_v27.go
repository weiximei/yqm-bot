package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// botUsageReportV27 扩展独立 Bot 回复中的用量记录。
type botUsageReportV27 struct {
	// UsageCLI 是受理时的目录工具身份，无目录身份时为空。
	UsageCLI string `gorm:"column:usage_cli;not null;default:''"`
	// CostMicroUSD 是工具上报的费用（百万分之一美元）；NULL 表示未知。
	CostMicroUSD *int64 `gorm:"column:cost_micro_usd"`
}

// TableName 固定已有的 Bot 回复表。
func (botUsageReportV27) TableName() string { return "bot_chat_replies" }

// agentUsageReportV27 为 Agent 模型轮次保存相同的用量快照字段。
type agentUsageReportV27 struct {
	// UsageCLI 是受理时的目录工具身份，无目录身份时为空。
	UsageCLI string `gorm:"column:usage_cli;not null;default:''"`
	// CostMicroUSD 是工具上报的费用（百万分之一美元）；NULL 表示未知。
	CostMicroUSD *int64 `gorm:"column:cost_micro_usd"`
}

// TableName 固定已有的 Agent 轮次表。
func (agentUsageReportV27) TableName() string { return "agent_turns" }

// migrateUsageReportV27 保留旧数据的未知费用和目录身份，新增列在同一事务提交。
func migrateUsageReportV27(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&botUsageReportV27{}, &agentUsageReportV27{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移用量费用与 CLI 快照: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 27"); err != nil {
		return fmt.Errorf("记录用量报表版本: %w", err)
	}
	return nil
}
