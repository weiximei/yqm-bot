package orchestration

import (
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/feedback"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// TestRecoverExpression 领取后模拟进程退出，过期回执作废，有效回执只补模板，未知计量不重试。
func TestRecoverExpression(t *testing.T) {
	for _, expired := range []bool{true, false} {
		ctx := t.Context()
		root := t.TempDir()
		db, err := sqlite.Open(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		repo := dialogue.New(db, nil)
		r := task.Record{View: task.View{Scope: dialogue.Main, ID: "request", RunID: "run", Phase: task.Running, Revision: 1}}
		n := dialogue.Notice{Run: r.RunID, Plan: 1, Revision: 1, Message: dialogue.Message{Scope: r.Scope, ID: "request:ack", Kind: dialogue.Ack, TaskID: r.ID, ReplyTo: r.ID, Text: "收到。"}, Deadline: time.Now().Add(time.Minute), Facts: feedback.Facts{Purpose: feedback.Ack, Preferences: persona.Default()}}
		err = repo.Write(ctx, func(w *dialogue.Writer) error {
			if err := w.Add(dialogue.Message{ID: r.ID, Scope: r.Scope, Kind: dialogue.User, TaskID: r.ID, Text: "帮我整理"}, nil); err != nil {
				return err
			}
			if err := w.Save(&r); err != nil {
				return err
			}
			if _, err := w.Register(n, "", nil); err != nil {
				return err
			}
			ok, err := w.BeginCall(n, "unknown")
			if !ok {
				t.Error("领取失败")
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if expired {
			if _, err = db.Exec(`UPDATE dialogue_feedback SET payload=json_set(payload,'$.Deadline','2000-01-01T00:00:00Z'), deadline=0`); err != nil {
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
		s := Service{ctx: ctx, Repo: dialogue.New(db, nil)}
		for range 2 {
			if err = s.recoverFeedback(); err != nil {
				t.Fatal(err)
			}
		}
		page, err := s.Repo.Snapshot(ctx, r.Scope, 0)
		if err != nil || expired && len(page.Messages) != 1 || !expired && (len(page.Messages) != 2 || page.Messages[1].Text != n.Message.Text) {
			t.Fatal(page, err)
		}
		var count int
		if err = db.QueryRow("SELECT count(*) FROM feedback_model_calls WHERE outcome=? AND cost_micro_usd IS NULL", feedback.Unknown).Scan(&count); err != nil || count != 1 {
			t.Fatal(count, err)
		}
		if err = db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
