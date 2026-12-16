package orchestration

import (
	"database/sql"
	"testing"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// TestDailyReplySeparatesWaitingTask 验证对每日话题说继续只创建一轮真实聊天，不改变等待中的任务。
func TestDailyReplySeparatesWaitingTask(t *testing.T) {
	ctx := t.Context()
	db, e := sqlite.Open(ctx, t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	repo := dialogue.New(db, nil)
	// 此处仅验证受理事务。规划器的真实运行由浏览器套件覆盖。
	svc := Service{Repo: repo, ctx: ctx, changed: make(chan struct{}), wake: make(chan struct{}, 1)}
	waiting := task.Record{View: task.View{Scope: dialogue.Main, ID: uuid.NewString(), RunID: uuid.NewString(), Phase: task.Waiting, Reason: task.Material}}
	if e = repo.Write(ctx, func(w *dialogue.Writer) error { return w.Save(&waiting) }); e != nil {
		t.Fatal(e)
	}
	const id = "daily:2026-12-16"
	e = storage.Write(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "INSERT INTO main_bot_daily_deliveries(id,payload,message,create_time,update_time) VALUES('2026-12-16','{}',?,1,1)", id); err != nil {
			return err
		}
		return dialogue.PublishDaily(ctx, tx, id, "还需要继续讨论预算吗？", dialogue.DailyNote{Why: "回访"})
	})
	if e != nil {
		t.Fatal(e)
	}
	req := task.Request{ID: uuid.NewString(), Text: "继续", ProactiveID: id}
	for range 2 {
		r, e := svc.Submit(ctx, dialogue.Main, req)
		if e != nil || r.Task == nil || r.Task.ID != req.ID {
			t.Fatal(r, e)
		}
	}
	old, e := repo.Read(ctx, waiting.ID)
	if e != nil || old.Phase != task.Waiting || old.Version != waiting.Version || old.RunID != waiting.RunID {
		t.Fatal(old, e)
	}
	req.ProactiveID = "daily:2026-12-17"
	if _, e = svc.Submit(ctx, dialogue.Main, req); e == nil {
		t.Fatal("冲突引用被接受")
	}
	req.ID = uuid.NewString()
	if _, e = svc.Submit(ctx, dialogue.Main, req); e == nil {
		t.Fatal("未知消息被接受")
	}
}
