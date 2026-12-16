package memory

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/consolidation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"

	"github.com/google/uuid"
)

// adoptionProject 在隔离库创建可核验的项目、聊天会话和授权读取的连接。
func adoptionProject(t *testing.T, s *Service) (Target, string) {
	t.Helper()
	ctx := t.Context()
	target := Target{Agent: true, Workspace: uuid.NewString(), Session: uuid.NewString(), Directory: t.TempDir(), Connection: "codex", Revision: 1}
	err := storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
		if err := storage.SaveWorkbenchSetting(ctx, tx, target.Workspace, storage.WorkspaceSettingKind, 0, storage.Workspace{Name: "测试项目", Root: target.Directory}); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO agent_sessions(id,workspace_id,provider,title,create_time,update_time,kind) VALUES(?,?,?,'项目会话',1,1,?)", target.Session, target.Workspace, target.Connection, conversation.AgentSessionChat); err != nil {
			return err
		}
		return savePolicy(ctx, tx, Policy{Version: 1, Enabled: true, Connections: []string{"codex@1"}})
	})
	if err != nil {
		t.Fatal(err)
	}
	return target, projectKey(target.Workspace, target.Directory)
}

// checkTurn 每个原始任务带两次相同执行，回执仍只能计一次。
func checkTurn(t *testing.T, s *Service, target Target, at int64, code int) string {
	t.Helper()
	ctx := t.Context()
	target.Turn = uuid.NewString()
	input := "核对当前项目检查结果"
	r := ai.ExecutionRecord{ID: "first", Kind: ai.ExecutionTool, Operation: ai.ExecutionRun, Title: string(consolidation.GoTest), State: ai.ExecutionCompleted, ExitCode: &code}
	other := r
	other.ID = "second"
	err := storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO agent_turns(id,session_id,request,reply,state,deadline,provider,model,directory,create_time,update_time,execution_records)
VALUES(?,?,?,'声称成功',?,?,?,'',?,?,?,?)`, target.Turn, target.Session, input, conversation.TurnCompleted, at, target.Connection, target.Directory, at, at, encoded([]ai.ExecutionRecord{r, other})); err != nil {
			return err
		}
		return RegisterSource(ctx, tx, target, input, at)
	})
	if err != nil {
		t.Fatal(err)
	}
	return target.Turn
}

// organizeChecks 经正常队列手动回填，并读取结算结果。
func organizeChecks(t *testing.T, s *Service, scope string) LearningView {
	t.Helper()
	learnFixture(t, s, LearningCommand{Scope: scope, Action: Organize, Since: 1, Version: 1})
	if ok, err := s.step(t.Context(), time.Now()); err != nil || !ok {
		t.Fatal(ok, err)
	}
	v, err := s.Learning(t.Context(), scope, 1, 0, "")
	if err != nil || len(v.Jobs) == 0 || v.Jobs[0].State != Succeeded {
		t.Fatal(v, err)
	}
	return v
}

// TestProjectAdoption 通过真实受理、整理、检索与变更验证授权边界及撤回。
func TestProjectAdoption(t *testing.T) {
	for _, action := range []Action{Correct, Forget, Pause, AutoPause, Create} {
		t.Run(string(action), func(t *testing.T) {
			s := fixture(t)
			ctx := t.Context()
			target, scope := adoptionProject(t, s)
			plan := LearningPlan{AutoAdopt: true, AdoptSince: 1, Limit: 5, Bytes: 65536}
			if _, err := s.Learn(ctx, LearningCommand{Scope: personal, Action: SetPlan, RequestID: uuid.NewString(), Plan: plan}); !errors.Is(err, ErrInput) {
				t.Fatal(err)
			}
			checkTurn(t, s, target, time.Now().Add(-time.Minute).UnixMilli(), 0)
			learnFixture(t, s, LearningCommand{Scope: scope, Action: SetPlan, Plan: plan})
			time.Sleep(2 * time.Millisecond)
			first := checkTurn(t, s, target, time.Now().UnixMilli(), 0)
			v := organizeChecks(t, s, scope)
			if v.Plan.AdoptSince <= 1 || v.Jobs[0].Checks != 1 || len(v.Reports) != 2 || v.Reports[0].Verified != 1 {
				t.Fatal(v)
			}
			page, err := s.List(ctx, scope, "", "")
			if err != nil || len(page.Items) != 0 {
				t.Fatal(page, err)
			}
			checkTurn(t, s, target, time.Now().UnixMilli(), 0)
			v = organizeChecks(t, s, scope)
			page, err = s.List(ctx, scope, "", "")
			if err != nil || len(page.Items) != 1 || page.Items[0].Action != AutoSave || page.Items[0].Adoption == "" || v.Reports[0].Verified != 2 {
				t.Fatal(page, v, err)
			}
			e := page.Items[0]
			target.Turn = uuid.NewString()
			messages := []ai.Text{{Role: ai.RoleUser, Body: e.Title}}
			out, confirm := s.attach(ctx, target, 1, messages)
			if len(out) != 2 || !strings.Contains(out[0].Body, e.Statement) {
				t.Fatal(out)
			}
			confirm()
			switch action {
			case Correct:
				if _, err = s.Change(ctx, e.ID, Change{Action: Correct, RequestID: uuid.NewString(), Version: 1, Title: e.Title, Statement: "手工限定条件"}); err != nil {
					t.Fatal(err)
				}
				checkTurn(t, s, target, time.Now().UnixMilli(), 1)
				organizeChecks(t, s, scope)
				page, err = s.List(ctx, scope, "", "")
				if err != nil || len(page.Items) != 1 || page.Items[0].Adoption != "" || page.Items[0].Paused || page.Items[0].Statement != "手工限定条件" {
					t.Fatal(page, err)
				}
				return
			case Forget:
				if _, err = s.Change(ctx, e.ID, Change{Action: Forget, RequestID: uuid.NewString(), Version: 1}); err != nil {
					t.Fatal(err)
				}
				for range 2 {
					checkTurn(t, s, target, time.Now().UnixMilli(), 0)
				}
				organizeChecks(t, s, scope)
				page, err = s.List(ctx, scope, "", "")
				if err != nil || len(page.Items) != 0 {
					t.Fatal(page, err)
				}
				return
			case Create:
				manual, err := s.Change(ctx, "", Change{Scope: scope, Action: Create, RequestID: uuid.NewString(), Title: "同源手动记忆", Statement: "核对", Origin: "agent:" + first})
				if err != nil {
					t.Fatal(err)
				}
				if _, err = s.Change(ctx, manual.ID, Change{Action: Forget, RequestID: uuid.NewString(), Version: 1}); err != nil {
					t.Fatal(err)
				}
			case AutoPause:
				if _, err = s.repo.db.ExecContext(ctx, "UPDATE agent_turns SET execution_records='[]' WHERE id=?", first); err != nil {
					t.Fatal(err)
				}
			case Pause:
				learnFixture(t, s, LearningCommand{Action: Counter, Scope: scope, ID: digest([]any{scope, consolidation.GoTest, "agent:" + first}), Version: 1})
			}
			if out, _ = s.attach(ctx, target, 1, messages); len(out) != 1 {
				t.Fatal(out)
			}
			page, err = s.List(ctx, scope, "", "")
			if err != nil || len(page.Items) != 1 || !page.Items[0].Paused || page.Items[0].Version != 2 {
				t.Fatal(page, err)
			}
			if _, err = s.Change(ctx, e.ID, Change{Action: Resume, RequestID: uuid.NewString(), Version: 2}); !errors.Is(err, ErrConflict) {
				t.Fatal(err)
			}
		})
	}
}

// TestBatchDispute 同批两次成功后出现失败时不得先创建再暂停。另一项目仍独立计数。
func TestBatchDispute(t *testing.T) {
	s := fixture(t)
	ctx := t.Context()
	left, a := adoptionProject(t, s)
	right, b := adoptionProject(t, s)
	for _, scope := range []string{a, b} {
		learnFixture(t, s, LearningCommand{Scope: scope, Action: SetPlan, Plan: LearningPlan{AutoAdopt: true, Limit: 5, Bytes: 65536}})
	}
	time.Sleep(2 * time.Millisecond)
	for _, code := range []int{0, 0, 1} {
		checkTurn(t, s, left, time.Now().UnixMilli(), code)
	}
	checkTurn(t, s, right, time.Now().UnixMilli(), 0)
	v := organizeChecks(t, s, a)
	if v.Jobs[0].Checks != 3 || v.Reports[0].Negative != 1 || v.Reports[0].Verified != 2 {
		t.Fatal(v)
	}
	organizeChecks(t, s, b)
	for _, scope := range []string{a, b} {
		page, err := s.List(ctx, scope, "", "")
		if err != nil || len(page.Items) != 0 {
			t.Fatal(page, err)
		}
	}
	// 人工同名条目不允许被第二次成功覆盖。
	title := consolidation.GoTest.Topic() + " · " + string(consolidation.GoTest)
	saved, err := s.Change(ctx, "", Change{Action: Create, Scope: b, RequestID: uuid.NewString(), Title: title, Statement: "仅用于子目录"})
	if err != nil {
		t.Fatal(err)
	}
	checkTurn(t, s, right, time.Now().UnixMilli(), 0)
	organizeChecks(t, s, b)
	page, err := s.List(ctx, b, "", "")
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != saved.ID || page.Items[0].Version != 1 || page.Items[0].Adoption != "" {
		t.Fatal(page, err)
	}
}
