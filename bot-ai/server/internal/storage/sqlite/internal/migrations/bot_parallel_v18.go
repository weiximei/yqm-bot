package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// botParallelTurnV18 区分按成员排队的群任务与独占会话的单聊任务。
type botParallelTurnV18 struct {
	// ParallelGroup 为 1 时按成员调度，0 时保持既有单聊占用约束。
	ParallelGroup int `gorm:"type:integer;not null;default:0;check:chat_parallel_group,parallel_group IN (0,1)"`
}

// TableName 返回既有对话轮次表名。
func (botParallelTurnV18) TableName() string { return "bot_chat_turns" }

// migrateBotParallelV18 允许群聊有并行轮次，并在 SQLite 保留单聊唯一约束。
func migrateBotParallelV18(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &botParallelTurnV18{}); err != nil {
		return fmt.Errorf("迁移群聊并行轮次: %w", err)
	}
	for _, statement := range []string{
		"DROP INDEX IF EXISTS chat_one_running",
		"CREATE UNIQUE INDEX chat_one_running ON bot_chat_turns(conversation_id) WHERE state='running' AND parallel_group=0",
		"CREATE INDEX IF NOT EXISTS chat_running_group ON bot_chat_turns(conversation_id) WHERE state='running' AND parallel_group=1",
		"PRAGMA user_version = 18",
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("建立群聊并行轮次索引: %w", err)
		}
	}
	return nil
}
