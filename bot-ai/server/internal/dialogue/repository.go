package dialogue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/feedback"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workflow/journal"
)

// Projection 由宿主注入跨版本投影，Repository 持有事务。
type Projection func(context.Context, *sql.Tx, task.Record) error

// Repository 聚合 SQLite 内的消息、指令、运行检查点和公开投影。
type Repository struct {
	// db 由本地 Server 独占管理。
	db *sql.DB
	// project 同步旧版只读视图。
	project Projection
}

// New 复用服务现有数据库。
func New(db *sql.DB, project Projection) Repository { return Repository{db: db, project: project} }

// Writer 限于一次同步事务回调。禁止在回调内进入外部执行器。
type Writer struct {
	// tx 为当前事务。
	tx *sql.Tx
	// ctx 是写入期限。
	ctx context.Context
	// now 为事务时间，单位毫秒。
	now int64
	// project 在同一事务更新旧快照。
	project Projection
}

// Write 在同一事务写消息与状态。失败时放弃整次动作。
func (r Repository) Write(ctx context.Context, fn func(*Writer) error) error {
	return storage.Write(ctx, r.db, func(tx *sql.Tx) error { return fn(&Writer{tx, ctx, time.Now().UnixMilli(), r.project}) })
}

// rowReader 限制单行查询依赖。
type rowReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// load 读回强类型快照，将不存在的记录统一为领域错误。
func load[T any](ctx context.Context, q rowReader, query string, args ...any) (T, error) {
	var out T
	var data []byte
	err := q.QueryRowContext(ctx, query, args...).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrMissing
	}
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(data, &out)
	return out, err
}

// Read 获取指定任务的完整服务态。
func (r Repository) Read(ctx context.Context, id string) (task.Record, error) {
	return load[task.Record](ctx, r.db, "SELECT payload FROM tasks WHERE id=?", id)
}

// Task 在当前写入范围核对最新任务。
func (w *Writer) Task(id string) (task.Record, error) {
	return load[task.Record](w.ctx, w.tx, "SELECT payload FROM tasks WHERE id=?", id)
}

// MessageTask 只允许引用同一会话内的消息。
func (r Repository) MessageTask(ctx context.Context, scope, id string) (string, error) {
	var key string
	err := r.db.QueryRowContext(ctx, "SELECT task_id FROM dialogue_messages WHERE id=? AND scope=?", id, scope).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrMissing
	}
	return key, err
}

// Events 读取一批已提交事件。
func (r Repository) Events(ctx context.Context, scope string, after int64) ([]journal.Event, bool, error) {
	return journal.Read(ctx, r.db, scope, after)
}

// existing 在重复请求下读回首次响应并校验已接受的完整参数。
func existing(ctx context.Context, q rowReader, scope, id, digest string) (Result, bool, error) {
	var raw []byte
	var prior, owner string
	err := q.QueryRowContext(ctx, "SELECT scope,digest,payload FROM dialogue_requests WHERE id=?", id).Scan(&owner, &prior, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, false, nil
	}
	if err != nil {
		return Result{}, false, err
	}
	if prior != digest || scope != owner {
		return Result{}, false, task.ErrConflict
	}
	var result Result
	err = json.Unmarshal(raw, &result)
	return result, true, err
}

// Lookup 在读取易变资源前核对幂等记录。
func (r Repository) Lookup(ctx context.Context, scope, id, digest string) (Result, bool, error) {
	return existing(ctx, r.db, scope, id, digest)
}

