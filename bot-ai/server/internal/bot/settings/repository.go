package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// Read 读取指定会话偏好。普通 v8 旧会话的空字段使用默认值。
func Read(ctx context.Context, db storage.RowQuerier, botID, conversationID string) (Record, error) {
	record := Record{Persisted: Persisted{ConversationSettings: Default()}}
	if conversationID == "" {
		return record, nil
	}
	var encoded sql.NullString
	err := db.QueryRowContext(ctx, `SELECT c.settings_json,coalesce(c.revision,'0') FROM bot_conversations c
		JOIN bots b ON b.id=c.bot_id AND b.del_flag='0' WHERE c.id=? AND c.bot_id=? AND c.del_flag='0'`,
		conversationID, botID).Scan(&encoded, &record.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return record, bot.ErrMissing
	}
	if err == nil && encoded.Valid {
		err = json.Unmarshal([]byte(encoded.String), &record.Persisted)
		if err == nil && (!ValidStyle(record.Style) || !ValidFileAccess(record.FileAccess) ||
			(record.Directory != "" && record.VerifiedDirectory == "")) {
			err = errors.New("已保存的会话设置无效")
		}
	}
	return record, err
}

// Workspaces 只读现有 Bot 已登记的绝对路径，不枚举用户磁盘。
func Workspaces(ctx context.Context, db storage.RowsQuerier) ([]WorkspaceChoice, error) {
	spaces, err := storage.ReadWorkspaces(ctx, db)
	if err != nil {
		return nil, err
	}
	items := make([]WorkspaceChoice, 0, len(spaces))
	seen := make(map[string]bool, len(spaces))
	for _, space := range spaces {
		if !seen[space.Root] {
			items = append(items, WorkspaceChoice{Name: space.Name, Path: space.Root})
			seen[space.Root] = true
		}
	}
	rows, err := db.QueryContext(ctx, `SELECT min(name),directory FROM bots
		WHERE del_flag='0' AND kind=? AND directory<>'' GROUP BY directory ORDER BY min(name),directory LIMIT 200`, bot.KindAssistant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item WorkspaceChoice
		if err := rows.Scan(&item.Name, &item.Path); err != nil {
			return nil, err
		}
		if filepath.IsAbs(item.Path) && !seen[item.Path] {
			items = append(items, item)
		}
	}
	return items, rows.Err()
}

// Save 将已核对的会话偏好和新版本写入目标会话。
func Save(ctx context.Context, tx *sql.Tx, id string, next Persisted, version int64) error {
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE bot_conversations SET settings_json=?,revision=? WHERE id=?", string(data), version, id)
	return err
}
