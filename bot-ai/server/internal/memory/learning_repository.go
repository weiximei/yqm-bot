package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/extraction"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"

	"github.com/google/uuid"
)

// learningAccess 读取与提交共用授权检查，暂停读取与关闭学习独立。
func learningAccess(ctx context.Context, tx *sql.Tx, scope string) (LearningPlan, error) {
	var plan LearningPlan
	if err := checkScope(ctx, tx, scope); err != nil {
		return plan, err
	}
	p, err := policy(ctx, tx)
	if err != nil {
		return plan, err
	}
	if p.Temporary {
		return plan, ErrTemporary
	}
	if slices.Contains(p.Muted, scope) {
		return plan, ErrMissing
	}
	var data string
	err = tx.QueryRowContext(ctx, "SELECT payload FROM learning_plans WHERE id=?", scope).Scan(&data)
	if err == sql.ErrNoRows {
		return LearningPlan{Limit: 5, Bytes: 65536}, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(data), &plan)
	}
	return plan, err
}

// evidence 是仅在一次租约中可用的输入快照。
type evidence struct {
	// At 原任务时间戳，毫秒。
	At int64
	// ID 去重键。
	ID string
	// Origin 原始任务引用。
	Origin string
	// Text 经筛选的输入，空为跳过。
	Text string
	// Outcome 公开回复摘录，只用于本机查证。
	Outcome string
	// Failed 只说明当次请求失败。
	Failed bool
}

// sourceJoin 按轮次主键获取当前可见的已结算输入。归档、关闭上下文与未确认终态不入选。
const sourceJoin = sourceTables + sourceFilter

// sourceTables 保持批次与日周复盘的可见性联结一致。
const sourceTables = ` FROM learning_sources s
LEFT JOIN agent_turns a ON substr(s.origin,1,6)='agent:' AND a.id=substr(s.origin,7) AND a.del_flag='0'
LEFT JOIN agent_sessions u ON u.id=a.session_id AND u.del_flag='0' AND u.archived_at=0
LEFT JOIN bot_chat_turns t ON substr(s.origin,1,4)='bot:' AND t.id=substr(s.origin,5) AND t.del_flag='0'
LEFT JOIN bot_messages m ON m.id=t.id||':user' AND m.del_flag='0'
LEFT JOIN bot_conversations c ON c.id=m.conversation_id AND c.del_flag='0'
LEFT JOIN bots b ON b.id=c.bot_id AND b.del_flag='0'
LEFT JOIN main_bot_turns h ON substr(s.origin,1,5)='main:' AND h.id=substr(s.origin,6) AND h.del_flag='0'
LEFT JOIN learning_reviews r ON r.id=s.review_id `

// sourceFilter 只允许可见会话的已完成或已失败任务。
const sourceFilter = `WHERE s.scope=? AND s.del_flag='0' AND ((u.kind=? AND a.state IN (?,?)) OR
(b.id IS NOT NULL AND coalesce(json_extract(nullif(c.settings_json,''),'$.context'),1)=1 AND t.state IN (?,?)) OR h.phase IN (?,?)) `

// sourceArgsForLearning 保持证据查询与按周期汇总的终态集合一致。
func sourceArgsForLearning(scope string) []any {
	return []any{scope, conversation.AgentSessionChat, conversation.TurnCompleted, conversation.TurnFailed, conversation.TurnCompleted, conversation.TurnFailed, task.Succeeded, task.Failed}
}

