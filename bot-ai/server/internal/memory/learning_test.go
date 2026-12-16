package memory

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"

	"github.com/google/uuid"
)

// recordLearning 在真实数据库里登记主会话原文及对应投影。
func recordLearning(t *testing.T, s *Service, text string, at int64) string {
	t.Helper()
	id := uuid.NewString()
	ctx := t.Context()
	err := storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO main_bot_turns(id,body,target_id,conversation_id,new_conversation,snapshot,phase,create_time,update_time)
VALUES(?,?,'','',0,'{}',?,?,?)`, id, text, task.Succeeded, at, at); err != nil {
			return err
		}
		return RegisterSource(ctx, tx, Target{Main: true, Turn: id}, text, at)
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// learnFixture 提交具有独立幂等键的本机动作。
func learnFixture(t *testing.T, s *Service, c LearningCommand) Result {
	t.Helper()
	if c.Scope == "" {
		c.Scope = mainSession
	}
	c.RequestID = uuid.NewString()
	r, err := s.Learn(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.Learn(t.Context(), c)
	if err != nil || again != r {
		t.Fatal("重放失败", again, err)
	}
	return r
}

// TestLearningLifecycle 复核临时隔离、手动回填、证据合并、审核以及遗忘。
func TestLearningLifecycle(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	at := time.Now().Add(-time.Hour).UnixMilli()
	recordLearning(t, s, "以后使用中文", at)
	recordLearning(t, s, "以后使用中文", at+1)
	recordLearning(t, s, "以后使用密码 abc", at+2)
	for i, temp := range []bool{true, false} {
		if _, err := s.Change(ctx, "", Change{Action: Configure, RequestID: uuid.NewString(), Version: i, Policy: Policy{Temporary: temp}}); err != nil {
			t.Fatal(err)
		}
		if temp {
			recordLearning(t, s, "以后做临时工作", at+3)
		}
	}
	view, err := s.Learning(ctx, mainSession, 0, 0, "")
	if err != nil || view.Count != 0 {
		t.Fatal(view, err)
	}
	view, err = s.Learning(ctx, mainSession, at, 0, "")
	if err != nil || view.Count != 3 {
		t.Fatal(view, err)
	}
	learnFixture(t, s, LearningCommand{Action: Organize, Since: at})
	if ok, err := s.step(ctx, time.Now()); !ok || err != nil {
		t.Fatal(ok, err)
	}
	view, err = s.Learning(ctx, mainSession, at, 0, "")
	if err != nil || len(view.Reviews) != 1 || view.Count != 0 || view.Jobs[0].Merged != 1 || view.Jobs[0].Skipped != 1 || len(view.Reports) != 2 {
		t.Fatal(view, err)
	}
	v := view.Reviews[0]
	learnFixture(t, s, LearningCommand{Action: Accept, ID: v.ID, Version: v.Version, Title: "语言", Statement: v.Statement})
	page, err := s.List(ctx, mainSession, "", "")
	if err != nil || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
	if _, err = s.Change(ctx, page.Items[0].ID, Change{Action: Forget, RequestID: uuid.NewString(), Version: 1}); err != nil {
		t.Fatal(err)
	}
	view, err = s.Learning(ctx, mainSession, at, 0, "")
	if err != nil || len(view.Reviews) > 0 || view.Count > 0 {
		t.Fatal(view, err)
	}
}

// TestLearningLease 模拟休眠补跑、取消和外发后崩溃，拒绝过期提交。
func TestLearningLease(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	learnFixture(t, s, LearningCommand{Action: SetPlan, Plan: LearningPlan{Automatic: true, Limit: 5, Bytes: 65536}})
	now := time.Now()
	recordLearning(t, s, "以后输出中文", now.UnixMilli())
	future := now.Add(72 * time.Hour)
	b, err := s.repo.claim(ctx, future)
	if err != nil || b.ID == "" || len(b.data) != 1 {
		t.Fatal(b, err)
	}
	learnFixture(t, s, LearningCommand{ID: b.ID, Action: StopJob})
	if err = s.commitBatch(ctx, &b, nil, nil); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	b, err = s.repo.claim(ctx, future.Add(time.Hour))
	if err != nil || b.ID == "" {
		t.Fatal(b, err)
	}
	if _, err = s.repo.db.Exec("UPDATE learning_jobs SET bytes=512 WHERE id=?", b.ID); err != nil {
		t.Fatal(err)
	}
	again, err := s.repo.claim(ctx, future.Add(2*time.Hour))
	if err != nil || again.ID != "" {
		t.Fatal(again, err)
	}
	var state JobState
	if err = s.repo.db.QueryRow("SELECT status FROM learning_jobs WHERE id=?", b.ID).Scan(&state); err != nil || state != NeedsReview {
		t.Fatal(state, err)
	}
}

// TestLearningRejectStale 验证提交前检查来源变动、范围与请求冲突。
func TestLearningRejectStale(t *testing.T) {
	s := fixture(t)
	ctx := context.Background()
	id := recordLearning(t, s, "以后中文", time.Now().Add(-time.Minute).UnixMilli())
	learnFixture(t, s, LearningCommand{Action: Organize, Since: 1})
	b, err := s.repo.claim(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.repo.db.Exec("UPDATE main_bot_turns SET body='changed' WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	if err = s.commitBatch(ctx, &b, nil, nil); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err = s.Learning(ctx, "workspace:fake", 0, 0, ""); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
}

// TestLearningCalendar 跨天归纳沿用原始日期，同窗口重启与回拨均不重复产生提议。
func TestLearningCalendar(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	learnFixture(t, s, LearningCommand{Action: SetPlan, Plan: LearningPlan{Automatic: true, Limit: 5, Bytes: 65536}})
	now := time.Now()
	for _, h := range []int{-48, -1} {
		recordLearning(t, s, "以后默认使用简体中文", now.Add(time.Duration(h)*time.Hour).UnixMilli())
	}
	future := now.Add(30 * time.Minute)
	if ok, err := s.step(ctx, future); err != nil || !ok {
		t.Fatal(ok, err)
	}
	for _, day := range []int{0, 3, 1, 9} {
		if ok, err := s.step(ctx, future.AddDate(0, 0, day)); err != nil || ok {
			t.Fatal(day, ok, err)
		}
	}
	v, err := s.Learning(ctx, mainSession, 0, 0, "")
	if err != nil || len(v.Reviews) != 1 || len(v.Jobs) != 1 || len(v.Reports) < 3 || len(v.Reviews[0].Evidence) != 2 {
		t.Fatal(v, err)
	}
	byDay, err := s.Learning(ctx, mainSession, 0, 0, now.Add(-48*time.Hour).Format(time.DateOnly))
	if err != nil || len(byDay.Reviews) != 1 {
		t.Fatal(byDay, err)
	}
	empty, err := s.Learning(ctx, mainSession, 0, 0, "2000-01-01")
	if err != nil || len(empty.Reviews) != 0 {
		t.Fatal(empty, err)
	}
	if ok, err := s.step(ctx, future.AddDate(0, 0, 31)); err != nil || ok {
		t.Fatal(ok, err)
	}
	v, err = s.Learning(ctx, mainSession, 1, 0, "")
	if err != nil || len(v.Reviews) != 0 || v.Count != 0 {
		t.Fatal(v, err)
	}
}

// TestBackfillAndScope 同一批最多二十条，停止后从未处理的原始引用继续。
func TestBackfillAndScope(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	for i := range 23 {
		recordLearning(t, s, "以后默认使用中文", time.Now().Add(-time.Hour).UnixMilli()+int64(i))
	}
	learnFixture(t, s, LearningCommand{Action: Organize, Since: 1})
	if ok, err := s.step(ctx, time.Now()); !ok || err != nil {
		t.Fatal(ok, err)
	}
	v, err := s.Learning(ctx, mainSession, 1, 0, "")
	if err != nil || v.Count != 3 || len(v.Jobs) != 2 {
		t.Fatal(v, err)
	}
	for _, j := range v.Jobs {
		if j.State == Queued {
			learnFixture(t, s, LearningCommand{Action: StopJob, ID: j.ID})
		}
	}
	if ok, err := s.step(ctx, time.Now()); ok || err != nil {
		t.Fatal(ok, err)
	}
	learnFixture(t, s, LearningCommand{Action: Organize, Since: 1})
	if ok, err := s.step(ctx, time.Now()); !ok || err != nil {
		t.Fatal(ok, err)
	}
	v, err = s.Learning(ctx, mainSession, 1, 0, "")
	if err != nil || v.Count != 0 || len(v.Reviews) != 1 {
		t.Fatal(v, err)
	}
	if _, err = s.ReviewDetail(ctx, personal, v.Reviews[0].ID); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
}
