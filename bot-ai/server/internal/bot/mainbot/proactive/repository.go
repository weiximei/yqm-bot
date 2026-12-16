package proactive

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/extraction"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// repository 只在宿主连接池内访问日程及主会话。
type repository struct {
	// db 由宿主统一关闭。
	db *sql.DB
}

// encode 只用于已通过校验的本包字符串、数字和布尔值。
func encode(v any) string { b, _ := json.Marshal(v); return string(b) }

// read 解码当前记录，不存在时保留初始化值。
func read(ctx context.Context, q storage.RowQuerier, dst any, query string, args ...any) error {
	var raw string
	err := q.QueryRowContext(ctx, query, args...).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), dst)
}

// settings 兼容旧库，未经选择不发送。
func settings(ctx context.Context, q storage.RowQuerier) (Plan, error) {
	p := Plan{Mode: Daily, Zone: "Local", At: "10:00", From: "22:00", Until: "08:00", Revisit: true, Work: true, Chat: true, Research: true, Feeds: []string{}}
	err := read(ctx, q, &p, "SELECT payload FROM main_bot_proactive_settings WHERE id=?", dialogue.Main)
	return p, err
}

// allowed 拒绝临时模式及被停用主会话。
func allowed(ctx context.Context, q storage.RowQuerier) error {
	var p memory.Policy
	if err := read(ctx, q, &p, "SELECT payload FROM memory_policies LIMIT 1"); err != nil {
		return err
	}
	if p.Temporary || slices.Contains(p.Muted, "session:main") {
		return memory.ErrTemporary
	}
	return nil
}