// inputs 限制批次总字节。审核重读时必须保留原始摘要，不能改用别的来源。
func inputs(ctx context.Context, tx *sql.Tx, scope string, since, until int64, origin string) ([]evidence, error) {
	query := `SELECT s.id,s.origin,s.create_time,s.fingerprint,substr(coalesce(a.request,m.body,h.body,''),1,1537),coalesce(a.state,t.state,h.phase),substr(coalesce(a.reply,(SELECT body FROM bot_messages WHERE id=t.assistant_id AND del_flag='0'),json_extract(h.snapshot,'$.reply'),''),1,320)` + sourceJoin
	args := sourceArgsForLearning(scope)
	if origin != "" {
		query += " AND s.origin=?"
		args = append(args, origin)
	} else {
		query += " AND s.processed=0 AND s.create_time<=?"
		args = append(args, until)
		if since == 0 {
			query += " AND s.automatic=1"
		} else {
			query += " AND s.create_time>=?"
			args = append(args, since)
		}
		query += " ORDER BY s.create_time,s.id LIMIT 20"
	}
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []evidence
	for rows.Next() {
		var v evidence
		var hash, state string
		if err = rows.Scan(&v.ID, &v.Origin, &v.At, &hash, &v.Text, &state, &v.Outcome); err != nil {
			return nil, err
		}
		if !extraction.Safe(v.Outcome) {
			v.Outcome = ""
		}
		v.Failed = state == string(conversation.TurnFailed) || state == string(task.Failed)
		if digest(v.Text) != hash || !extraction.Safe(v.Text) {
			v.Text = ""
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// budget 统计本机所有范围同一本地日预留，未知结果也不能退还额度。
func budget(ctx context.Context, tx *sql.Tx, now time.Time) (calls, size int, err error) {
	err = tx.QueryRowContext(ctx, "SELECT count(*),coalesce(sum(bytes),0) FROM learning_jobs WHERE day=?", now.Format(time.DateOnly)).Scan(&calls, &size)
	return
}

// encoded 序列化仅含已校验标量和数组的本地契约。
func encoded(v any) string { raw, _ := json.Marshal(v); return string(raw) }

// readReview 核验范围及全部原始引用。失效来源不能贡献复盘或审核。
func readReview(ctx context.Context, tx *sql.Tx, scope, id string) (v Review, err error) {
	var raw string
	err = tx.QueryRowContext(ctx, "SELECT payload FROM learning_reviews WHERE scope=? AND id=? AND status<>?", scope, id, Rejected).Scan(&raw)
	if err == sql.ErrNoRows {
		return v, ErrMissing
	}
	if err != nil {
		return
	}
	if err = json.Unmarshal([]byte(raw), &v); err != nil {
		return
	}
	for _, ref := range v.Origins {
		rows, e := inputs(ctx, tx, scope, 0, 0, ref)
		if e != nil {
			return v, e
		}
		if len(rows) != 1 || rows[0].Text == "" {
			return v, ErrMissing
		}
		src := rows[0]
		v.Evidence = append(v.Evidence, Observation{src.Origin, src.At, src.Text, src.Outcome, src.Failed})

	}
	return
}

// putReview 当前候选按版本更新，驳回不保留文本和流程内容。
func putReview(ctx context.Context, tx *sql.Tx, scope string, v Review, memoryID string) error {

	v.Evidence = nil
	raw := encoded(v)
	if v.State == Rejected {
		raw = "{}"
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO learning_reviews(id,scope,status,revision,payload,memory_id,create_time,update_time)
VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET status=excluded.status,revision=excluded.revision,payload=excluded.payload,update_time=excluded.update_time,memory_id=CASE WHEN excluded.memory_id='' THEN learning_reviews.memory_id ELSE excluded.memory_id END`, v.ID, scope, v.State, v.Version, raw, memoryID, v.At, v.At)
	return err
}

// mergeFinding 聚合相同结论，流程相关的各次实践仍需逐次独立核验。
func mergeFinding(ctx context.Context, tx *sql.Tx, scope string, e evidence, f extraction.Finding, semantic bool, j *Job, at int64) error {
	id := ""
	if f.Kind != "" {
		key := []string{scope, string(f.Kind), strings.Join(strings.Fields(f.Statement), " ")}
		if f.Kind == extraction.Experience || f.Kind == extraction.Episode || e.Failed {
			key = append(key, e.Origin)
		}
		id = digest(key)
		var raw string
		var state ReviewState
		err := tx.QueryRowContext(ctx, "SELECT status,payload FROM learning_reviews WHERE id=?", id).Scan(&state, &raw)
		v := Review{ID: id, Kind: f.Kind, Statement: f.Statement, At: at, State: Pending, Failed: e.Failed, Semantic: semantic, Job: j.ID}
		switch {
		case errors.Is(err, sql.ErrNoRows):
			j.Added++
		case err != nil:
			return err
		case state == Rejected:
			j.Skipped++
			id = ""
		default:
			if err = json.Unmarshal([]byte(raw), &v); err != nil {
				return err
			}
			j.Merged++
		}
		if id != "" {
			v.Version++
			v.At = at
			if len(v.Origins) < 20 && (v.State == Pending || v.State == Accepted) {
				v.Origins = append(v.Origins, e.Origin)
			}
			if err = putReview(ctx, tx, scope, v, ""); err != nil {
				return err
			}
		}
	} else {
		j.Skipped++
	}
	date := time.UnixMilli(e.At)
	year, week := date.ISOWeek()
	_, err := tx.ExecContext(ctx, "UPDATE learning_sources SET processed=1,review_id=?,update_time=?,day=?,week=? WHERE id=?", id, at, date.Format(time.DateOnly), fmt.Sprintf("%d-W%02d", year, week), e.ID)
	return err
}

// excludeOrigins 遗忘时同时撤销所有范围中的同源候选及草案，禁用尚未处理的镜像。
func excludeOrigins(ctx context.Context, tx *sql.Tx, e Entry) error {
	// 自动记忆有两条原始回执，必须在擦除复盘内容前固定完整集合。
	ref := e.Origin
	if strings.HasPrefix(ref, "bot:") {
		ref = strings.TrimSuffix(ref, ":user")
	}
	refs, err := reviewIDs(ctx, tx, `SELECT ? UNION SELECT origin FROM learning_sources WHERE review_id IN (SELECT id FROM learning_reviews WHERE memory_id=?)
UNION SELECT x.value FROM learning_reviews r,json_each(r.payload,'$.origins') x WHERE r.memory_id=?`, ref, e.ID, e.ID)
	if err != nil {
		return err
	}
	origins := encodedIDs(refs)
	if _, err = tx.ExecContext(ctx, `UPDATE learning_jobs SET status=CASE WHEN bytes>0 THEN ? ELSE ? END,lease='' WHERE status IN (?,?,?) AND scope IN (SELECT scope FROM learning_sources WHERE processed=0 AND origin IN (SELECT value FROM json_each(?)))`, NeedsReview, Cancelled, Running, Queued, RetryWait, origins); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE learning_sources SET processed=1,del_flag='1' WHERE origin IN (SELECT value FROM json_each(?))`, origins); err != nil {
		return err
	}
	// 共享回执的其他记忆保留用户管理入口。撤回回执后无法再恢复，仍允许纠正或遗忘。
	const overlap = `SELECT r.id FROM learning_reviews r,json_each(r.payload,'$.origins') x WHERE x.value IN (SELECT value FROM json_each(?))`
	ids, err := reviewIDs(ctx, tx, "SELECT memory_id FROM learning_reviews WHERE status=? AND memory_id<>? AND id IN ("+overlap+")", Adopted, e.ID, origins)
	if err != nil {
		return err
	}
	for _, id := range ids {
		other, err := current(ctx, tx, id)
		if err != nil {
			return err
		}
		if err = pauseAdoption(ctx, tx, other); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE learning_reviews SET status=?,payload='{}',revision=revision+1 WHERE memory_id=? OR (status<>? AND id IN (`+overlap+"))", Rejected, e.ID, Suspended, origins)
	return err
}

// learning 按当前可见证据生成日、周清单。失效内容不计入汇总。
func (r repository) learning(ctx context.Context, scope string, since, after int64, window string) (out LearningView, err error) {
	out.Jobs = []Job{}
	out.Reviews = []Review{}
	out.Reports = []Summary{}
	now := time.Now()
	err = storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		plan, e := learningAccess(ctx, tx, scope)
		if e != nil {
			return e
		}
		out.Plan = plan
		batch, e := inputs(ctx, tx, scope, since, now.UnixMilli(), "")
		if e != nil {
			return e
		}
		out.Count = len(batch)
		out.Used, out.Bytes, e = budget(ctx, tx, now)
		if e != nil {
			return e
		}
		rows, e := tx.QueryContext(ctx, "SELECT status,payload,bytes FROM learning_jobs WHERE scope=? ORDER BY create_time DESC LIMIT 12", scope)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var j Job
			var raw string
			var state JobState
			var size int
			if e = rows.Scan(&state, &raw, &size); e != nil {
				return e
			}
			if e = json.Unmarshal([]byte(raw), &j); e != nil {
				return e
			}
			j.State = state
			j.Bytes = size
			out.Jobs = append(out.Jobs, j)
		}
		if e = rows.Err(); e != nil {
			return e
		}
		ids, e := reviewIDs(ctx, tx, `SELECT id FROM learning_reviews r WHERE scope=? AND status<>? AND (?=0 OR rowid<?)
AND (?='' OR EXISTS(SELECT 1 FROM learning_sources s WHERE s.scope=r.scope AND (s.day=? OR s.week=?) AND (s.review_id=r.id OR (json_extract(r.payload,'$.check') IS NOT NULL AND s.origin IN (SELECT value FROM json_each(r.payload,'$.origins'))))))
ORDER BY rowid DESC LIMIT 51`, scope, Rejected, after, after, window, window, window)
		if e != nil {
			return e
		}
		out.Reports, e = reports(ctx, tx, scope)
		if e != nil {
			return e
		}
		if e = tx.QueryRowContext(ctx, "SELECT coalesce(max(due),0) FROM learning_plans WHERE id=?", scope).Scan(&out.Due); e != nil {
			return e
		}
		for i, id := range ids {
			if i == 50 {
				break
			}
			v, e := readReview(ctx, tx, scope, id)
			if errors.Is(e, ErrMissing) {
				continue
			}
			if e != nil {
				return e
			}
			out.Reviews = append(out.Reviews, v)
		}
		if len(ids) > 50 {
			return tx.QueryRowContext(ctx, "SELECT rowid FROM learning_reviews WHERE id=?", ids[49]).Scan(&out.Next)
		}
		return nil
	})
	return
}

// reviewIDs 先关闭结果集再核实证据，避免持有游标修改同表。
func reviewIDs(ctx context.Context, tx *sql.Tx, q string, args ...any) (ids []string, err error) {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// configureLearning 与作业撤权共同提交，避免旧令牌越过配置边界。
func configureLearning(ctx context.Context, tx *sql.Tx, scope string, next LearningPlan, due, at int64) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO learning_plans(id,payload,revision,due,create_time,update_time) VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload,revision=excluded.revision,due=excluded.due,update_time=excluded.update_time`, scope, encoded(next), next.Version, due, at, at)
	if e == nil {
		e = invalidate(ctx, tx, scope)
	}
	return e
}

// stopLearningJob 已发出的调用保留人工核对状态，未发出时直接撤回。
func stopLearningJob(ctx context.Context, tx *sql.Tx, c LearningCommand, states []JobState, at int64) error {
	result, updateErr := tx.ExecContext(ctx, `UPDATE learning_jobs SET status=CASE WHEN bytes>0 AND status=? THEN ? ELSE ? END,lease='',update_time=? WHERE scope=? AND id=? AND status IN (?,?,?)`, Running, NeedsReview, Cancelled, at, c.Scope, c.ID, states[0], states[1], states[2])
	if updateErr != nil {
		return updateErr
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return ErrConflict
	}
	return nil
}

// enqueue 同一范围只允许一个未结算批次，外发不明时禁止跨批重发。
func enqueue(ctx context.Context, tx *sql.Tx, scope string, version int, since, at int64) (string, error) {
	j := Job{ID: uuid.NewString(), At: at, State: Queued, Since: since}
	res, err := tx.ExecContext(ctx, `INSERT INTO learning_jobs(id,scope,status,revision,payload,due,create_time,update_time)
SELECT ?,?,?,?,?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM learning_jobs WHERE scope=? AND status IN (?,?,?,?))`, j.ID, scope, j.State, version, encoded(j), at, at, at, scope, Queued, Running, RetryWait, NeedsReview)
	if err != nil {
		return "", err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return "", ErrConflict
	}
	return j.ID, nil
}

// invalidate 使旧策略的在途结果立即失去提交权。
func invalidate(ctx context.Context, tx *sql.Tx, scope string) error {
	_, err := tx.ExecContext(ctx, "UPDATE learning_jobs SET status=CASE WHEN bytes>0 THEN ? ELSE ? END,lease='' WHERE (scope=? OR ?='') AND status IN (?,?,?)", NeedsReview, Cancelled, scope, scope, Queued, RetryWait, Running)
	return err
}

// reserveBudget 将尝试标识和输入大小先行持久化。
func reserveBudget(ctx context.Context, tx *sql.Tx, b *batch, now time.Time, size int) error {
	b.Model = b.plan.Model
	b.Connection = b.plan.Connection
	_, err := tx.ExecContext(ctx, "UPDATE learning_jobs SET day=?,bytes=?,payload=? WHERE id=?", now.Format(time.DateOnly), size, encoded(b.Job), b.ID)
	return err
}

// ownsLease 无法核验时保守停止推理，不继续等待输出。
func (r repository) ownsLease(ctx context.Context, b *batch) bool {
	var ok bool
	err := r.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM learning_jobs WHERE id=? AND lease=? AND due>?)", b.ID, b.lease, time.Now().UnixMilli()).Scan(&ok)
	return err == nil && ok
}

// finishJob 结算前已有租约验证，仍以行数检查状态变更。
func finishJob(ctx context.Context, tx *sql.Tx, b *batch, now time.Time) error {
	res, err := tx.ExecContext(ctx, "UPDATE learning_jobs SET status=?,payload=?,lease='',update_time=? WHERE id=? AND lease=?", b.State, encoded(b.Job), now.UnixMilli(), b.ID, b.lease)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return ErrConflict
	}
	return nil
}
