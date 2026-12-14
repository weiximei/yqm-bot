package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// agentSessionLifecycleV21 声明历史会话可逆归档的 Unix 毫秒，0 表示未归档。
type agentSessionLifecycleV21 struct {
	// ArchivedAt 不改变草稿修订及会话身份。
	ArchivedAt int64 `gorm:"not null;default:0"`
}

// TableName 固定已有会话表。
func (agentSessionLifecycleV21) TableName() string { return "agent_sessions" }

// agentTurnLifecycleV21 声明确认结果的 Unix 毫秒，0 表示等待用户确认。
type agentTurnLifecycleV21 struct {
	// AcceptedAt 只有用户确认完成结果后才会写入。
	AcceptedAt int64 `gorm:"not null;default:0"`
}

// TableName 固定已有轮次表。
func (agentTurnLifecycleV21) TableName() string { return "agent_turns" }

// migrateAgentLifecycleV21 添加归档及确认时间，旧记录保持原语义。
func migrateAgentLifecycleV21(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&agentSessionLifecycleV21{}, &agentTurnLifecycleV21{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移 Agent 会话状态: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 21"); err != nil {
		return fmt.Errorf("记录 Agent 会话状态版本: %w", err)
	}
	return nil
}
