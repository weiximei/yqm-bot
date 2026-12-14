package desktopimport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

const (
	// desktopOwnerLimit 是 Desktop 库允许的可见与删除记录总数。
	desktopOwnerLimit = 500
	// desktopPayloadLimit 覆盖名称、指令等合法字段的最大 JSON 转义体积。
	desktopPayloadLimit = 256 << 10
	// desktopMaxRevision 是 Desktop 支持的配置版本数上限。
	desktopMaxRevision = 100
	// maxExactJSONInteger 是 Desktop JavaScript 能精确表示的最大整数。
	maxExactJSONInteger = 1<<53 - 1
)

// desktopEntry 是 Desktop owners.entry_json 中可接续的当前配置与元数据。
type desktopEntry struct {
	// Form 持有可跨端复用的配置、成员顺序和修订。
	catalog.Form
	// ID 必须与 SQLite owner 主键一致。
	ID string `json:"id"`
	// CreatedAt 是首次创建时间，Unix 毫秒。
	CreatedAt int64 `json:"createdAt"`
	// UpdatedAt 是最后活动、消息或配置更新时间，Unix 毫秒。
	UpdatedAt int64 `json:"updatedAt"`
	// Unread 是明确存在的未读状态，nil 表示非法数据。
	Unread *bool `json:"unread"`
}

// desktopRecord 是一条已经校验并可写入 Server 的 Desktop 记录。
type desktopRecord struct {
	// desktopEntry 不读取执行、历史或凭据字段。
	desktopEntry
	// deletedAt 保存源库的逻辑删除时间，未删除时无值。
	deletedAt sql.NullInt64
}

// readDesktopLibrary 从固定 Bot 域读取当前条目和对应版本，核对选中项及群聊成员引用。
func readDesktopLibrary(ctx context.Context, db *sql.DB) ([]desktopRecord, string, error) {
	var selected string
	if err := db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key='selected_bot'").Scan(&selected); err != nil {
		return nil, "", fmt.Errorf("读取 Desktop 选中项: %w", err)
	}
	rows, err := db.QueryContext(ctx, `SELECT o.id, o.deleted_at,
		CASE WHEN length(CAST(o.entry_json AS BLOB)) <= ?1 THEN o.entry_json END,
		CASE WHEN length(CAST(c.data_json AS BLOB)) <= ?1 THEN c.data_json END
		FROM owners o LEFT JOIN configurations c
		ON c.workspace=o.workspace AND c.owner_id=o.id AND c.version=CASE
			WHEN length(CAST(o.entry_json AS BLOB)) <= ?1 AND json_valid(o.entry_json)
			THEN json_extract(o.entry_json,'$.version') END
		WHERE o.workspace='bot' ORDER BY o.id LIMIT ?2`, desktopPayloadLimit, desktopOwnerLimit+1)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var records []desktopRecord
	active := make(map[string]bot.Kind)
	for rows.Next() {
		if len(records) == desktopOwnerLimit {
			return nil, "", errors.New("Desktop Bot 库超出受支持的记录数")
		}
		var id string
		var record desktopRecord
		var entry, config []byte
		if err := rows.Scan(&id, &record.deletedAt, &entry, &config); err != nil {
			return nil, "", err
		}
		if err := record.decode(id, entry, config); err != nil {
			return nil, "", fmt.Errorf("校验第 %d 条 Desktop Bot 记录: %w", len(records)+1, err)
		}
		records = append(records, record)
		if !record.deletedAt.Valid {
			active[id] = record.Kind
		}
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	if len(active) > catalog.MaxNewBots || (len(active) == 0 && selected != "") || (len(active) > 0 && active[selected] == "") {
		return nil, "", errors.New("Desktop 可见目录或选中项不一致")
	}
	for _, record := range records {
		if record.deletedAt.Valid {
			continue
		}
		for _, id := range record.Members {
			if active[id] != bot.KindAssistant {
				return nil, "", errors.New("Desktop 群聊成员未指向可见的独立助手")
			}
		}
	}
	return records, selected, nil
}

// decode 核对 Desktop 当前详情与对应快照一致，只接受稳定身份、时间及成员字段。
func (record *desktopRecord) decode(id string, entry, config []byte) error {
	var current catalog.Form
	if json.Unmarshal(entry, &record.desktopEntry) != nil || json.Unmarshal(config, &current) != nil {
		return errors.New("当前配置 JSON 无效、缺失或超过大小限制")
	}
	current.Version = record.Version
	if record.ID != id || !conversation.ValidID(id) || record.Unread == nil ||
		record.CreatedAt <= 0 || record.UpdatedAt < record.CreatedAt || record.UpdatedAt > maxExactJSONInteger ||
		(record.deletedAt.Valid && (record.deletedAt.Int64 <= 0 || record.deletedAt.Int64 > maxExactJSONInteger)) ||
		record.Version < 1 || record.Version > desktopMaxRevision || record.Members == nil || !reflect.DeepEqual(record.Form, current) {
		return errors.New("身份、时间、未读状态或当前配置版本不一致")
	}
	if err := catalog.ValidateFormSettings(record.Form); err != nil {
		return err
	}
	seen := make(map[string]bool, len(record.Members))
	for _, member := range record.Members {
		if !conversation.ValidID(member) || seen[member] {
			return errors.New("Desktop 群聊包含无效或重复的成员身份")
		}
		seen[member] = true
	}
	return nil
}
