package aiprofile

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// read 读取整份记录，旧库缺少记录时使用空配置。
func read(ctx context.Context, db storage.RowQuerier) (snapshot, int64, error) {
	var value snapshot
	var raw string
	var revision int64
	err := db.QueryRowContext(ctx, "SELECT revision,value FROM workbench_settings WHERE id=? AND kind=? AND del_flag='0'", SettingID, storage.ModelSettingKind).Scan(&revision, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return value, 0, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &value)
	}
	return value, revision, err
}
