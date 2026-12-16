package memory

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"

	"github.com/google/uuid"
)

// fixture 创建隔离的本地资料，不读取真实用户库。
func fixture(t *testing.T) *Service {
	t.Helper()
	root := t.TempDir()
	db, err := sqlite.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return New(db, root, nil)
}

// TestReplayAndForget 覆盖并发纠正、请求重放及发送中遗忘的迟到确认。
func TestReplayAndForget(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	c := Change{RequestID: uuid.NewString(), Scope: personal, Action: Create, Title: "订单", Statement: "金额使用分"}
	first, err := s.Change(ctx, "", c)
	if err != nil {
		t.Fatal(err)
	}
	if replay, err := s.Change(ctx, "", c); err != nil || replay != first {
		t.Fatal(replay, err)
	}
	changed := c
	changed.Statement = "冲突"
	if _, err = s.Change(ctx, "", changed); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, value := range []string{"金额使用元", "金额使用厘"} {
		wg.Go(func() {
			_, err := s.Change(ctx, first.ID, Change{Action: Correct, RequestID: uuid.NewString(), Version: 1, Title: c.Title, Statement: value})
			results <- err
		})
	}
	wg.Wait()
	a, b := <-results, <-results
	if !(a == nil && errors.Is(b, ErrConflict) || b == nil && errors.Is(a, ErrConflict)) {
		t.Fatal(a, b)
	}
	history, err := s.History(ctx, first.ID)
	if err != nil || len(history.Versions) != 2 || history.Versions[1].Statement != c.Statement {
		t.Fatal(history, err)
	}
	call, in := prepare(t, s, "订单")
	out, confirm := ai.ApplyReference(call, in)
	if len(out) != 2 || !strings.Contains(out[0].Body, history.Versions[0].Statement) {
		t.Fatal(out)
	}
	forget := Change{RequestID: uuid.NewString(), Action: Forget, Version: 2}
	if _, err = s.Change(ctx, first.ID, forget); err != nil {
		t.Fatal(err)
	}
	confirm()
	if _, err = s.Change(ctx, first.ID, forget); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Change(ctx, "", c); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
	if _, err = s.History(ctx, first.ID); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
	for _, table := range []string{"memory_usage", "memory_versions", "memory_search", "memories"} {
		var count int
		if err = s.repo.db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 0 {
			t.Fatal(table, count, err)
		}
	}
	if out, _ := ai.ApplyReference(call, in); len(out) != 1 {
		t.Fatal(out)
	}
}

// prepare 模拟受理后、协议握手前的隔离请求。
func prepare(t *testing.T, s *Service, text string) (context.Context, []ai.Text) {
	t.Helper()
	ctx := t.Context()
	if err := storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
		return savePolicy(ctx, tx, Policy{Version: 1, Enabled: true, Connections: []string{"codex@1"}})
	}); err != nil {
		t.Fatal(err)
	}
	run := ai.NativeRun{Scope: "old", Resume: "old"}
	call, m := s.Prepare(ctx, Target{Turn: uuid.NewString(), Main: true, Connection: "codex", Revision: 1}, &run, []ai.Text{{Role: ai.RoleUser, Body: text}})
	if run.Scope != "" || run.Resume != "" {
		t.Fatal("错误复用原生会话")
	}
	return call, m
}

// TestScopeAndFallback 验证短词、语法输入、索引缺失降级、暂停和发送前撤权。
func TestScopeAndFallback(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	c := Change{RequestID: uuid.NewString(), Scope: "workspace:forged", Action: Create, Title: "主题", Statement: "会话使用雾霭蓝"}
	if _, err := s.Change(ctx, "", c); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
	c.Scope = personal
	v, err := s.Change(ctx, "", c)
	if err != nil {
		t.Fatal(err)
	}
	call, in := prepare(t, s, "会话 \"* OR")
	for i := range 2 {
		out, confirm := ai.ApplyReference(call, in)
		if len(out) != 2 || out[1] != in[0] {
			t.Fatal(i, out)
		}
		confirm()
		if i == 0 {
			if _, err := s.repo.db.Exec("DROP TABLE memory_search"); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, query := range []string{"会", "/主题", "$主题"} {
		if out, _ := ai.ApplyReference(call, []ai.Text{{Role: ai.RoleUser, Body: query}}); len(out) != 1 {
			t.Fatal(query, out)
		}
	}
	if _, err = s.Change(ctx, v.ID, Change{Action: Pause, RequestID: uuid.NewString(), Version: 1}); err != nil {
		t.Fatal(err)
	}
	if out, _ := ai.ApplyReference(call, in); len(out) != 1 {
		t.Fatal(out)
	}
	if _, err = s.Change(ctx, v.ID, Change{Action: Resume, RequestID: uuid.NewString(), Version: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Change(ctx, "", Change{Action: Configure, RequestID: uuid.NewString(), Version: 1, Policy: Policy{Temporary: true}}); err != nil {
		t.Fatal(err)
	}
	if out, _ := ai.ApplyReference(call, in); len(out) != 1 {
		t.Fatal(out)
	}
	c.RequestID = uuid.NewString()
	if _, err = s.Change(ctx, "", c); !errors.Is(err, ErrTemporary) {
		t.Fatal(err)
	}
}

// TestBudgetAndPriority 检查同名规则、固定条数和 UTF-8 预算。
func TestBudgetAndPriority(t *testing.T) {
	s := fixture(t)
	for i := range 9 {
		scope := personal
		title := uuid.NewString()
		body := "其他规则"
		if i <= 1 {
			title = "金额"
			body = "通用"
			if i == 1 {
				scope = mainSession
				body = "主对话优先"
			}
		}
		if i > 1 {
			body = strings.Repeat("规则", 112)
		}
		r, err := s.Change(t.Context(), "", Change{RequestID: uuid.NewString(), Action: Create, Scope: scope, Title: title, Statement: body})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.Change(t.Context(), r.ID, Change{Action: Pin, Version: 1, RequestID: uuid.NewString()}); err != nil {
			t.Fatal(err)
		}
	}
	call, in := prepare(t, s, "金额")
	out, _ := ai.ApplyReference(call, in)
	if len(out) != 2 || len(out[0].Body) > 4096 || strings.Count(out[0].Body, "[v2]") > 6 || strings.Contains(out[0].Body, "通用") || !strings.Contains(out[0].Body, "主对话优先") {
		t.Fatal(out)
	}
}

// TestPreview 统计到期且未绑定的上传，只读预览后原件仍能找回。
func TestPreview(t *testing.T) {
	s := fixture(t)
	_, err := s.repo.db.Exec(`INSERT INTO dialogue_attachments(id,scope,digest,file_name,data,expires,create_time,update_time) VALUES('old','main-bot','a','old.txt',x'010203',1,1,1),('bound','main-bot','b','current.txt',x'04',0,1,1)`)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		v, err := s.Preview(t.Context())
		if err != nil || v.Count != 1 || v.Expired != 3 || v.Attachments != 4 || v.Database <= 0 {
			t.Fatal(v, err)
		}
	}
}
