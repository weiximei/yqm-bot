package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/consolidation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/extraction"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/insights"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// sessionProject 从持久会话反查真实项目，目录不一致、群聊和原生终端不可读。
func sessionProject(ctx context.Context, tx *sql.Tx, q InsightQuery) (string, error) {
	var root, id string
	switch q.Kind {
	case AgentSession:
		if e := tx.QueryRowContext(ctx, "SELECT workspace_id FROM agent_sessions WHERE id=? AND kind=? AND archived_at=0 AND del_flag='0'", q.Session, conversation.AgentSessionChat).Scan(&id); e != nil {
			return "", ErrMissing
		}
	case BotSession:
		var owner string
		if e := tx.QueryRowContext(ctx, "SELECT b.id,b.directory FROM bots b JOIN bot_conversations c ON c.bot_id=b.id WHERE b.kind=? AND b.del_flag='0' AND c.id=? AND c.del_flag='0'", bot.KindAssistant, q.Session).Scan(&owner, &root); e != nil {
			return "", ErrMissing
		}
		cfg, e := settings.Read(ctx, tx, owner, q.Session)
		if e != nil || !cfg.Context {
			return "", ErrMissing
		}
		if cfg.Directory != "" {
			root = cfg.VerifiedDirectory
		}
	default:
		return "", ErrInput
	}
	ws, e := storage.ReadWorkspaces(ctx, tx)
	if e != nil {
		return "", e
	}
	for _, w := range ws {
		if id != "" && w.ID == id || root != "" && w.Root == root {
			return projectKey(w.ID, w.Root), nil
		}
	}
	return "", ErrMissing
}

