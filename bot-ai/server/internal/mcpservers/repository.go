package mcpservers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"strings"
	"time"
)

// repository 持有 MCP 设置表的所有 SQL 和批量写入事务。
type repository struct {
	// db 是根命令初始化且已迁移的工作台 SQLite 连接。
	db *sql.DB
}

// row 是数据库读写模型，密文只在领域内部使用。
type row struct {
	// Server 是从公开字段还原的配置与修订。
	Server
	// config 是配置 JSON，不含凭据值。
	config string
	// check 是持久化的检查 JSON，未检查时为空。
	check string
	// secret 是已绑定服务器 ID 的凭据密文，nil 表示无凭据。
	secret []byte
}

const (
	// records 列出读模型所需的字段。
	records = "SELECT id, revision, status, config, secret, coalesce(check_json, '') FROM mcp_servers"
	// enabledFlag 对应 SQLite 公共状态列的启用值。
	enabledFlag = "1"
	// disabledFlag 对应 SQLite 公共状态列的默认停用值。
	disabledFlag = "0"
)

// scanRow 将 SQLite 数据解码为本机设置记录。
func scanRow(scan func(...any) error) (row, error) {
	var r row
	var status string
	err := scan(&r.ID, &r.Revision, &status, &r.config, &r.secret, &r.check)
	if err != nil {
		return r, err
	}
	r.Enabled = status == enabledFlag
	if err := json.Unmarshal([]byte(r.config), &r.Config); err != nil {
		return r, err
	}
	var extra struct {
		Rules policy.Rules `json:"rules"`
	}
	if err = json.Unmarshal([]byte(r.config), &extra); err != nil {
		return r, err
	}
	r.Rules = extra.Rules
	if r.check != "" {
		err = json.Unmarshal([]byte(r.check), &r.Check)
	}
	return r, err
}

// list 按创建顺序返回记录，空表返回空集合。
func (r repository) list(ctx context.Context) ([]row, error) {
	rows, err := r.db.QueryContext(ctx, records+" ORDER BY create_time, rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []row{}
	for rows.Next() {
		item, err := scanRow(rows.Scan)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// get 按 ID 获取记录，并明确区分不存在。
func (r repository) get(ctx context.Context, id string) (row, error) {
	item, err := scanRow(r.db.QueryRowContext(ctx, records+" WHERE id = ?", id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return item, ErrMissing
	}
	return item, err
}

// insert 原子添加多个配置，由数据库唯一索引处理竞争写入。
func (r repository) insert(ctx context.Context, items []row) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UnixMilli()
	for _, item := range items {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO mcp_servers(id, name_key, revision, status, config, secret, create_time, update_time)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(name_key) DO NOTHING`,
			item.ID, item.indexKey(), item.Revision, flag(item.Enabled), item.config, item.secret, now, now)
		if err := affected(result, err); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// replace 按旧修订更新配置，只有编辑连接时清除旧检查结果。
func (r repository) replace(ctx context.Context, item row, reset bool) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE OR IGNORE mcp_servers
		SET name_key = ?, revision = ?, status = ?, config = ?, secret = ?, update_time = ?,
		    check_json = CASE WHEN ? THEN NULL ELSE check_json END
		WHERE id = ? AND revision = ?`, item.indexKey(), item.Revision, flag(item.Enabled), item.config,
		item.secret, time.Now().UnixMilli(), reset, item.ID, item.Revision-1)
	return affected(result, err)
}

// saveCheck 只对原检查配置版本更新，阻止过期请求覆盖新配置。
func (r repository) saveCheck(ctx context.Context, id string, revision int64, check Check) error {
	data, err := json.Marshal(check)
	if err != nil {
		return err
	}
	return affected(r.db.ExecContext(ctx, "UPDATE mcp_servers SET check_json = ? WHERE id = ? AND revision = ?", string(data), id, revision))
}

// remove 仅在用户确认的修订仍然有效时删除，包括加密凭据。
func (r repository) remove(ctx context.Context, id string, revision int64) error {
	return affected(r.db.ExecContext(ctx, "DELETE FROM mcp_servers WHERE id = ? AND revision = ?", id, revision))
}

// affected 把没有修改的乐观锁或重复写入统一成业务冲突。
func affected(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrConflict
	}
	return nil
}

// nameKey 用同一种大小写规范进行查找与唯一约束。
func nameKey(value string) string { return strings.ToLower(strings.TrimSpace(value)) }

// flag 将业务开关转换为 SQLite 公共字段值。
func flag(value bool) string {
	if value {
		return enabledFlag
	}
	return disabledFlag
}

// indexKey 使用不可作为外部名称提交的命名空间，允许同名配置共存。
func (item row) indexKey() string {
	if item.Transport == Builtin {
		return "\x00" + item.ID
	}
	return nameKey(item.Name)
}

// install 原子替换系统声明、版本和保留的授权，崩溃时不留下半条记录。
func (r repository) install(ctx context.Context, item row, c Check, fresh bool) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	if fresh {
		return affected(r.db.ExecContext(ctx, `INSERT INTO mcp_servers(id,name_key,revision,status,config,check_json,create_time,update_time) VALUES(?,?,?,?,?,?,?,?)`, item.ID, item.indexKey(), item.Revision, flag(item.Enabled), item.config, string(raw), now, now))
	}
	return affected(r.db.ExecContext(ctx, `UPDATE mcp_servers SET revision=revision+1,config=?,check_json=?,update_time=? WHERE id=? AND revision=?`, item.config, string(raw), now, item.ID, item.Revision))
}
