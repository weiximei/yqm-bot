package memory

import (
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/insights"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// TestWeeklyUsage 验证真实项目发送版本、独立原任务和反馈分母。
func TestWeeklyUsage(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	target, scope := adoptionProject(t, s)
	var entries []Entry
	for _, name := range []string{"金额", "退款"} {
		r, e := s.Change(ctx, "", Change{Title: name, Statement: name + "按分", Scope: scope, RequestID: uuid.NewString(), Action: Create})
		if e != nil {
			t.Fatal(e)
		}
		ent, e := scan(s.repo.db.QueryRowContext(ctx, projection+"WHERE id=?", r.ID))
		if e != nil {
			t.Fatal(e)
		}
		entries = append(entries, ent)
	}
	now := time.Now()
	var ids []string
	for i := range 8 {
		target.Turn = checkTurn(t, s, target, now.UnixMilli(), 0)
		e := storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
			for n, entry := range entries {
				id, e := recordSelection(ctx, tx, target, candidate{Entry: entry, reason: keyword})
				if e != nil {
					return e
				}
				if n == 0 || i < 4 {
					ids = append(ids, id)
				}
			}
			return nil
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	s.repo.confirm(ctx, ids)
	if len(ids) != 12 {
		t.Fatal(ids)
	}
	for i, id := range ids[:4] {
		c := insights.Command{Scope: scope, Action: insights.Rate, Rating: insights.Helpful, ID: id, RequestID: uuid.NewString()}
		if i == 3 {
			c.Rating = insights.Negative
		}
		for range 2 {
			if _, e := s.ChangeInsight(ctx, c); e != nil {
				t.Fatal(e)
			}
		}
		c.RequestID = uuid.NewString()
		if _, e := s.ChangeInsight(ctx, c); !errors.Is(e, ErrConflict) {
			t.Fatal(e)
		}
	}
	q := InsightQuery{Section: GrowthSection, Scope: scope, Week: insights.Week(now)}
	v, e := s.Insights(ctx, q)
	if e != nil || v.Totals.Count != 12 || v.Totals.Rated != 4 || v.Totals.Useful != 3 || v.Totals.Tasks != 8 {
		t.Fatal(v.Totals, e)
	}
	if _, e = s.ChangeInsight(ctx, insights.Command{ID: ids[0], Scope: scope, Action: insights.Clear, Version: 1, RequestID: uuid.NewString()}); e != nil {
		t.Fatal(e)
	}
	v, e = s.Insights(ctx, q)
	if e != nil || v.Totals.Rated != 3 || v.Totals.Useful != 2 {
		t.Fatal(v.Totals, e)
	}
	view, e := s.Insights(ctx, InsightQuery{Kind: AgentSession, Session: target.Session, Turn: target.Turn, Section: UsageSection})
	if e != nil || len(view.Uses) != 1 || view.Uses[0].Revision != 1 {
		t.Fatal(e, view.Uses)
	}
	batch, e := s.Insights(ctx, InsightQuery{Kind: AgentSession, Session: target.Session, Turns: []string{target.Turn, uuid.NewString()}, Section: UsageSection})
	if e != nil || len(batch.Counts) != 1 || batch.Counts[target.Turn] != 1 || len(batch.Uses) != 0 {
		t.Fatal(batch, e)
	}
	a, b := entries[0], entries[1]
	link := insights.Command{Scope: scope, Action: insights.Link, Relation: insights.Exception, Source: b.ID, Target: a.ID, From: 1, To: 1, RequestID: uuid.NewString()}
	if _, e = s.ChangeInsight(ctx, link); e != nil {
		t.Fatal(e)
	}
	link.RequestID = uuid.NewString()
	link.Source, link.Target = a.ID, b.ID
	if _, e = s.ChangeInsight(ctx, link); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	rel := InsightQuery{Scope: scope, Section: RelationSection, Memory: a.ID}
	for i, action := range []Action{Pin, Correct} {
		if _, e = s.Change(ctx, b.ID, Change{RequestID: uuid.NewString(), Action: action, Version: i + 1, Title: b.Title, Statement: "更新退款规则"}); e != nil {
			t.Fatal(e)
		}
		v, e = s.Insights(ctx, rel)
		if e != nil || len(v.Edges) != 1 || v.Edges[0].Stale != (action == Correct) {
			t.Fatal(v.Edges, e)
		}
	}
	edge := v.Edges[0]
	if edge.Statement != "更新退款规则" || len(edge.Previous) != 2 || edge.Previous[1] != b.Statement {
		t.Fatal(edge)
	}
	if _, e = s.ChangeInsight(ctx, insights.Command{ID: edge.ID, Action: insights.Reconfirm, RequestID: uuid.NewString(), Source: b.ID, Target: a.ID, Scope: scope, From: 3, To: 1, Version: edge.Version}); e != nil {
		t.Fatal(e)
	}
	if v, e = s.Insights(ctx, rel); e != nil || len(v.Edges) != 1 || v.Edges[0].Stale {
		t.Fatal(e, v.Edges)
	}
	if _, e = s.Change(ctx, b.ID, Change{RequestID: uuid.NewString(), Action: Forget, Version: 3}); e != nil {
		t.Fatal(e)
	}
	v, e = s.Insights(ctx, rel)
	if e != nil || len(v.Edges) != 0 {
		t.Fatal(e)
	}
	var n int
	if e = s.repo.db.QueryRow("SELECT count(*) FROM memory_usage_feedback f LEFT JOIN memory_usage u ON f.id=u.id WHERE u.id IS NULL").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	if _, e = s.repo.db.Exec("UPDATE agent_sessions SET archived_at=1 WHERE id=?", target.Session); e != nil {
		t.Fatal(e)
	}
	v, e = s.Insights(ctx, q)
	if e != nil || v.Totals.Count != 0 || len(v.Uses) > 0 {
		t.Fatal(e, v.Totals)
	}
}

// TestReviewReminders 在真实反例上验证隐藏、撤销、新证据、并发修订和权限撤回。
func TestReviewReminders(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	target, scope := adoptionProject(t, s)
	learnFixture(t, s, LearningCommand{Scope: scope, Action: SetPlan, Plan: LearningPlan{AutoAdopt: true, Limit: 5, Bytes: 65536}})
	time.Sleep(2 * time.Millisecond)
	for range 2 {
		checkTurn(t, s, target, time.Now().UnixMilli(), 0)
	}
	organizeChecks(t, s, scope)
	checkTurn(t, s, target, time.Now().UnixMilli(), 1)
	organizeChecks(t, s, scope)
	overview := InsightQuery{Scope: scope, Section: OverviewSection}
	v, e := s.Insights(ctx, overview)
	if e != nil || len(v.Items) != 1 {
		t.Fatal(e, v.Items)
	}
	weekly, err := s.Insights(ctx, InsightQuery{Section: GrowthSection, Scope: scope, Week: insights.Week(time.Now())})
	if err != nil || len(weekly.CheckTotals) != 1 || weekly.CheckTotals[0].Total != 3 || weekly.CheckTotals[0].Failed != 1 {
		t.Fatal(err, weekly.CheckTotals)
	}
	item := v.Items[0]
	if item.Kind != insights.Dispute {
		t.Fatal(item)
	}
	if _, e = s.ChangeInsight(ctx, insights.Command{RequestID: uuid.NewString(), Action: insights.Configure, Enabled: true, Scope: scope}); e != nil {
		t.Fatal(e)
	}
	chat := InsightQuery{Session: target.Session, Kind: AgentSession, Section: OverviewSection}
	if v, e = s.Insights(ctx, chat); e != nil || len(v.Items) != 1 {
		t.Fatal(e, v.Items)
	}
	c := insights.Command{Scope: scope, Action: insights.Dismiss, ID: item.ID, Evidence: item.Evidence}
	var wg sync.WaitGroup
	out := make(chan error, 2)
	for range 2 {
		wg.Go(func() { cmd := c; cmd.RequestID = uuid.NewString(); _, err := s.ChangeInsight(ctx, cmd); out <- err })
	}
	wg.Wait()
	a, b := <-out, <-out
	if (a == nil) == (b == nil) {
		t.Fatal(a, b)
	}
	if v, e = s.Insights(ctx, chat); e != nil || len(v.Items) != 0 {
		t.Fatal(e, v.Items)
	}
	checkTurn(t, s, target, time.Now().UnixMilli(), 1)
	organizeChecks(t, s, scope)
	if v, e = s.Insights(ctx, chat); e != nil || len(v.Items) != 1 || v.Items[0].Evidence == c.Evidence {
		t.Fatal(e, v.Items)
	}
	c.RequestID = uuid.NewString()
	c.Version = 1
	if _, e = s.ChangeInsight(ctx, c); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if _, e = s.Change(ctx, "", Change{RequestID: uuid.NewString(), Action: Configure, Version: 1, Policy: Policy{Temporary: true}}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Insights(ctx, overview); !errors.Is(e, ErrTemporary) {
		t.Fatal(e)
	}
}

// TestPeriodBoundaries 使用跨年 ISO 周和自然日截止验证。
func TestPeriodBoundaries(t *testing.T) {
	for _, day := range []time.Time{time.Date(2025, 12, 31, 23, 1, 0, 0, time.Local), time.Date(2021, 1, 1, 0, 0, 0, 0, time.Local)} {
		start, ok := insights.Monday(insights.Week(day))
		if !ok || start.After(day) || start.Weekday() != time.Monday || !start.AddDate(0, 0, 7).After(day) {
			t.Fatal(start, day)
		}
	}
	if _, ok := insights.Monday("2021-W53"); ok {
		t.Fatal("非法周")
	}
}
