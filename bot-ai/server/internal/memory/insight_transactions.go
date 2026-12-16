package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/insights"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// insightRead 从一致快照核验作用域和来源，禁止根据客户端自报目录扩大权限。
func (r repository) insightRead(ctx context.Context, q InsightQuery, now time.Time, out *InsightView) error {
	return storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		if q.Session != "" {
			if q.Scope != "" || q.Section != UsageSection && q.Section != OverviewSection && q.Section != DetailSection {
				return ErrInput
			}
			scope, e := sessionProject(ctx, tx, q)
			if e != nil {
				return e
			}
			q.Scope = scope
			p, e := policy(ctx, tx)
			if e != nil {
				return e
			}
			if !p.Enabled {
				return ErrMissing
			}
		} else if q.Kind != "" || q.Section == UsageSection {
			return ErrInput
		}
		if !strings.HasPrefix(q.Scope, "workspace:") {
			return ErrInput
		}
		if _, e := learningAccess(ctx, tx, q.Scope); e != nil {
			return e
		}
		out.Scope = q.Scope
		if e := prefs(ctx, tx, q.Scope, out); e != nil {
			return e
		}
		switch q.Section {
		case OverviewSection, DetailSection:
			if q.Session != "" && !out.Enabled {
				return nil
			}
			items, e := reminders(ctx, tx, q.Scope, now)
			if e != nil {
				return e
			}
			for _, x := range items {
				if q.Session != "" && x.Hidden {
					continue
				}
				if q.Section == DetailSection && x.ID != q.Item {
					continue
				}
				if q.Section == OverviewSection {
					x.Reviews = nil
					x.Entry = nil
				}
				out.Items = append(out.Items, x)
			}
			if q.Section == DetailSection && len(out.Items) == 0 {
				return ErrMissing
			}
		case UsageSection:
			if (q.Turn == "") == (len(q.Turns) == 0) || len(q.Turns) > 100 {
				return ErrInput
			}
			for _, turn := range q.Turns {
				if !conversation.ValidID(turn) {
					return ErrInput
				}
			}
			var e error
			out.Uses, e = uses(ctx, tx, q, 0, 1<<62, "")
			if e != nil {
				return e
			}
			if len(q.Turns) > 0 {
				out.Counts = make(map[string]int)
				for _, v := range out.Uses {
					_, id, _ := strings.Cut(v.Origin, ":")
					out.Counts[id]++
				}
				out.Uses = nil
			}
		case GrowthSection:
			if q.Memory != "" {
				return ErrInput
			}
			if e := prepareGrowth(ctx, tx, q, now, out); e != nil {
				return e
			}
		case RelationSection:
			entry, e := current(ctx, tx, q.Memory)
			if e != nil || entry.Scope != q.Scope {
				return ErrMissing
			}
			out.Edges, e = edges(ctx, tx, q.Scope, q.Memory)
			if e != nil {
				return e
			}
			out.Uses, e = uses(ctx, tx, q, 0, 1<<62, "")
			if e != nil {
				return e
			}
			ids, e := reviewIDs(ctx, tx, "SELECT id FROM learning_reviews WHERE scope=? AND memory_id=? AND status<>? ORDER BY update_time DESC,id", q.Scope, q.Memory, Rejected)
			if e != nil {
				return e
			}
			for _, id := range ids {
				v, e := readReview(ctx, tx, q.Scope, id)
				if errors.Is(e, ErrMissing) {
					continue
				}
				if e != nil {
					return e
				}
				out.Evidence = append(out.Evidence, v)
				if v.Check != "" && entry.Adoption == v.ID {
					ids, e := reviewIDs(ctx, tx, "SELECT id FROM learning_reviews WHERE scope=? AND status=? AND json_extract(payload,'$.check')=? ORDER BY update_time DESC,id", q.Scope, Disputed, v.Check)
					if e != nil {
						return e
					}
					for _, ref := range ids {
						negative, e := readReview(ctx, tx, q.Scope, ref)
						if errors.Is(e, ErrMissing) {
							continue
						}
						if e != nil {
							return e
						}
						out.Evidence = append(out.Evidence, negative)
					}
				}
			}
		default:
			return ErrInput
		}
		return paginate(out, q)
	})
}

