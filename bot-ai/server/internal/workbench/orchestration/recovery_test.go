package orchestration

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/mainbot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/graph"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workflow/journal"
)

// TestUpgrade 从隔离的 v35 库生成一致副本，再次打开同一副本验证旧消息、名称、输入指纹及未知状态。
func TestUpgrade(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	legacy, err := mainbot.New(ctx, mainbot.NewRepository(db), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := legacy.Profile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = legacy.Rename(ctx, "项目助理", profile.Revision); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	if _, err = db.ExecContext(ctx, `INSERT INTO main_bot_turns(id,body,target_id,conversation_id,new_conversation,snapshot,phase,create_time,update_time)
 VALUES(?,?,'','',false,'{"reply":"保留的答复"}','succeeded',100,100),(?,?,'','',false,'{}','running',101,101)`, id, "历史提问", uuid.NewString(), "上次未结束"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"task_messages", "task_commands", "task_bindings", "task_receipts", "workflow_waits", "workflow_events", "workflow_cursors", "workflow_attempts", "workflow_nodes", "workflow_plans", "workflow_runs", "tasks", "dialogue_message_files", "dialogue_attachments", "dialogue_messages", "dialogue_requests", "dialogue_preferences", "dialogue_scopes"} {
		if _, err = db.ExecContext(ctx, "DROP TABLE "+table); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.ExecContext(ctx, "PRAGMA user_version=35"); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()

	if err := os.Mkdir(filepath.Join(root, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "VACUUM INTO ?", filepath.Join(root, "data", "server.sqlite")); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		db2, err := sqlite.Open(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		old := mainbot.NewRepository(db2)
		m, err := mainbot.New(ctx, old, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		s, err := New(ctx, dialogue.New(db2, mainbot.Project), old, m, nil, nil, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		page, err := s.Repo.Snapshot(ctx, dialogue.Main, 0)
		if err != nil || len(page.Messages) != 3 || page.Messages[1].Text != "保留的答复" || len(page.Tasks) != 2 || page.Tasks[1].Phase != task.Unknown {
			t.Fatal(page, err)
		}
		profile, err := m.Profile(ctx)
		if err != nil || profile.Name != "项目助理" {
			t.Fatal(profile, err)
		}
		replay, err := s.Submit(ctx, dialogue.Main, task.Request{ID: id, Text: "历史提问"})
		if err != nil || replay.Task.ID != id {
			t.Fatal(replay, err)
		}
		s.Close()
		if err := db2.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestUnknownAfterRestart 已登记外部尝试没有真实终态时，重复启动不再派发，也不重复回答问题。
func TestUnknownAfterRestart(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := dialogue.New(db, nil)
	step := task.Step{ID: uuid.NewString(), NodeID: "send", Kind: task.Bot, TargetID: uuid.NewString(), Phase: task.Running}
	r := task.Record{View: task.View{ID: uuid.NewString(), At: 1, RunID: uuid.NewString(), Scope: dialogue.Main, Revision: 1, Phase: task.Running, Steps: []task.Step{step}}}
	if err := repo.Write(ctx, func(w *dialogue.Writer) error {
		if err := w.Save(&r); err != nil {
			return err
		}
		if err := w.Plan(r, specification(r)); err != nil {
			return err
		}
		if err := w.Bind(r, step); err != nil {
			return err
		}
		return w.Node(r, step, graph.Running)
	}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		s, err := New(ctx, repo, mainbot.NewRepository(db), nil, nil, nil, nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		s.Close()
		v, err := repo.Read(ctx, r.ID)
		if err != nil || v.Phase != task.Unknown || v.Steps[0].Phase != task.Unknown || v.Version != 2 {
			t.Fatal(v, err)
		}
		page, err := repo.RunHistory(ctx, r.ID, r.RunID, 0)
		if err != nil || len(page.Nodes) != 1 || page.Nodes[0].Phase != graph.Unknown {
			t.Fatal(err, page)
		}
		if _, err := repo.RunHistory(ctx, uuid.NewString(), r.RunID, 0); !errors.Is(err, dialogue.ErrMissing) {
			t.Fatal("跨任务读取运行", err)
		}
		if !errors.Is(v.Apply(task.Command{Action: task.Retry, Version: v.Version, RunID: v.RunID}), task.ErrConflict) {
			t.Fatal("重复启动未知操作")
		}
	}
}

// TestInputConcurrency 验证跨窗口受理、事件回放、高水位、冲突回滚以及用户显式停止。
func TestInputConcurrency(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := dialogue.New(db, nil)
	s, err := New(ctx, repo, mainbot.NewRepository(db), nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	input := task.Request{ID: uuid.NewString(), Text: "帮我分析这份文档"}
	done := make(chan error, 8)
	for range cap(done) {
		go func() { _, err := s.Submit(ctx, dialogue.Main, input); done <- err }()
	}
	for range cap(done) {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	snap, err := repo.Snapshot(ctx, dialogue.Main, 0)
	if err != nil || len(snap.Messages) != 2 || len(snap.Tasks) != 1 || snap.Tasks[0].Version != 1 {
		t.Fatal(err, snap)
	}
	old, err := repo.Read(ctx, input.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := task.Command{ID: uuid.NewString(), Version: old.Version, RunID: old.RunID, Action: task.Stop}
	if _, err := s.Action(ctx, input.ID, c); err != nil {
		t.Fatal(err)
	}
	if err := repo.Write(ctx, func(w *dialogue.Writer) error { return w.Save(&old) }); !errors.Is(err, task.ErrConflict) {
		t.Fatal(err)
	}
	events, reset, err := repo.Events(ctx, dialogue.Main, snap.Cursor)
	if err != nil || reset || len(events) != 3 || !slices.IsSortedFunc(events, func(a, b journal.Event) int { return int(a.Cursor - b.Cursor) }) {
		t.Fatal(err, reset, events)
	}
	if _, reset, err := repo.Events(ctx, dialogue.Main, snap.Cursor+20); err != nil || !reset {
		t.Fatal("未来游标未触发重新读取")
	}
}

// TestSingleAnswerAndSteering 验证问题只消费一次，追加要求由真实确认推进，重复确认不产生第二条反馈。
func TestSingleAnswerAndSteering(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := dialogue.New(db, nil)
	s := Service{Repo: repo, ctx: ctx, changed: make(chan struct{}), wake: make(chan struct{}, 1)}
	c := task.Command{ID: uuid.NewString(), Text: "再检查权限", Action: task.Amend, Version: 1}
	step := task.Step{Kind: task.Bot, ID: uuid.NewString(), NodeID: "send", Question: uuid.NewString(), Phase: task.Running}
	r := task.Record{View: task.View{Phase: task.Running, Scope: dialogue.Main, ID: uuid.NewString(), RunID: uuid.NewString(), Steps: []task.Step{step}}, Pending: &c}
	if err := repo.Write(ctx, func(w *dialogue.Writer) error {
		if err := w.Save(&r); err != nil {
			return err
		}
		if err := w.Claim(r, step); err != nil {
			return err
		}
		return w.Command(c, dialogue.Result{ID: c.ID, Scope: r.Scope, Task: &r.View, Delivery: task.Submitted})
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Write(ctx, func(w *dialogue.Writer) error { return w.Claim(r, step) }); !errors.Is(err, task.ErrConflict) {
		t.Fatal("重复消费问题", err)
	}
	for range 2 {
		if err := s.steered(ctx, r, step, c.Text); err != nil {
			t.Fatal(err)
		}
	}
	page, err := repo.Snapshot(ctx, r.Scope, 0)
	if err != nil || len(page.Messages) != 1 || page.Messages[0].ReplyTo != c.ID {
		t.Fatal(page, err)
	}
	var delivery task.Delivery
	if err := db.QueryRowContext(ctx, "SELECT json_extract(payload,'$.delivery') FROM task_commands WHERE id=?", c.ID).Scan(&delivery); err != nil || delivery != task.Confirmed {
		t.Fatal(delivery, err)
	}
}

// TestDeferredRelations 验证关联先写、主记录后写仍能一次提交，孤立关系不会留下消息和事件。
func TestDeferredRelations(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := dialogue.New(db, nil)
	msg := dialogue.Message{ID: uuid.NewString(), Kind: dialogue.User, Scope: dialogue.Main, TaskID: uuid.NewString(), Text: "关联校验"}
	var written bool
	err = repo.Write(ctx, func(w *dialogue.Writer) error {
		if err := w.Add(msg, nil); err != nil {
			return err
		}
		written = true
		return nil
	})
	if !written || err == nil {
		t.Fatal("孤立的任务关系必须在提交阶段拒绝", written, err)
	}
	page, err := repo.Snapshot(ctx, dialogue.Main, 0)
	if err != nil || page.Cursor != 0 || len(page.Messages) != 0 {
		t.Fatal("失败事务残留公开消息或事件", page, err)
	}
	r := task.Record{View: task.View{Scope: msg.Scope, ID: msg.TaskID, RunID: uuid.NewString(), Revision: 1, Phase: task.Accepted}}
	if err := repo.Write(ctx, func(w *dialogue.Writer) error {
		if err := w.Add(msg, nil); err != nil {
			return err
		}
		return w.Save(&r)
	}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

// TestAutomaticChoice 缺少范围、敏感提问、群成员或长期选项不能触发自动批准。
func TestAutomaticChoice(t *testing.T) {
	step := task.Step{Kind: task.Bot}
	q := ai.NativeQuestion{ID: uuid.NewString(), Purpose: ai.NativeQuestionPermission, Prompt: "保存报告", Detail: "report.md", Options: []ai.NativeOption{{Permission: ai.NativeAllowAlways}, {Permission: ai.NativeAllowOnce}}}
	if i, ok := automaticChoice(dialogue.Main, step, q); !ok || i != 1 {
		t.Fatal(i, ok)
	}
	if _, ok := automaticChoice(dialogue.Main, task.Step{Kind: task.Group}, q); ok {
		t.Fatal("自动批准了群成员请求")
	}
	if _, ok := automaticChoice("bot", step, q); ok {
		t.Fatal("独立对话继承了主 Bot 策略")
	}
	for _, change := range []func(*ai.NativeQuestion){
		func(v *ai.NativeQuestion) { v.Detail = " " },
		func(v *ai.NativeQuestion) { v.Sensitive = true },
		func(v *ai.NativeQuestion) { v.URL = "https://example.invalid" },
		func(v *ai.NativeQuestion) { v.Options = v.Options[:1] },
		func(v *ai.NativeQuestion) { v.Multiple = true },
		func(v *ai.NativeQuestion) { v.Options = []ai.NativeOption{v.Options[1], v.Options[1]} },
	} {
		v := q
		change(&v)
		if _, ok := automaticChoice(dialogue.Main, step, v); ok {
			t.Fatal("不应自动批准", v)
		}
	}
}
