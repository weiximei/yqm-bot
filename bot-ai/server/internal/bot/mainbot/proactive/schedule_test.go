package proactive

import (
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// newDaily 用真实隔离库预置全天开放的日程。
func newDaily(t *testing.T) *Service {
	t.Helper()
	db, e := sqlite.Open(t.Context(), t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	s := New(db, nil)
	v, e := s.Overview(t.Context())
	if e != nil || v.Plan.Enabled {
		t.Fatal(e, v)
	}
	p := v.Plan
	p.Enabled = true
	p.At = "00:00"
	p.From = p.Until
	c := Command{Action: Configure, Plan: p, RequestID: uuid.NewString()}
	for range 2 {
		if e = s.Change(t.Context(), c); e != nil {
			t.Fatal(e)
		}
	}
	c.Plan.Enabled = false
	if e = s.Change(t.Context(), c); !errors.Is(e, memory.ErrConflict) {
		t.Fatal(e)
	}
	return s
}

// TestDailyAtomic 重领租约、并发提交和重启均只生成一条消息，且无虚构任务。
func TestDailyAtomic(t *testing.T) {
	s := newDaily(t)
	ctx := t.Context()
	now := time.Now().AddDate(0, 0, 1).Truncate(24 * time.Hour).Add(4 * time.Hour)
	old, ok, e := s.repo.claim(ctx, now)
	if !ok || e != nil {
		t.Fatal(ok, e)
	}
	if _, ok, e = s.repo.claim(ctx, now); ok || e != nil {
		t.Fatal(ok, e)
	}
	now = now.Add(3 * time.Minute)
	j, ok, e := s.repo.claim(ctx, now)
	if !ok || e != nil {
		t.Fatal(ok, e)
	}
	body, note := j.localText(now)
	if body == "" {
		t.Fatal("每日模式无内容")
	}
	if e = s.repo.finish(ctx, old, body, note, now); !errors.Is(e, memory.ErrConflict) {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	ch := make(chan error, 2)
	for range 2 {
		wg.Go(func() { ch <- s.repo.finish(ctx, j, body, note, now) })
	}
	wg.Wait()
	a, b := <-ch, <-ch
	if (a == nil) == (b == nil) {
		t.Fatal(a, b)
	}
	db := s.repo.db
	repo := dialogue.New(db, nil)
	page, e := repo.Snapshot(ctx, dialogue.Main, 0)
	if e != nil || len(page.Messages) != 1 || len(page.Tasks) != 0 || page.Messages[0].Proactive == nil {
		t.Fatal(page, e)
	}
	id := page.Messages[0].ID
	if text, e := repo.DailyContext(ctx, id); e != nil || text != body {
		t.Fatal(e, text)
	}
	v, e := s.Overview(ctx)
	if e != nil || !v.Unread {
		t.Fatal(e, v)
	}
	if e = s.Change(ctx, Command{Action: Seen, ID: id, RequestID: uuid.NewString()}); e != nil {
		t.Fatal(e)
	}
	v, e = s.Overview(ctx)
	if e != nil || v.Unread {
		t.Fatal(e, v)
	}
	if _, ok, e = New(db, nil).repo.claim(ctx, now.Add(time.Hour)); e != nil || ok {
		t.Fatal(e, ok)
	}
	now = now.AddDate(0, 0, 3)
	j, ok, e = s.repo.claim(ctx, now)
	if !ok || e != nil {
		t.Fatal(ok, e)
	}
	if e = s.Change(ctx, Command{Action: Pause, RequestID: uuid.NewString()}); e != nil {
		t.Fatal(e)
	}
	if e = s.repo.finish(ctx, j, body, note, now); !errors.Is(e, memory.ErrConflict) {
		t.Fatal(e)
	}
}

// TestDailyTopic 显式关注、临时隔离和解决后旧租约的边界。
func TestDailyTopic(t *testing.T) {
	ctx := t.Context()
	s := newDaily(t)
	id := uuid.NewString()
	text := "如何比较两种开发工具？"
	e := storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO main_bot_turns(id,body,target_id,conversation_id,snapshot,phase,create_time,update_time) VALUES(?,?,'','','{}',?,1,1)`, id, text, task.Succeeded); err != nil {
			return err
		}
		return memory.RegisterSource(ctx, tx, memory.Target{Turn: id, Main: true}, text, 1)
	})
	if e != nil {
		t.Fatal(e)
	}
	act := func(a Action) error { return s.Change(ctx, Command{RequestID: uuid.NewString(), Action: a, ID: id}) }
	if e = act(Follow); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	j, ok, e := s.repo.claim(ctx, now)
	if !ok || e != nil {
		t.Fatal(ok, e)
	}
	body, note := j.localText(now)
	if note.Source != id || !strings.Contains(body, text) {
		t.Fatal(body, note)
	}
	if e = act(Resolve); e != nil {
		t.Fatal(e)
	}
	if e = s.repo.finish(ctx, j, body, note, now); !errors.Is(e, memory.ErrConflict) {
		t.Fatal(e)
	}
	if _, e = s.repo.db.Exec(`INSERT INTO memory_policies(id,payload,create_time,update_time) VALUES('user:local','{"temporary":true}',1,1)`); e != nil {
		t.Fatal(e)
	}
	if e = act(Follow); !errors.Is(e, memory.ErrTemporary) {
		t.Fatal(e)
	}
}

// TestFeeds 仅解析受限公开资料，未来和失效内容不入选。
func TestFeeds(t *testing.T) {
	for _, u := range []string{"http://feed.test", "https://127.0.0.1", "https://user:pass@feed.test", "https://feed.test/?token=abc"} {
		if validFeed(u) {
			t.Fatal(u)
		}
	}
	now := time.Now()
	for _, feed := range []string{`<rss><channel><item><title>版本</title><link>https://feed.test/1</link><pubDate>` + now.Format(time.RFC1123Z) + `</pubDate></item></channel></rss>`, `<feed><entry><title>版本</title><link href="https://feed.test/1"/><updated>` + now.Format(time.RFC3339) + `</updated></entry></feed>`} {
		v, _, ok := parseFeed([]byte(feed), "https://feed.test/rss", now)
		if !ok || v.Link != "https://feed.test/1" {
			t.Fatal(v, ok)
		}
		if _, _, ok = parseFeed([]byte(feed), "https://feed.test/rss", now.AddDate(0, 0, 16)); ok {
			t.Fatal("过期")
		}
	}
}

// TestQuiet 跨午夜免打扰，独立于表达频率。
func TestQuiet(t *testing.T) {
	p := Plan{At: "01:00", From: "22:00", Until: "08:00", Zone: "Local", Mode: Updates}
	if !p.valid() || !p.quiet("22:00") || p.quiet("08:00") || p.due(time.Now()).Hour() != 8 {
		t.Fatal(p)
	}
	if body, _ := (job{p: p}).localText(time.Now()); body != "" {
		t.Fatal(body)
	}
}

// TestFollowDate 明确回访按日历跨年，提前和逾期均不冒充当日提醒。
func TestFollowDate(t *testing.T) {
	at := time.Date(2026, 12, 31, 23, 55, 0, 0, time.Local)
	for _, text := range []string{"后天提醒我对比成本", "2天后提醒我对比成本", "2027-01-02回访开发进度"} {
		for i := range 4 {
			due, _ := appointment(text, at, at.AddDate(0, 0, i))
			if due != (i == 2) {
				t.Fatal(text, i, due)
			}
		}
	}
	j := job{p: Plan{Mode: Updates}, choice: candidate{id: "a", text: "上次的选型", topic: topic{Pinned: true}}}
	if body, _ := j.localText(at); body != "" {
		t.Fatal("无进展不应重复推送")
	}
	j.choice.due = true
	if body, _ := j.localText(at); body == "" {
		t.Fatal("明确约定缺失")
	}
}

// TestResearch 校验订阅改标题和相同版本的去重，以及有依据的本地选题。
func TestResearch(t *testing.T) {
	now := time.Now()
	source := "https://updates.example.org/feed"
	a := entry{Title: "Codex v2.6.0", Summary: "单轮费用说明", Link: source + "/1"}
	b := entry{Title: "Codex 2.6.0 发布公告", Link: source + "/2"}
	if evidenceKey(a, source, now) != evidenceKey(b, source, now.Add(time.Hour)) {
		t.Fatal("重复版本")
	}
	j := job{p: Plan{Research: true}, choice: candidate{text: "想比较 Codex 和其他工具的成本"}}
	if v, matched := research(j, a); !matched || !strings.Contains(v, "单轮") || !strings.Contains(v, "验收") {
		t.Fatal(v, matched)
	}
	j.p.Research = false
	if v, matched := research(j, a); matched || v != "" {
		t.Fatal(v, matched)
	}
}