// uses 从登记任务映射到发送标识，一次查询核对摘要、版本和用户反馈。
func uses(ctx context.Context, tx *sql.Tx, q InsightQuery, start, end int64, only string) ([]insights.Use, error) {
	query := `SELECT z.id,z.memory_id,z.version,z.reason,s.origin,s.create_time,s.fingerprint,substr(coalesce(a.request,m.body,''),1,1537),v.payload,coalesce(f.payload,'""'),coalesce(f.revision,0)` +
		sourceTables + ` JOIN memory_usage z ON z.turn=coalesce(a.id,t.assistant_id) AND z.sent=1
 JOIN memories n ON n.id=z.memory_id AND n.scope=s.scope
 JOIN memory_versions v ON v.memory_id=n.id AND v.order_num=z.version
 LEFT JOIN memory_usage_feedback f ON f.id=z.id ` + sourceFilter + ` AND s.create_time>=? AND s.create_time<?
 AND ((a.id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM bot_chat_replies other WHERE other.id=z.turn)) OR (b.kind=? AND NOT EXISTS(SELECT 1 FROM agent_turns other WHERE other.id=z.turn) AND EXISTS (SELECT 1 FROM bot_chat_replies x WHERE x.id=z.turn AND x.turn_id=t.id AND x.del_flag='0')))`
	args := append(sourceArgsForLearning(q.Scope), start, end, bot.KindAssistant)
	if only != "" {
		query += " AND z.id=?"
		args = append(args, only)
	}
	if q.Memory != "" {
		query += " AND n.id=?"
		args = append(args, q.Memory)
	}
	if q.Session != "" {
		if q.Kind == BotSession {
			query += " AND c.id=? AND t.id"
		} else {
			query += " AND u.id=? AND a.id"
		}
		args = append(args, q.Session)
		if len(q.Turns) > 0 {
			query += " IN (SELECT value FROM json_each(?))"
			args = append(args, encoded(q.Turns))
		} else {
			query += "=?"
			args = append(args, q.Turn)
		}
	}
	rows, e := tx.QueryContext(ctx, query+" ORDER BY s.create_time DESC,s.origin,z.id", args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []insights.Use
	// 同一来源可能命中多条记忆，原文和指纹在本事务内固定，只校验一次。
	var origin string
	var visible bool
	for rows.Next() {
		var v insights.Use
		var hash, snapshot, rating string
		var version Entry
		if e = rows.Scan(&v.ID, &v.Memory, &v.Revision, &v.Reason, &v.Origin, &v.At, &hash, &v.Text, &snapshot, &rating, &v.Version); e != nil {
			return nil, e
		}
		if origin != v.Origin {
			origin = v.Origin
			visible = digest(v.Text) == hash && extraction.Safe(v.Text) && !extraction.Temporary(v.Text)
		}
		if !visible || v.Reason != pinned && v.Reason != keyword {
			continue
		}
		if e = json.Unmarshal([]byte(snapshot), &version); e != nil {
			return nil, e
		}
		if version.Scope != q.Scope || version.Version != v.Revision || version.ID != v.Memory {
			continue
		}
		if e = json.Unmarshal([]byte(rating), &v.Rating); e != nil {
			return nil, e
		}
		if v.Rating != "" && v.Rating != insights.Helpful && v.Rating != insights.Negative {
			return nil, ErrConflict
		}
		v.Title = version.Title
		v.Statement = version.Statement
		out = append(out, v)
	}
	return out, rows.Err()
}

// checks 按登记日期查询检查，不将排除回执或失效来源算作成功。
func checks(ctx context.Context, tx *sql.Tx, scope string, from, to int64) (out []insights.Check, err error) {
	ids, err := reviewIDs(ctx, tx, `SELECT v.id FROM learning_reviews v JOIN learning_sources s ON s.scope=v.scope AND s.origin=json_extract(v.payload,'$.origins[0]') WHERE v.scope=? AND v.status IN (?,?) AND json_extract(v.payload,'$.check') IS NOT NULL AND s.create_time>=? AND s.create_time<? ORDER BY s.create_time DESC,v.id`, scope, Verified, Disputed, from, to)
	if err != nil {
		return
	}
	for _, id := range ids {
		v, e := readReview(ctx, tx, scope, id)
		if errors.Is(e, ErrMissing) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if len(v.Evidence) != 1 || v.Check.Topic() == "" {
			continue
		}
		a := v.Evidence[0]
		receipts, e := checkReceipts(ctx, tx, v.Origins[0])
		if e != nil {
			return nil, e
		}
		if passed, ok := receipts[v.Check]; !ok || passed == v.Failed {
			continue
		}
		out = append(out, insights.Check{Origin: v.Origins[0], Name: string(v.Check), At: a.At, Failed: v.Failed, Questioned: v.State == Disputed && !v.Failed})
	}
	return
}

// prefs 读取当前项目单独开关。
func prefs(ctx context.Context, tx *sql.Tx, scope string, v *InsightView) error {
	e := tx.QueryRowContext(ctx, "SELECT payload='true',revision FROM memory_reminder_preferences WHERE id=?", scope).Scan(&v.Enabled, &v.Version)
	if e == sql.ErrNoRows {
		return nil
	}
	return e
}

// reminders 所有候选先核验可见来源，再合并同检查反例和流程。
func reminders(ctx context.Context, tx *sql.Tx, scope string, now time.Time) ([]Reminder, error) {
	ids, e := reviewIDs(ctx, tx, `SELECT id FROM learning_reviews WHERE scope=? AND (status IN (?,?) OR (status=? AND json_extract(payload,'$.kind')=?)) ORDER BY id`, scope, Suspended, Disputed, Pending, extraction.Procedure)
	if e != nil {
		return nil, e
	}
	bad := map[consolidation.Check][]Review{}
	var items []Reminder
	var paused []Review
	for _, id := range ids {
		v, err := readReview(ctx, tx, scope, id)
		if errors.Is(err, ErrMissing) {
			continue
		}
		if err != nil {
			return nil, err
		}
		switch v.State {
		case Disputed:
			if v.Check != "" {
				bad[v.Check] = append(bad[v.Check], v)
			}
		case Suspended:
			paused = append(paused, v)
		case Pending:
			if !consolidation.Ready(v.Origins, 0) {
				continue
			}
			var proofs, negative int
			if err = tx.QueryRowContext(ctx, `SELECT count(DISTINCT CASE WHEN status=? AND json_extract(payload,'$.origins[0]') IN (SELECT value FROM json_each(?)) THEN json_extract(payload,'$.origins[0]') END),coalesce(sum(status=?),0) FROM learning_reviews WHERE scope=? AND json_extract(payload,'$.condition')=? AND json_extract(payload,'$.steps')=?`, Verified, encoded(v.Origins), Disputed, scope, v.Condition, v.Steps).Scan(&proofs, &negative); err != nil {
				return nil, err
			}
			if proofs < 3 || negative != 0 {
				continue
			}
			items = append(items, Reminder{Owner: v.ID, Title: "可整理为 Skill · " + v.Condition, At: v.At, Kind: insights.Skill, Reviews: []Review{v}})
		}
	}
	for _, v := range paused {
		list := bad[v.Check]
		if len(list) == 0 {
			continue
		}
		_, owner, err := adoptionRow(ctx, tx, scope, v.ID)
		if err != nil {
			return nil, err
		}
		ent, err := current(ctx, tx, owner)
		if errors.Is(err, ErrMissing) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !ent.Paused || ent.Adoption != v.ID || ent.Scope != scope {
			continue
		}
		items = append(items, Reminder{Owner: owner, Entry: &ent, Title: ent.Title + "已暂停", Kind: insights.Dispute, Reviews: list})
	}
	for i := range items {
		x := &items[i]
		x.ID = digest([]any{scope, x.Kind, x.Owner})
		for _, r := range x.Reviews {
			x.At = max(x.At, r.At)
			for _, o := range r.Origins {
				x.Keys = append(x.Keys, digest(o))
			}
		}
		slices.Sort(x.Keys)
		x.Evidence = digest([]any{x.Reviews, x.Entry})
		var d insights.Decision
		var raw string
		err := tx.QueryRowContext(ctx, "SELECT payload FROM memory_reminder_states WHERE id=?", x.ID).Scan(&raw)
		if err == nil {
			if err = json.Unmarshal([]byte(raw), &d); err != nil {
				return nil, err
			}
		} else if err != sql.ErrNoRows {
			return nil, err
		}
		x.Version = d.Version
		x.Hidden = d.Hidden(now, x.Keys)
	}
	slices.SortStableFunc(items, func(a, b Reminder) int {
		if a.Kind != b.Kind {
			return strings.Compare(string(a.Kind), string(b.Kind))
		}
		return int(b.At - a.At)
	})
	return items, nil
}

// edges 查询同项目两端当前版本；固定或暂停不会改变内容确认依据。
func edges(ctx context.Context, tx *sql.Tx, scope, id string) (out []insights.Edge, err error) {
	rows, e := tx.QueryContext(ctx, `SELECT l.payload,CASE WHEN a.id=? THEN b.title ELSE a.title END,CASE WHEN a.id=? THEN b.revision ELSE a.revision END,
 CASE WHEN a.id=? THEN b.statement ELSE a.statement END,
 json_extract(va.payload,'$.statement'),json_extract(vb.payload,'$.statement'),
 EXISTS (SELECT 1 FROM memory_versions v WHERE ((v.memory_id=a.id AND v.order_num>json_extract(l.payload,'$.from')) OR (v.memory_id=b.id AND v.order_num>json_extract(l.payload,'$.to'))) AND json_extract(v.payload,'$.action')=?)
 FROM memory_relations l JOIN memories a ON a.id=l.source JOIN memories b ON b.id=l.target
 JOIN memory_versions va ON va.memory_id=a.id AND va.order_num=json_extract(l.payload,'$.from')
 JOIN memory_versions vb ON vb.memory_id=b.id AND vb.order_num=json_extract(l.payload,'$.to')
 WHERE (a.id=? OR b.id=?) AND a.scope=? AND b.scope=? AND a.paused=0 AND b.paused=0 AND l.del_flag='0' ORDER BY l.id`, id, id, id, Correct, id, id, scope, scope)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var v insights.Edge
		var raw string
		var title, statement, oldA, oldB string
		var other int
		var stale bool
		if e = rows.Scan(&raw, &title, &other, &statement, &oldA, &oldB, &stale); e != nil {
			return nil, e
		}
		if e = json.Unmarshal([]byte(raw), &v); e != nil {
			return nil, e
		}
		v.Title = title
		v.Statement = statement
		if stale {
			v.Previous = []string{oldA, oldB}
			if v.Source != id {
				slices.Reverse(v.Previous)
			}
		}
		v.Other = other
		v.Stale = stale
		out = append(out, v)
	}
	return out, rows.Err()
}
