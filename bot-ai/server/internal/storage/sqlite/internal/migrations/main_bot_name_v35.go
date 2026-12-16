package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// migrateMainBotNameV35 更新从未改名的主对话，并让旧名称修订失效。
func migrateMainBotNameV35(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `UPDATE main_bot_profiles
		SET display_name='Bot', revision='2', update_time=?
		WHERE display_name='YQM Bot' AND revision='1' AND del_flag='0'`, time.Now().UnixMilli()); err != nil {
		return fmt.Errorf("更新主对话默认名称: %w", err)
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 35")
	return err
}