// saveTopic 仅更新来源引用对应的状态。
func saveTopic(ctx context.Context, tx *sql.Tx, id string, f topic, at int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO main_bot_followups(id,payload,create_time,update_time) VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload,update_time=excluded.update_time`, id, encode(f), at, at)
	return err
}

// sourceSQL 只从真实用户受理登记取样，拒绝已撤回或没有来源证明的历史。
const sourceSQL = ` FROM main_bot_turns t JOIN learning_sources l ON l.origin='main:'||t.id AND l.scope='session:main' AND l.del_flag='0'
LEFT JOIN main_bot_followups f ON f.id=t.id WHERE t.del_flag='0' AND t.target_id='' `

// change 复核原话题与消息身份，无正文幂等回执与动作同事务。
func (r repository) change(ctx context.Context, c Command) error {
	now := time.Now().UnixMilli()
	hash, _ := dialogue.Fingerprint(c)
	return storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		var prior string
		err := tx.QueryRowContext(ctx, "SELECT digest FROM memory_receipts WHERE id=?", c.RequestID).Scan(&prior)
		if err == nil {
			if prior == hash {
				return nil
			}
			return memory.ErrConflict
		}
		if err != sql.ErrNoRows {
			return err
		}
		p, e := settings(ctx, tx)
		if e != nil {
			return e
		}
		switch c.Action {
		case Configure, Pause:
			if c.Action == Pause {
				p.Enabled = false
			} else {
				if c.Plan.Version != p.Version {
					return memory.ErrConflict
				}
				c.Plan.Since = p.Since
				if !p.Enabled && c.Plan.Enabled {
					c.Plan.Since = now
				}
				p = c.Plan
			}
			p.Version++
			_, err = tx.ExecContext(ctx, `INSERT INTO main_bot_proactive_settings(id,payload,revision,create_time,update_time) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload,revision=excluded.revision,update_time=excluded.update_time`, dialogue.Main, encode(p), p.Version, now, now)
		case Seen:
			var seq int64
			err = tx.QueryRowContext(ctx, `SELECT m.sequence FROM dialogue_messages m JOIN main_bot_daily_deliveries d ON d.message=m.id WHERE m.scope=? AND m.id=? AND m.del_flag='0'`, dialogue.Main, c.ID).Scan(&seq)
			if err == sql.ErrNoRows {
				return memory.ErrMissing
			}
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, "UPDATE main_bot_proactive_settings SET seen=max(seen,?) WHERE id=?", seq, dialogue.Main)
			return err
		case Follow, Resolve, Mute:
			if e = allowed(ctx, tx); e != nil {
				return e
			}
			var text, raw, registered string
			err = tx.QueryRowContext(ctx, "SELECT t.body,l.fingerprint,coalesce(f.payload,'{}')"+sourceSQL+"AND t.id=?", c.ID).Scan(&text, &registered, &raw)
			if errors.Is(err, sql.ErrNoRows) {
				return memory.ErrMissing
			}
			if err != nil {
				return err
			}
			originHash, _ := dialogue.Fingerprint(text)
			if originHash != registered || !extraction.Safe(text) || extraction.Temporary(text) {
				return memory.ErrInput
			}
			var f topic
			if err = json.Unmarshal([]byte(raw), &f); err != nil {
				return err
			}
			f.Pinned = c.Action == Follow
			f.Closed = !f.Pinned
			f.Muted = c.Action == Mute
			f.Count = 0
			if f.Pinned {
				f.Last = 0
			}
			err = saveTopic(ctx, tx, c.ID, f, now)
		default:
			return memory.ErrInput
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO memory_receipts(id,digest,target,version,create_time,update_time) VALUES(?,?,?,?,?,?)", c.RequestID, hash, dialogue.Main, p.Version, now, now)
		return err
	})
}

// Change 校验时间、互斥授权和动作后唤醒调度，关闭后不继续使用旧配置。
func (s *Service) Change(ctx context.Context, c Command) error {
	if !conversation.ValidID(c.RequestID) {
		return memory.ErrInput
	}
	if c.Action == Configure {
		p := c.Plan
		if !p.valid() || p.Online && len(p.Feeds) == 0 || len(p.Feeds) > 3 || len(p.Connection) > 250 || len(p.Model) > 200 || (p.Connection == "") != (p.Model == "") || p.Model != "" && !ai.ValidModelID(ai.ModeACP, p.Model) {
			return memory.ErrInput
		}
		for _, u := range p.Feeds {
			if !validFeed(u) {
				return memory.ErrInput
			}
		}
		if p.Enabled && p.Connection != "" {
			if _, err := s.expressionModel(ctx, s.repo.db, p); err != nil {
				return err
			}
		}
		if c.Plan.Feeds == nil {
			c.Plan.Feeds = []string{}
		}
	}
	if err := s.repo.change(ctx, c); err != nil {
		return err
	}
	if c.Action != Seen {
		s.mu.Lock()
		if s.cancel != nil {
			s.cancel()
		}
		s.mu.Unlock()
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	return nil
}

// Overview 读取当前日程、最近投递状态、未读与关注标记，调度不依赖读取。
func (s *Service) Overview(ctx context.Context) (v View, err error) {
	return s.repo.overview(ctx)
}

// overview 只读取本地日程、结果和话题引用。
func (r repository) overview(ctx context.Context) (v View, err error) {
	v.Following = []string{}
	db := r.db
	p, err := settings(ctx, db)
	if err != nil {
		return v, err
	}
	v.Plan = p
	var d delivery
	var day string
	if err = read(ctx, db, &d, "SELECT payload FROM main_bot_daily_deliveries ORDER BY id DESC LIMIT 1"); err != nil {
		return
	}
	if err = db.QueryRowContext(ctx, `SELECT coalesce(max(id),''),coalesce((SELECT seen FROM main_bot_proactive_settings LIMIT 1),0),EXISTS(SELECT 1 FROM main_bot_daily_deliveries d JOIN dialogue_messages m ON m.id=d.message JOIN main_bot_proactive_settings c ON c.id=m.scope WHERE m.sequence>c.seen) FROM main_bot_daily_deliveries`).Scan(&day, &v.Seen, &v.Unread); err != nil {
		return
	}
	v.Last = d.Reason
	if p.Enabled && p.valid() {
		now := p.local(time.Now())
		next := p.due(now)
		if day >= now.Format(time.DateOnly) && d.State != Running || p.quiet(now.Format("15:04")) && now.After(next) && now.Format("15:04") >= p.From && p.From > p.Until {
			next = p.due(now.AddDate(0, 0, 1))
		}
		if next.Before(now) {
			next = now.Add(time.Minute)
			if p.quiet(now.Format("15:04")) {
				v, _ := time.Parse("15:04", p.Until)
				next = time.Date(now.Year(), now.Month(), now.Day(), v.Hour(), v.Minute(), 0, 0, now.Location())
			}
		}
		v.Next = next.UnixMilli()
	}
	if e := allowed(ctx, db); e != nil {
		if e == memory.ErrTemporary {
			v.Next = 0
			v.Last = "临时模式或主会话已停用"
			return v, nil
		}
		return v, e
	}
	rows, e := db.QueryContext(ctx, "SELECT t.id"+sourceSQL+" AND json_extract(f.payload,'$.pinned')=1 AND NOT json_extract(f.payload,'$.closed') ORDER BY f.update_time DESC LIMIT 500")
	if e != nil {
		return v, e
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return
		}
		v.Following = append(v.Following, id)
	}
	return v, rows.Err()
}

// busy 不插入正在生成的回复，等待用户的任务不妨碍日常交流。
func busy(ctx context.Context, tx *sql.Tx) (bool, error) {
	var b bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM tasks WHERE scope=? AND phase IN (?,?,?,?))", dialogue.Main, task.Accepted, task.Planning, task.Running, task.Queued).Scan(&b)
	return b, err
}

// candidates 优先显式关注，自动筛选只用本轮授权之后的安全用户输入。
func candidates(ctx context.Context, tx *sql.Tx, p Plan, now time.Time) ([]candidate, error) {
	rows, err := tx.QueryContext(ctx, "SELECT t.id,t.body,t.create_time,l.fingerprint,coalesce(f.payload,'{}')"+sourceSQL+`AND (t.create_time>=? OR json_extract(f.payload,'$.pinned')=1) ORDER BY coalesce(json_extract(f.payload,'$.pinned'),0) DESC,t.create_time DESC,t.id LIMIT 60`, p.Since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []candidate
	blocked := map[string]bool{}
	var pool []candidate
	for rows.Next() {
		var c candidate
		var raw, registered string
		var at int64
		if err = rows.Scan(&c.id, &c.text, &at, &registered, &raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &c.topic); err != nil {
			return nil, err
		}
		hash, _ := dialogue.Fingerprint(c.text)
		if hash != registered || !extraction.Safe(c.text) || extraction.Temporary(c.text) {
			continue
		}
		c.key = strings.ToLower(strings.Join(strings.Fields(c.text), ""))
		if c.topic.Muted || c.topic.Last > now.AddDate(0, 0, -7).UnixMilli() {
			blocked[c.key] = true
		}
		if c.topic.Closed || c.topic.Count >= 2 {
			continue
		}
		c.text = strings.TrimSpace(c.text)
		c.due, c.future = appointment(c.text, time.UnixMilli(at).In(now.Location()), now)
		if c.future || (c.due && c.topic.Last != 0) || (!c.topic.Pinned && (!c.due && at > now.Add(-12*time.Hour).UnixMilli() || !eligible(c.text, p))) {
			continue
		}
		pool = append(pool, c)
	}
	for _, c := range pool {
		if !blocked[c.key] || c.topic.Pinned && c.topic.Last == 0 {
			list = append(list, c)
		}
	}
	slices.SortStableFunc(list, func(a, b candidate) int {
		if a.due == b.due {
			return 0
		}
		if a.due {
			return -1
		}
		return 1
	})
	return list, rows.Err()
}
