package dialogue

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/feedback"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// stageNotice 使用真实受理写入，允许在事务内推进测试时钟。
func stageNotice(t *testing.T, repo Repository, id string, deadline time.Time) Notice {
	t.Helper()
	n := Notice{Run: id, Session: Main, Plan: 1, Message: Message{ID: id + ":ack", Scope: Main, ReplyTo: id, TaskID: id, Kind: Ack, Text: "本地模板"}, Facts: feedback.Facts{Purpose: feedback.Ack, Preferences: persona.Default()}, Deadline: deadline, Revision: 1}
	err := repo.Write(t.Context(), func(w *Writer) error {
		if err := w.Add(Message{ID: id, Scope: Main, Kind: User, TaskID: id, Text: "帮我整理"}, nil); err != nil {
			return err
		}
		r := task.Record{View: task.View{Scope: Main, ID: id, RunID: id, Phase: task.Running, Revision: 1}}
		if err := w.Save(&r); err != nil {
			return err
		}
		_, err := w.Register(n, "", nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestDeadlineAndPublication 控制写事务时钟，覆盖边界、写入回滚、竞争和重放。
func TestDeadlineAndPublication(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := New(db, nil)
	start := time.Now()
	for i, ms := range []int{799, 800, 801} {
		id := fmt.Sprint(i)
		n := stageNotice(t, repo, id, start.Add(800*time.Millisecond))
		if err = repo.Write(ctx, func(w *Writer) error {
			ok, err := w.BeginCall(n, id)
			if !ok {
				t.Error("未取得首次调用权")
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if err = repo.Write(ctx, func(w *Writer) error {
			ok, err := w.BeginCall(n, id)
			if ok {
				t.Error("重复取得调用权")
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		publish := func(w *Writer) error {
			return w.Publish(n, "合格候选", feedback.Success, start.Add(time.Duration(ms)*time.Millisecond))
		}
		abort := errors.New("注入提交失败")
		if err = repo.Write(ctx, func(w *Writer) error {
			if err := publish(w); err != nil {
				return err
			}
			return abort
		}); !errors.Is(err, abort) {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for range 3 {
			wg.Go(func() {
				if err := repo.Write(ctx, publish); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		page, err := repo.Snapshot(ctx, Main, 0)
		if err != nil {
			t.Fatal(err)
		}
		expected := "本地模板"
		if ms == 799 {
			expected = "合格候选"
		}
		if len(page.Messages) != (i+1)*2 || page.Messages[len(page.Messages)-1].Text != expected || page.Messages[len(page.Messages)-1].Sequence != int64(len(page.Messages)) {
			t.Fatalf("%d ms: %+v", ms, page.Messages)
		}
	}
	n := stageNotice(t, repo, "stop", start.Add(time.Second))
	if err = repo.Write(ctx, func(w *Writer) error {
		r, err := w.Task("stop")
		if err != nil {
			return err
		}
		r.Phase = task.Stopping
		r.StopIntent = true
		return w.Save(&r)
	}); err != nil {
		t.Fatal(err)
	}
	if err = repo.Write(ctx, func(w *Writer) error { return w.Publish(n, "不应展示", feedback.Success, start) }); err != nil {
		t.Fatal(err)
	}
	page, err := repo.Snapshot(ctx, Main, 0)
	if err != nil || len(page.Messages) != 7 {
		t.Fatal(page, err)
	}
}

// TestHealthAndLateUsage 验证失败次数、迟到计量去重、未知费用与暂停跨重启。
func TestHealthAndLateUsage(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	db, err := sqlite.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	repo := New(db, nil)
	v := aiprofile.Frozen{Target: aiprofile.Selection{Provider: ai.ProviderCodex}, View: aiprofile.FeedbackView{Effective: "gpt-5-mini"}}
	for i := range 3 {
		id := fmt.Sprint(i)
		n := stageNotice(t, repo, id, time.Now().Add(time.Minute))
		n.Model = v
		err = repo.Write(ctx, func(w *Writer) error {
			if _, err := w.BeginCall(n, id); err != nil {
				return err
			}
			if err := w.Publish(n, "", feedback.Timeout, time.Now()); err != nil {
				return err
			}
			for range 2 {
				if err := w.RecordCall(feedback.Receipt{ID: id, Outcome: feedback.Timeout, Usage: &ai.Usage{Input: 4, Output: 3}}, v, true); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sqlite.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var failures, total, cost int
	var retry int64
	if err = db.QueryRow("SELECT failures,retry_at FROM feedback_model_health WHERE id=?", v.HealthKey()).Scan(&failures, &retry); err != nil || failures != 3 || retry <= time.Now().UnixMilli() {
		t.Fatal(failures, retry, err)
	}
	if err = db.QueryRow("SELECT sum(input_tokens),count(cost_micro_usd) FROM feedback_model_calls").Scan(&total, &cost); err != nil || total != 12 || cost != 0 {
		t.Fatal(total, cost, err)
	}
}

// TestMilestoneRevision 只合并待发成果，领取后的新事实直接走模板，旧回调与阶段重放不能重复发言。
func TestMilestoneRevision(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := New(db, nil)
	n := stageNotice(t, repo, "task", time.Now().Add(time.Minute))
	n.Message.ID, n.Message.Kind = "first:finding", Finding
	n.Facts.Purpose, n.Facts.Left, n.Facts.Stage = feedback.MilestonePurpose, 2, "检查"
	n.Message.Text = "检查已完成"
	err = repo.Write(ctx, func(w *Writer) error {
		if _, err := w.Register(n, "", nil); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	items, err := repo.Notices(ctx)
	if err != nil || len(items) != 1 || items[0].Revision != 2 {
		t.Fatal(items, err)
	}
	prior := items[0]
	n.Message.ID, n.Facts.Stage, n.Facts.Left = "second:finding", "设计", 1
	err = repo.Write(ctx, func(w *Writer) error {
		if ok, err := w.BeginCall(prior, "first"); !ok || err != nil {
			t.Error("领取旧事实失败")
			return err
		}
		for range 2 {
			pending, err := w.Register(n, "", nil)
			if err != nil {
				return err
			}
			if pending != nil {
				t.Error("重复领取合并事实")
			}
		}
		return w.Publish(prior, "过时结果", feedback.Success, time.Now())
	})
	if err != nil {
		t.Fatal(err)
	}
	page, err := repo.Snapshot(ctx, Main, 0)
	if err != nil || len(page.Messages) != 2 || page.Messages[1].Text != "检查、设计 已完成，结果已保存。还有 1 项待处理。" {
		t.Fatal(page, err)
	}
}

// TestRecheckPreferences 切换语气后只使用最新本地策略，新输入先提交则跳过旧回执。
func TestRecheckPreferences(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := New(db, nil)
	n := stageNotice(t, repo, "original", time.Now().Add(time.Minute))
	err = repo.Write(ctx, func(w *Writer) error {
		r, err := w.Task(n.Message.TaskID)
		if err != nil {
			return err
		}
		r.Request.Text = "帮我分析"
		if err = w.Save(&r); err != nil {
			return err
		}
		p := persona.Default()
		p.Tone = persona.Concise
		if err = w.SetPreferences(Main, p); err != nil {
			return err
		}
		return w.Publish(n, "原来语气", feedback.Success, time.Now())
	})
	if err != nil {
		t.Fatal(err)
	}
	earlier := stageNotice(t, repo, "earlier", time.Now().Add(time.Minute))
	stageNotice(t, repo, "latest", time.Now().Add(time.Minute))
	if err = repo.Write(ctx, func(w *Writer) error { return w.Publish(earlier, "上一条", feedback.Success, time.Now()) }); err != nil {
		t.Fatal(err)
	}
	page, err := repo.Snapshot(ctx, Main, 0)
	if err != nil || len(page.Messages) != 4 || page.Messages[1].Text != "收到，我来处理。" || page.Messages[3].ID != "latest" {
		t.Fatal(page, err)
	}
}