// Accept 在事务内再次查重，处理并发重投。fn 仅能通过 Writer 读写。
func (r Repository) Accept(ctx context.Context, scope, id, digest string, fn func(*Writer, *Result) error) (Result, bool, error) {
	var out Result
	var fresh bool
	err := r.Write(ctx, func(w *Writer) error {
		prior, found, err := existing(ctx, w.tx, scope, id, digest)
		if err != nil {
			return err
		}
		if found {
			out = prior
			return nil
		}
		fresh = true
		out = Result{ID: id, Scope: scope, Messages: []Message{}}
		if err := fn(w, &out); err != nil {
			return err
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		_, err = w.tx.ExecContext(ctx, `INSERT INTO dialogue_requests(id,scope,digest,payload,create_time,update_time) VALUES(?,?,?,?,?,?)`, id, scope, digest, string(raw), w.now, w.now)
		return err
	})
	return out, fresh && err == nil, err
}

// Add 为消息分配会话内连续序号，并将消息、来源关系与公开事件一起保存。
func (w *Writer) Add(m Message, out *Result) error {
	if m.Kind == User {
		// 下一条输入分配序号之前作废尚未展示的上一条首句。
		if _, err := w.tx.ExecContext(w.ctx, "UPDATE dialogue_feedback SET phase=?,payload='',reason=?,update_time=? WHERE scope=? AND purpose=? AND phase IN (?,?)", conversation.FeedbackDiscarded, feedback.Superseded, w.now, m.Scope, feedback.Ack, conversation.FeedbackPending, conversation.FeedbackRunning); err != nil {
			return err
		}
	} else if m.Kind == Question || m.Kind == Final {
		if err := w.Discard(m.TaskID); err != nil {
			return err
		}
	}
	if m.At == 0 {
		m.At = w.now
	}
	if m.Speaker == "" {
		m.Speaker = "Bot"
		if m.Kind == User {
			m.Speaker = "你"
		} else if m.Scope == Main {
			if err := w.tx.QueryRowContext(w.ctx, "SELECT display_name FROM main_bot_profiles LIMIT 1").Scan(&m.Speaker); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
	}
	err := w.tx.QueryRowContext(w.ctx, `INSERT INTO dialogue_scopes(id,sequence,create_time,update_time) VALUES(?,1,?,?)
 ON CONFLICT(id) DO UPDATE SET sequence=sequence+1,update_time=excluded.update_time RETURNING sequence`, m.Scope, w.now, w.now).Scan(&m.Sequence)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = w.tx.ExecContext(w.ctx, `INSERT INTO dialogue_messages(id,scope,sequence,task_id,payload,create_time,update_time) VALUES(?,?,?,?,?,?,?)`, m.ID, m.Scope, m.Sequence, m.TaskID, string(raw), m.At, w.now)
	if err != nil {
		return err
	}
	if m.TaskID != "" {
		if _, err = w.tx.ExecContext(w.ctx, `INSERT INTO task_messages(id,task_id,message_id,create_time,update_time) VALUES(?,?,?,?,?)`, m.ID, m.TaskID, m.ID, w.now, w.now); err != nil {
			return err
		}
	}
	if out != nil {
		out.Messages = append(out.Messages, m)
	}
	return journal.Append(w.ctx, w.tx, m.Scope, journal.Message, m)
}

// Save 保存在同一个任务写事务内读取并更新的当前版本和运行历史。
func (w *Writer) Save(record *task.Record) error {
	if !record.Live() || record.StopIntent || record.Phase == task.Pausing || record.Phase == task.Paused || record.Phase == task.Waiting || slices.ContainsFunc(record.Steps, func(s task.Step) bool { return s.Question != "" }) {
		if err := w.Discard(record.ID); err != nil {
			return err
		}
	}
	record.Version++
	if record.Scope == Main && w.project != nil {
		if err := w.project(w.ctx, w.tx, *record); err != nil {
			return err
		}
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	var changed sql.Result
	if record.Version == 1 {
		changed, err = w.tx.ExecContext(w.ctx, `INSERT INTO tasks(id,scope,phase,payload,revision,create_time,update_time) VALUES(?,?,?,?,1,?,?) ON CONFLICT(id) DO NOTHING`, record.ID, record.Scope, record.Phase, string(data), record.At, w.now)
	} else {
		changed, err = w.tx.ExecContext(w.ctx, `UPDATE tasks SET phase=?,payload=?,update_time=?,revision=revision+1 WHERE id=? AND scope=? AND revision=?`, record.Phase, string(data), w.now, record.ID, record.Scope, record.Version-1)
	}
	if err != nil {
		return err
	}
	count, err := changed.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return task.ErrConflict
	}
	_, err = w.tx.ExecContext(w.ctx, `INSERT INTO workflow_runs(id,task_id,phase,payload,create_time,update_time) VALUES(?,?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET phase=excluded.phase,payload=excluded.payload,update_time=excluded.update_time`, record.RunID, record.ID, record.Phase, string(data), w.now, w.now)
	if err != nil {
		return err
	}
	if !record.Live() && record.Phase != task.Unknown {
		if err := journal.Append(w.ctx, w.tx, "run:"+record.RunID, journal.Finished, record.Phase); err != nil {
			return err
		}
	}
	return journal.Append(w.ctx, w.tx, record.Scope, journal.Task, record.View)
}

// Command 记录控制动作和当前投递状态。
func (w *Writer) Command(cmd task.Command, out Result) error {
	// 答案可能包含表单内容。执行账本仅保留目标、动作和回执，正文由关联消息持有。
	cmd.Answer, cmd.Text = nil, ""
	data, err := json.Marshal(struct {
		// Command 是脱敏后的操作和版本。
		Command task.Command `json:"command"`
		// Delivery 是最近一次确认状态。
		Delivery task.Delivery `json:"delivery"`
	}{cmd, out.Delivery})
	if err != nil {
		return err
	}
	_, err = w.tx.ExecContext(w.ctx, `INSERT INTO task_commands(id,task_id,payload,create_time,update_time) VALUES(?,?,?,?,?)`, cmd.ID, out.Task.ID, string(data), w.now, w.now)
	if err != nil {
		return err
	}
	return journal.Append(w.ctx, w.tx, out.Scope, journal.Action, out)
}

// Active 返回所有尚需关注的任务。scope 为空仅供启动恢复扫描使用。
func (r Repository) Active(ctx context.Context, scope string) ([]task.Record, error) {
	return active(ctx, r.db, scope)
}

// queryReader 只用于读取多条快照。
type queryReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// active 使用阶段过滤，确保历史分页不会遗漏在途项。
func active(ctx context.Context, q queryReader, scope string) ([]task.Record, error) {
	rows, err := q.QueryContext(ctx, `SELECT payload FROM tasks WHERE (?='' OR scope=?) AND phase NOT IN (?,?,?,?) ORDER BY create_time`, scope, scope, task.Succeeded, task.Failed, task.Cancelled, task.Unknown)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []task.Record
	for rows.Next() {
		var data []byte
		var rec task.Record
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &rec); err != nil {
			return nil, err
		}
		result = append(result, rec)
	}
	return result, rows.Err()
}

// Snapshot 在一致事务中读取消息、关联任务、全部在途任务及流游标。
func (r Repository) Snapshot(ctx context.Context, scope string, before int64) (Page, error) {
	page := Page{Messages: []Message{}, Tasks: []task.View{}}
	err := r.Write(ctx, func(w *Writer) error {
		rows, err := w.tx.QueryContext(ctx, `SELECT payload FROM dialogue_messages WHERE scope=? AND (?=0 OR sequence<?) ORDER BY sequence DESC LIMIT 31`, scope, before, before)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if len(page.Messages) == 30 {
				page.Before = page.Messages[29].Sequence
				break
			}
			var raw []byte
			var m Message
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &m); err != nil {
				return err
			}
			page.Messages = append(page.Messages, m)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		slices.Reverse(page.Messages)
		current, err := active(ctx, w.tx, scope)
		if err != nil {
			return err
		}
		seen := map[string]bool{"": true}
		for _, v := range current {
			page.Tasks = append(page.Tasks, v.View)
			seen[v.ID] = true
		}
		for _, m := range page.Messages {
			if seen[m.TaskID] {
				continue
			}
			item, err := w.Task(m.TaskID)
			if err != nil {
				return err
			}
			page.Tasks = append(page.Tasks, item.View)
			seen[item.ID] = true
		}
		page.Preferences, err = w.Preferences(scope)
		if err != nil {
			return err
		}
		return w.tx.QueryRowContext(ctx, "SELECT coalesce(max(sequence),0) FROM workflow_cursors WHERE id=?", scope).Scan(&page.Cursor)
	})
	return page, err
}

