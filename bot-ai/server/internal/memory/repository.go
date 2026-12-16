package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/retrieval"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// projection 统一当前可用条目的列顺序。
const projection = "SELECT id,scope,title,statement,revision,pinned,paused,origin,update_time,status,coalesce((SELECT json_extract(payload,'$.adoption') FROM memory_versions WHERE memory_id=memories.id AND order_num=memories.revision),'') FROM memories "

// scanner 让当前行和分页行使用同一映射。
type scanner interface {
	// Scan 读取已限定列，不接受外部字段名。
	Scan(...any) error
}

// scan 将实际版本与动作一并读回。
func scan(row scanner) (e Entry, err error) {
	err = row.Scan(&e.ID, &e.Scope, &e.Title, &e.Statement, &e.Version, &e.Pinned, &e.Paused, &e.Origin, &e.Updated, &e.Action, &e.Adoption)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrMissing
	}
	return
}

// current 在读写前复核对象仍对当前资料可见。
func current(ctx context.Context, tx *sql.Tx, id string) (e Entry, err error) {
	e, err = scan(tx.QueryRowContext(ctx, projection+"WHERE id=?", id))
	if err == nil {
		err = checkScope(ctx, tx, e.Scope)
	}
	return
}

// searchAvailable 检查可选全文索引，缺少时允许退回范围内短列表。
func searchAvailable(ctx context.Context, q storage.RowQuerier) (bool, error) {
	var ok bool
	err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='memory_search')").Scan(&ok)
	return ok, err
}

// storeEntry 保证当前版本、历史和可重建索引同时生效或同时撤销。
func storeEntry(ctx context.Context, tx *sql.Tx, e Entry) error {
	fts, err := searchAvailable(ctx, tx)
	if err != nil {
		return err
	}
	if fts {
		if _, err = tx.ExecContext(ctx, "DELETE FROM memory_search WHERE identity=?", e.ID); err != nil {
			return err
		}
	}
	if e.Action == Forget {
		if err = excludeOrigins(ctx, tx, e); err != nil {
			return err
		}
		for _, query := range []string{"DELETE FROM memory_usage WHERE memory_id=?", "DELETE FROM memory_versions WHERE memory_id=?", "DELETE FROM memories WHERE id=?"} {
			if _, err = tx.ExecContext(ctx, query, e.ID); err != nil {
				return err
			}
		}
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO memories(id,scope,title,statement,revision,pinned,paused,origin,create_time,update_time,status)
VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET title=excluded.title,statement=excluded.statement,revision=excluded.revision,pinned=excluded.pinned,paused=excluded.paused,update_time=excluded.update_time,status=excluded.status`, e.ID, e.Scope, e.Title, e.Statement, e.Version, e.Pinned, e.Paused, e.Origin, e.Updated, e.Updated, e.Action)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint") {
			return ErrConflict
		}
		return err
	}
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO memory_versions(id,memory_id,payload,create_time,update_time,order_num) VALUES(?,?,?,?,?,?)`, digest([]any{e.ID, e.Version}), e.ID, string(raw), e.Updated, e.Updated, e.Version)
	if err == nil && fts && !e.Paused {
		_, err = tx.ExecContext(ctx, "INSERT INTO memory_search(identity,words) VALUES(?,?)", e.ID, strings.Join(retrieval.Terms(e.Title+" "+e.Statement, 2304), " "))
	}
	return err
}

// savePolicy 用公共修订和业务版本记录同一次授权。
func savePolicy(ctx context.Context, tx *sql.Tx, p Policy) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	_, err = tx.ExecContext(ctx, `INSERT INTO memory_policies(id,revision,payload,create_time,update_time) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET revision=excluded.revision,payload=excluded.payload,update_time=excluded.update_time`, personal, p.Version, string(raw), now, now)
	return err
}

// replay 只重放仍有效的结果引用，遗忘后旧请求不能重新保存。
func replay(ctx context.Context, tx *sql.Tx, key, hash string, action Action) (r Result, found bool, err error) {
	var prior string
	err = tx.QueryRowContext(ctx, "SELECT digest,target,version FROM memory_receipts WHERE id=?", key).Scan(&prior, &r.ID, &r.Version)
	if err == sql.ErrNoRows {
		return r, false, nil
	}
	if err != nil {
		return
	}
	if prior != hash {
		return r, false, ErrConflict
	}
	if action != Configure && action != Forget {
		_, err = current(ctx, tx, r.ID)
	}
	return r, true, err
}