// insightChange 事务内重读业务目标，避免操作过期的证据。
func (r repository) insightChange(ctx context.Context, c insights.Command, now time.Time) (result Result, err error) {
	err = storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		if _, e := learningAccess(ctx, tx, c.Scope); e != nil {
			return e
		}
		hash := digest([]any{"insights", c})
		prior, ok, e := replay(ctx, tx, c.RequestID, hash, Configure)
		if e != nil {
			return e
		}
		if ok {
			switch c.Action {
			case insights.Rate, insights.Clear:
				used, e := uses(ctx, tx, InsightQuery{Scope: c.Scope}, 0, 1<<62, c.ID)
				if e != nil {
					return e
				}
				if len(used) != 1 {
					return ErrMissing
				}
			case insights.Link, insights.Reconfirm, insights.Unlink:
				for _, id := range []string{c.Source, c.Target} {
					v, e := current(ctx, tx, id)
					if e != nil || v.Scope != c.Scope || v.Paused {
						return ErrMissing
					}
				}
			case insights.Snooze, insights.Dismiss, insights.Reset:
				list, e := reminders(ctx, tx, c.Scope, now)
				if e != nil {
					return e
				}
				if !slices.ContainsFunc(list, func(x Reminder) bool { return x.ID == c.ID }) {
					return ErrMissing
				}
			}
			result = prior
			return nil
		}
		at := now.UnixMilli()
		result = Result{ID: c.ID, Version: c.Version + 1}
		switch c.Action {
		case insights.Configure:
			var view InsightView
			if e = prefs(ctx, tx, c.Scope, &view); e != nil {
				return e
			}
			if view.Version != c.Version {
				return ErrConflict
			}
			result.ID = c.Scope
			_, e = tx.ExecContext(ctx, `INSERT INTO memory_reminder_preferences(id,payload,revision,create_time,update_time) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload,revision=excluded.revision,update_time=excluded.update_time`, c.Scope, encoded(c.Enabled), result.Version, at, at)
		case insights.Snooze, insights.Dismiss, insights.Reset:
			list, err := reminders(ctx, tx, c.Scope, now)
			if err != nil {
				return err
			}
			var item Reminder
			for _, v := range list {
				if v.ID == c.ID {
					item = v
					break
				}
			}
			if item.ID == "" {
				return ErrMissing
			}
			if item.Version != c.Version || item.Evidence != c.Evidence {
				return ErrConflict
			}
			d := insights.Decision{Version: result.Version}
			if c.Action == insights.Snooze {
				d.Until = time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).UnixMilli()
			}
			if c.Action == insights.Dismiss {
				d.Ignored = item.Keys
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO memory_reminder_states(id,owner,payload,revision,create_time,update_time) VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload,revision=excluded.revision,update_time=excluded.update_time`, c.ID, item.Owner, encoded(d), d.Version, at, at)
		case insights.Rate, insights.Clear:
			if c.ID == "" || c.Action == insights.Rate && c.Rating != insights.Helpful && c.Rating != insights.Negative {
				return ErrInput
			}
			list, err := uses(ctx, tx, InsightQuery{Scope: c.Scope}, 0, 1<<62, c.ID)
			if err != nil {
				return err
			}
			if len(list) != 1 {
				return ErrMissing
			}
			if list[0].Version != c.Version {
				return ErrConflict
			}
			if c.Action == insights.Clear {
				c.Rating = ""
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO memory_usage_feedback(id,payload,revision,create_time,update_time) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload,revision=excluded.revision,update_time=excluded.update_time`, c.ID, encoded(c.Rating), result.Version, at, at)
		case insights.Link, insights.Reconfirm, insights.Unlink:
			result, e = changeRelation(ctx, tx, c, at)
		default:
			return ErrInput
		}
		if e != nil {
			return e
		}
		return receipt(ctx, tx, c.RequestID, hash, result)
	})
	return
}

// changeRelation 规范化无序端点作为唯一键，保留用户选择的例外方向；重建递增修订防止旧请求覆盖。
func changeRelation(ctx context.Context, tx *sql.Tx, c insights.Command, at int64) (Result, error) {
	if c.Source == "" || c.Source == c.Target || c.Target == "" {
		return Result{}, ErrInput
	}
	a, e := current(ctx, tx, c.Source)
	if e != nil || a.Scope != c.Scope {
		return Result{}, ErrMissing
	}
	b, e := current(ctx, tx, c.Target)
	if e != nil || b.Scope != c.Scope {
		return Result{}, ErrMissing
	}
	if a.Version != c.From || b.Version != c.To || a.Paused || b.Paused {
		return Result{}, ErrConflict
	}
	id := digest([]string{c.Scope, min(a.ID, b.ID), max(a.ID, b.ID)})
	var version int
	var raw string
	var removed bool
	e = tx.QueryRowContext(ctx, "SELECT revision,payload,del_flag='1' FROM memory_relations WHERE id=?", id).Scan(&version, &raw, &removed)
	if e != nil && e != sql.ErrNoRows {
		return Result{}, e
	}
	if c.Action == insights.Link {
		if c.Relation != insights.Exception && c.Relation != insights.Related {
			return Result{}, ErrInput
		}
		if c.Version != 0 || e == nil && !removed {
			return Result{}, ErrConflict
		}
	} else {
		if e != nil || removed || id != c.ID {
			return Result{}, ErrMissing
		}
		var edge insights.Edge
		if e = json.Unmarshal([]byte(raw), &edge); e != nil {
			return Result{}, e
		}
		if version != c.Version || edge.Source != c.Source || edge.Target != c.Target {
			return Result{}, ErrConflict
		}
		c.Relation = edge.Relation
	}
	version++
	edge := insights.Edge{ID: id, Source: a.ID, Target: b.ID, From: a.Version, To: b.Version, Version: version, Relation: c.Relation}
	flag := "0"
	if c.Action == insights.Unlink {
		flag = "1"
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO memory_relations(id,source,target,payload,revision,del_flag,create_time,update_time) VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET source=excluded.source,target=excluded.target,payload=excluded.payload,revision=excluded.revision,del_flag=excluded.del_flag,update_time=excluded.update_time`, id, a.ID, b.ID, encoded(edge), version, flag, at, at)
	return Result{id, version}, e
}
