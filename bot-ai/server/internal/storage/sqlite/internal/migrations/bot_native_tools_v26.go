package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// migrateBotNativeToolsV26 将旧界面固定写入的策略升级为原生工具，保留会话的其他设置。
func migrateBotNativeToolsV26(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `UPDATE bot_conversations
		SET settings_json=json_set(settings_json,'$.fileAccess','native'), revision=CAST(revision AS INTEGER)+1
		WHERE CASE WHEN json_valid(settings_json) THEN json_extract(settings_json,'$.fileAccess')='read-only' ELSE 0 END`); err != nil {
		return fmt.Errorf("迁移 Bot 原生工具默认策略: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 26"); err != nil {
		return fmt.Errorf("记录 Bot 原生工具版本: %w", err)
	}
	return nil
}