// receipt 保存无原文的请求指纹，不因彻底遗忘而重新开放旧请求。
func receipt(ctx context.Context, tx *sql.Tx, key, hash string, r Result) error {
	now := time.Now().UnixMilli()
	_, err := tx.ExecContext(ctx, "INSERT INTO memory_receipts(id,digest,target,version,create_time,update_time) VALUES(?,?,?,?,?,?)", key, hash, r.ID, r.Version, now, now)
	return err
}

// List 在单次读事务内核验范围和游标，按稳定身份分页。
func (s *Service) List(ctx context.Context, scope, keyword, after string) (p Page, err error) {
	return s.repo.list(ctx, scope, keyword, after)
}

// list 使用同一短事务，确保权限检查与结果读取一致。
func (r repository) list(ctx context.Context, scope, keyword, after string) (p Page, err error) {
	p.Items = []Entry{}
	if len(keyword) > 256 {
		return p, ErrInput
	}
	err = storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		if err := checkScope(ctx, tx, scope); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, projection+"WHERE scope=? AND id>? AND instr(lower(title||' '||statement),lower(?))>0 ORDER BY id LIMIT 51", scope, after, keyword)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if len(p.Items) == 50 {
				p.Next = p.Items[49].ID
				break
			}
			e, err := scan(rows)
			if err != nil {
				return err
			}
			p.Items = append(p.Items, e)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if err = rows.Close(); err != nil {
			return err
		}
		for i, v := range p.Items {
			if v.Adoption == "" || v.Paused {
				continue
			}
			valid, err := validAdoption(ctx, tx, v)
			if err != nil {
				return err
			}
			if !valid {
				if err = pauseAdoption(ctx, tx, v); err != nil {
					return err
				}
				p.Items[i], err = current(ctx, tx, v.ID)
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
	return
}

// History 仅返回当前有权管理的版本和最近提供记录。
func (s *Service) History(ctx context.Context, id string) (v Evidence, err error) {
	return s.repo.history(ctx, id)
}

// history 使用同一短事务，确保权限检查与结果读取一致。
func (r repository) history(ctx context.Context, id string) (v Evidence, err error) {
	v.Versions = []Entry{}
	v.Uses = []Usage{}
	err = storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		entry, err := current(ctx, tx, id)
		if err != nil {
			return err
		}
		if entry.Origin != "" {
			// 整理器保存原任务引用，手工来源选择器使用用户消息引用。
			ref := entry.Origin
			if strings.HasPrefix(ref, "bot:") && !strings.HasSuffix(ref, ":user") {
				ref += ":user"
			}
			source, err := sourceText(ctx, tx, ref)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			v.Source = source
		}
		rows, err := tx.QueryContext(ctx, "SELECT payload FROM memory_versions WHERE memory_id=? ORDER BY order_num DESC LIMIT 100", id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw string
			var e Entry
			if err = rows.Scan(&raw); err != nil {
				return err
			}
			if err = json.Unmarshal([]byte(raw), &e); err != nil {
				return err
			}
			v.Versions = append(v.Versions, e)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		uses, err := tx.QueryContext(ctx, "SELECT turn,connection,version,reason,sent,create_time FROM memory_usage WHERE memory_id=? ORDER BY create_time DESC LIMIT 100", id)
		if err != nil {
			return err
		}
		defer uses.Close()
		for uses.Next() {
			var u Usage
			if err = uses.Scan(&u.Turn, &u.Connection, &u.Version, &u.Reason, &u.Sent, &u.At); err != nil {
				return err
			}
			v.Uses = append(v.Uses, u)
		}
		return uses.Err()
	})
	return
}

// recordSelection 与当前版本读取共用事务，后续确认只更新此幂等键。
func recordSelection(ctx context.Context, tx *sql.Tx, t Target, v candidate) (string, error) {
	id := digest([]any{t.Turn, v.ID, v.Version})
	now := time.Now().UnixMilli()
	_, err := tx.ExecContext(ctx, `INSERT INTO memory_usage(id,memory_id,turn,version,reason,connection,sent,create_time,update_time) VALUES(?,?,?,?,?,?,0,?,?) ON CONFLICT(id) DO NOTHING`, id, v.ID, t.Turn, v.Version, v.reason, t.Connection, now, now)
	return id, err
}
