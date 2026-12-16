package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/center"
	"strconv"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/internal/persistence"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// repository 访问已迁移的 Bot 数据，连接由服务启动入口管理。
type repository struct {
	// db 是本机 SQLite 连接池。
	db *sql.DB
}

// readCatalog 读取服务的可见目录。
func (repo repository) readCatalog(ctx context.Context) ([]Item, error) {
	return ReadCatalog(ctx, repo.db)
}

// write 按 Service 指定的范围提交所有目录变更，步骤失败时回滚。
func (repo repository) write(ctx context.Context, action func(catalogTransaction) error) error {
	return storage.Write(ctx, repo.db, func(tx *sql.Tx) error {
		return action(catalogTransaction{sql: tx})
	})
}

// catalogTransaction 提供同一个写事务的类型化目录操作。
type catalogTransaction struct {
	// sql 是本轮目录变更的写事务。
	sql *sql.Tx
}

// readCatalog 读取与后续写入一致的目录快照。
func (tx catalogTransaction) readCatalog(ctx context.Context) ([]Item, error) {
	return ReadCatalog(ctx, tx.sql)
}

// checkConnection 核对同一快照中是否存在匹配该工具的已启用连接。
func (tx catalogTransaction) checkConnection(ctx context.Context, id string, provider bot.Provider) error {
	return aiprofile.Find(ctx, tx.sql, id, provider)
}

// selectBot 保存当前选择并标已读。
func (tx catalogTransaction) selectBot(ctx context.Context, id string) error {
	return persistence.SelectBot(ctx, tx.sql, id)
}

// hasActiveTurn 检查 Bot 是否仍有未过期的运行轮次。
func (tx catalogTransaction) hasActiveTurn(ctx context.Context, id string) (bool, error) {
	return persistence.HasActiveTurn(ctx, tx.sql, id, time.Now().UnixMilli())
}

// insert 保存新创建的 Bot 及其有序成员。
func (tx catalogTransaction) insert(ctx context.Context, id, key string, form Form) error {
	members, err := json.Marshal(form.Members)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	_, err = tx.sql.ExecContext(ctx, `INSERT INTO bots(id,kind,name,name_key,purpose,instructions,avatar,provider,ai_connection_id,directory,members,create_time,update_time,activity)
        VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, id, form.Kind, form.Name, key, form.Purpose, form.Instructions, form.Avatar, form.Provider, form.ConnectionID, form.Directory, string(members), now, now, now)
	if err == nil && form.TemplateSkillID != "" {
		return center.BindTemplate(ctx, tx.sql, id, form.TemplateSkillID)
	}
	return err
}

// update 在修订匹配时保存 Bot 配置并推进版本。
func (tx catalogTransaction) update(ctx context.Context, id, key string, form Form) error {
	members, err := json.Marshal(form.Members)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	result, err := tx.sql.ExecContext(ctx, `UPDATE bots SET name=?,name_key=?,purpose=?,instructions=?,avatar=?,provider=?,ai_connection_id=?,directory=?,members=?,revision=?,update_time=?,activity=max(activity,?)
        WHERE id=? AND revision=? AND del_flag='0'`, form.Name, key, form.Purpose, form.Instructions, form.Avatar, form.Provider, form.ConnectionID, form.Directory, string(members), strconv.Itoa(form.Version+1), now, now, id, strconv.Itoa(form.Version))
	return persistence.RequireChanged(result, err)
}

// remove 软删除目录记录并清除选中标记。
func (tx catalogTransaction) remove(ctx context.Context, id string) error {
	_, err := tx.sql.ExecContext(ctx, "UPDATE bots SET del_flag='1',selected=0,update_time=? WHERE id=?", time.Now().UnixMilli(), id)
	return err
}

// ReadCatalog 供目录与旧库接续读取同一可见 Bot 投影，接受连接或当前事务。群聊在前且同类顺序稳定。
//
//	items, err := catalog.ReadCatalog(ctx, tx)
func ReadCatalog(ctx context.Context, db storage.RowsQuerier) ([]Item, error) {
	rows, err := db.QueryContext(ctx, `SELECT id,kind,name,purpose,avatar,provider,ai_connection_id,members,revision,activity,unread,selected,
		EXISTS(SELECT 1 FROM bot_conversations c WHERE c.bot_id=bots.id AND c.del_flag='0' AND c.message_count>0),
  coalesce((SELECT substr(m.body,1,160) FROM bot_messages m WHERE m.conversation_id=(
   SELECT c.id FROM bot_conversations c WHERE c.bot_id=bots.id AND c.del_flag='0' AND c.message_count>0
   ORDER BY c.update_time DESC,c.ordinal DESC LIMIT 1
  ) AND m.del_flag='0' AND m.body<>'' ORDER BY m.sequence DESC LIMIT 1),''),
  CASE WHEN kind=? THEN coalesce((SELECT json_extract(m.group_dispatch_json,'$.phase') FROM bot_messages m WHERE m.conversation_id=(
   SELECT c.id FROM bot_conversations c WHERE c.bot_id=bots.id AND c.del_flag='0' AND c.message_count>0
   ORDER BY c.update_time DESC,c.ordinal DESC LIMIT 1
  ) AND m.del_flag='0' AND m.role=? ORDER BY m.sequence DESC LIMIT 1),'') ELSE '' END
  FROM bots WHERE del_flag='0' ORDER BY kind DESC,activity DESC,id LIMIT ?`, bot.KindGroup, bot.MessageUser, MaxCatalogBots)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Item, 0)
	for rows.Next() {
		var item Item
		var members string
		if err := rows.Scan(&item.ID, &item.Kind, &item.Name, &item.Purpose, &item.Avatar, &item.Provider, &item.ConnectionID, &members, &item.Version, &item.UpdatedAt, &item.Unread, &item.Selected, &item.HasHistory, &item.Preview, &item.GroupPhase); err != nil {
			return nil, err
		}
		if !bot.ValidKind(item.Kind) || !bot.ValidProvider(item.Provider) || !bot.ValidAvatar(item.Avatar) {
			return nil, errors.New("Bot 列表包含未识别的类型、工具或头像")
		}
		if err := json.Unmarshal([]byte(members), &item.Members); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// detail 仅在打开特定 Bot 的配置时读取指令、目录与当前版本。
func (repo repository) detail(ctx context.Context, id string) (Form, error) {
	var form Form
	var members string
	err := repo.db.QueryRowContext(ctx, `SELECT kind,name,purpose,instructions,avatar,provider,ai_connection_id,directory,members,revision
		FROM bots WHERE id=? AND del_flag='0'`, id).
		Scan(&form.Kind, &form.Name, &form.Purpose, &form.Instructions, &form.Avatar, &form.Provider, &form.ConnectionID, &form.Directory, &members, &form.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return Form{}, bot.ErrMissing
	}
	if err == nil {
		if !bot.ValidKind(form.Kind) || !bot.ValidProvider(form.Provider) || !bot.ValidAvatar(form.Avatar) {
			return Form{}, errors.New("Bot 配置包含未识别的类型、工具或头像")
		}
		err = json.Unmarshal([]byte(members), &form.Members)
	}
	return form, err
}

// setUnread 只改未读标记，保留选择与活动顺序。
func (repo repository) setUnread(ctx context.Context, id string, unread bool) error {
	result, err := repo.db.ExecContext(ctx, `UPDATE bots SET unread=?,
		update_time=CASE WHEN unread<>? THEN ? ELSE update_time END
		WHERE id=? AND del_flag='0'`, unread, unread, time.Now().UnixMilli(), id)
	return persistence.RequireChanged(result, err)
}