// Preferences 读取会话人格，首次进入返回默认偏好。
func (w *Writer) Preferences(scope string) (persona.Preferences, error) {
	p, err := load[persona.Preferences](w.ctx, w.tx, "SELECT payload FROM dialogue_preferences WHERE id=?", scope)
	if errors.Is(err, ErrMissing) {
		return persona.Default(), nil
	}
	return p, err
}

// SetPreferences 只允许基于当前修订修改。
func (w *Writer) SetPreferences(scope string, p persona.Preferences) error {
	old, err := w.Preferences(scope)
	if err != nil {
		return err
	}
	if p.Version != old.Version || !p.Valid() {
		return task.ErrConflict
	}
	p.Version++
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = w.tx.ExecContext(w.ctx, `INSERT INTO dialogue_preferences(id,payload,create_time,update_time) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload,update_time=excluded.update_time`, scope, string(raw), w.now, w.now)
	if err != nil {
		return err
	}
	return journal.Append(w.ctx, w.tx, scope, journal.Preferences, p)
}

// ReadyIDs 按入队顺序只取可推进的任务标识。原生流由真实轮次持有，不进入后台二次派发。
func (r Repository) ReadyIDs(ctx context.Context) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id FROM tasks WHERE phase IN (?,?,?,?,?,?) AND coalesce(json_extract(payload,'$.Direct'),0)=0 ORDER BY create_time,rowid LIMIT 64`, task.Accepted, task.Planning, task.Queued, task.Running, task.Pausing, task.Stopping)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		result = append(result, id)
	}
	return result, rows.Err()
}
