package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// connectionPolicyKey 是模型偏好表内独立保存启停和默认工具的稳定键。
const connectionPolicyKey = "workbench-ai-connections"

// ReadConnectionPolicy 读取当前启停及默认工具。旧库缺少该记录时沿用全部启用的行为。
//
//	policy, version, err := storage.ReadConnectionPolicy(ctx, db)
func ReadConnectionPolicy(ctx context.Context, db RowQuerier) (ai.ConnectionPolicy, int64, error) {
	var policy ai.ConnectionPolicy
	var raw string
	var version int64
	err := db.QueryRowContext(ctx, "SELECT revision,value FROM workbench_settings WHERE id=? AND kind=? AND del_flag='0'",
		connectionPolicyKey, ModelSettingKind).Scan(&version, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return policy, 0, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &policy)
	}
	return policy, version, err
}

// SaveConnectionPolicy 在调用方事务内保存已校验的连接启停和默认配置。
func SaveConnectionPolicy(ctx context.Context, tx *sql.Tx, version int64, policy ai.ConnectionPolicy) error {
	return SaveWorkbenchSetting(ctx, tx, connectionPolicyKey, ModelSettingKind, version, policy)
}
