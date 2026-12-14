package testingworkbench

import (
	"context"
	"errors"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/projectfs"
)

// fakeBrowser 模拟浏览器生命周期，只用于验证队列及持久化。
type fakeBrowser struct {
	// started 报告真正进入执行器的运行。
	started chan Run
	// release 允许任务执行完毕。
	release chan struct{}
}

// Execute 等待允许结算，或在收到取消后释放本轮资源。
func (b fakeBrowser) Execute(ctx context.Context, run Run, emit func(ExecutionUpdate) error) error {
	b.started <- run
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-b.release:
		return emit(ExecutionUpdate{Step: &StepResult{Status: Passed, Actual: "测试夹具结算", Artifact: "0-0.png"}})
	}
}

// Artifact 只用于确认报告已登记的路径能够进入执行器。
func (fakeBrowser) Artifact(_ Run, _ string) ([]byte, error) { return []byte("fixture"), nil }

// setupService 准备隔离 SQLite、已配置项目和最小用例。
func setupService(t *testing.T, budgets ...*conversation.Budget) (*Service, fakeBrowser, Project, Asset) {
	t.Helper()
	dataDir := t.TempDir()
	db, err := sqlite.Open(t.Context(), dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	b := fakeBrowser{started: make(chan Run, 4), release: make(chan struct{}, 4)}
	runners, err := NewRunnerFactory(RunnerPlaywright, map[RunnerKind]RunnerBuilder{
		RunnerPlaywright: func() Runner { return b },
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(t.Context(), NewRepository(db), projectfs.New(dataDir), runners, nil, budgets...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	p, err := s.SaveProject(t.Context(), Project{Name: "独立测试项目", Environments: []Environment{{Name: "QA", URL: "http://127.0.0.1:1234", Version: "1"}}})
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.SaveAsset(t.Context(), p.ID, Asset{Kind: Case, Draft: Definition{Name: "最小用例", Steps: []Step{{Name: "打开测试环境", Phase: Verify, Action: Open, Value: "/"}}}}, true)
	if err != nil {
		t.Fatal(err)
	}
	return s, b, p, a
}

// awaitStatus 等待夹具的异步结算进入 SQLite。
func awaitStatus(t *testing.T, s *Service, id string, want Outcome) Run {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
		got, err := s.Run(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status == want {
			return got
		}
		time.Sleep(8 * time.Millisecond)
	}
	t.Fatalf("未确认状态 %s", want)
	return Run{}
}

// TestRunCancelAndFrozenVersion 验证队列取消、旧版本复测和证据索引。
func TestRunCancelAndFrozenVersion(t *testing.T) {
	s, b, p, a := setupService(t)
	ctx := t.Context()
	input := Start{ProjectID: p.ID, EnvironmentID: p.Environments[0].ID, AssetID: a.ID, Version: 1, Viewport: Mobile}
	first, err := s.StartRun(ctx, input, "")
	if err != nil {
		t.Fatal(err)
	}
	awaitStatus(t, s, first.ID, Running)
	second, err := s.StartRun(ctx, input, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Cancel(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.Cancel(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	awaitStatus(t, s, first.ID, Canceled)
	awaitStatus(t, s, second.ID, Canceled)
	a.Draft.Steps[0].Value = "/revision-2"
	if _, err = s.SaveAsset(ctx, p.ID, a, true); err != nil {
		t.Fatal(err)
	}
	retried, err := s.Retry(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if retried.Previous != first.ID || retried.Start.Version != 1 || retried.Batches[0].Steps[0].Value != "/" {
		t.Fatalf("旧版本未固定: %+v", retried)
	}
	b.release <- struct{}{}
	got := awaitStatus(t, s, retried.ID, Passed)
	if len(got.Results) != 1 {
		t.Fatal("未保存步骤结果")
	}
	if _, err = s.Artifact(ctx, retried.ID, "0-0.png"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Artifact(ctx, retried.ID, "../outside.png"); !errors.Is(err, ErrMissing) {
		t.Fatalf("未知文件不应可读: %v", err)
	}
}

// TestSourceCollectionPriority 验证关闭、再次打开、待确认与来源去重。
func TestSourceCollectionPriority(t *testing.T) {
	s, _, p, _ := setupService(t)
	ctx := t.Context()
	task, err := s.SaveTask(ctx, DevelopmentTask{ProjectID: p.ID, EnvironmentID: p.Environments[0].ID, Name: "共享任务"})
	if err != nil {
		t.Fatal(err)
	}
	first := Link{Kind: Bot, SessionID: "bot-session", TaskID: task.ID}
	second := Link{Kind: Agent, SessionID: "agent-session", TaskID: task.ID, Disabled: true}
	for _, link := range []Link{first, second} {
		if _, err = s.SaveLink(ctx, link); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.CaptureMessage(ctx, Bot, first.SessionID, "debug", "确认日志已经查到"); err != nil {
		t.Fatal(err)
	}
	if err = s.CaptureMessage(ctx, Bot, first.SessionID, "pending", "待确认：刷新后的结果"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.CaptureMessage(ctx, Bot, first.SessionID, "original", "验收规则：刷新后仍为已取消"); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.CaptureMessage(ctx, Agent, second.SessionID, "disabled", "验收规则：单窗口关闭"); err != nil {
		t.Fatal(err)
	}
	if err = s.SetAutoCollect(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err = s.CaptureMessage(ctx, Bot, first.SessionID, "global-off", "验收规则：全局关闭"); err != nil {
		t.Fatal(err)
	}
	if err = s.SetAutoCollect(ctx, true); err != nil {
		t.Fatal(err)
	}
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	current := snap.Tasks[0]
	if current.Revision != 1 || len(current.Requirements) != 2 || current.Requirements[0].Expected != "" {
		t.Fatalf("规则来源异常: %+v", current)
	}
	link, err := s.Link(ctx, Agent, second.SessionID)
	if err != nil || !link.Disabled {
		t.Fatalf("需要保持独立暂停: %+v %v", link, err)
	}
}

// TestRejectForeignMember 验证编排不能引用别的项目资产，未知动作须拒绝。
func TestRejectForeignMember(t *testing.T) {
	s, _, p, a := setupService(t)
	ctx := t.Context()
	other, err := s.SaveProject(ctx, Project{Name: "另一个项目"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.SaveAsset(ctx, other.ID, Asset{Kind: Flow, Draft: Definition{Name: "错误编排", Members: []Member{{ID: a.ID, Version: 1}}}}, true)
	if !errors.Is(err, ErrInput) {
		t.Fatalf("跨项目引用不应通过: %v", err)
	}
	a.Draft.Steps[0].Action = Action("unknown")
	_, err = s.SaveAsset(ctx, p.ID, a, false)
	if !errors.Is(err, ErrInput) {
		t.Fatalf("未知动作不应通过: %v", err)
	}
}

// TestRunRequestIdempotency 确认重试不会把同一次按钮提交执行两遍。
func TestRunRequestIdempotency(t *testing.T) {
	s, _, project, asset := setupService(t)
	input := Start{ProjectID: project.ID, EnvironmentID: project.Environments[0].ID, AssetID: asset.ID, Version: 1, Viewport: Mobile, RequestID: "request-test"}
	first, err := s.StartRun(t.Context(), input, "")
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.StartRun(t.Context(), input, "")
	if err != nil || next.ID != first.ID {
		t.Fatalf("同一请求不是幂等的: %+v, %v", next, err)
	}
	input.Viewport = Desktop
	if _, err = s.StartRun(t.Context(), input, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("不同内容不应复用请求: %v", err)
	}
}

// TestScheduleTicks 只在到期时接受启用的排期，并保留触发来源。
func TestScheduleTicks(t *testing.T) {
	ctx := t.Context()
	s, b, p, a := setupService(t)
	suite, err := s.SaveAsset(ctx, p.ID, Asset{Kind: Suite, Draft: Definition{Name: "定时回归", Members: []Member{{ID: a.ID, Version: 1}}}}, true)
	if err != nil {
		t.Fatal(err)
	}
	rule, err := s.SaveRule(ctx, Rule{Name: "分钟回归", Start: Start{ProjectID: p.ID, EnvironmentID: p.Environments[0].ID, AssetID: suite.ID, Version: 1, Viewport: Desktop}, Trigger: Schedule, Enabled: true, Interval: 1})
	if err != nil {
		t.Fatal(err)
	}
	// 模拟升级前保存在 SQLite 中的定时规则，保留旧套件和成员的版本引用。
	rule.Start.Current, rule.Start.Version = false, 1
	if err := s.repo.save(ctx, ruleDoc, rule.ID, rule); err != nil {
		t.Fatal(err)
	}
	a.Draft.Steps[0].Value = "/current"
	a, err = s.SaveCurrentAsset(ctx, p.ID, a)
	if err != nil {
		t.Fatal(err)
	}
	a.Draft.Steps = append([]Step(nil), a.Draft.Steps...)
	a.Draft.Steps[0].Value = "/draft"
	if a, err = s.SaveAsset(ctx, p.ID, a, false); err != nil {
		t.Fatal(err)
	}
	s.tick(rule.LastRun.Add(30 * time.Second))
	if snap, err := s.Snapshot(ctx); err != nil || len(snap.Runs) != 0 {
		t.Fatal("定时规则提前创建运行", err)
	}
	s.tick(rule.LastRun.Add(time.Minute))
	s.tick(rule.LastRun.Add(time.Minute))
	snap, err := s.Snapshot(ctx)
	if err != nil || len(snap.Runs) != 1 || snap.Runs[0].Trigger != Schedule {
		t.Fatalf("定时来源或周期不正确: %+v %v", snap.Runs, err)
	}
	b.release <- struct{}{}
	report := awaitStatus(t, s, snap.Runs[0].ID, Passed)
	if !report.Start.Current || report.Batches[0].Steps[0].Value != "/current" ||
		report.Batches[0].CurrentRevision != a.Current.Revision || a.Versions[0].Definition.Steps[0].Value != "/" {
		t.Fatalf("定时任务未按当前脚本冻结，或历史版本被覆盖: %+v %+v", report, a)
	}
	// 再次保存后，显式历史运行和旧报告仍保留各自原内容。
	a.Draft.Steps[0].Value = "/next"
	if _, err := s.SaveCurrentAsset(ctx, p.ID, a); err != nil {
		t.Fatal(err)
	}
	historical, err := s.StartRun(ctx, rule.Start, "")
	if err != nil || historical.Batches[0].Steps[0].Value != "/" {
		t.Fatalf("旧套件的 V1 已变化: %+v %v", historical, err)
	}
	b.release <- struct{}{}
	awaitStatus(t, s, historical.ID, Passed)
	preserved, err := s.Run(ctx, report.ID)
	if err != nil || preserved.Batches[0].Steps[0].Value != "/current" {
		t.Fatalf("旧报告未保留运行快照: %+v %v", preserved, err)
	}
}

// TestRetryFailedSuiteMember 保留独立成员的旧计划，不重新运行其他已通过项。
func TestRetryFailedSuiteMember(t *testing.T) {
	s, b, p, a := setupService(t)
	ctx := t.Context()
	steps := a.Versions[0].Definition.Steps
	source := Run{ID: newID(), Name: "套件", Suite: true, Status: Failed, Start: Start{ProjectID: p.ID, EnvironmentID: p.Environments[0].ID, AssetID: a.ID, Version: 1, Viewport: Desktop},
		Environment: p.Environments[0], Batches: []Batch{{Name: "通过成员", Reset: true, Steps: steps}, {Name: "失败成员", Reset: true, Steps: steps}},
		Results: []StepResult{{Batch: 0, Status: Passed}, {Batch: 1, Status: Failed}}}
	if err := s.repo.save(ctx, runDoc, source.ID, source); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RetryMember(ctx, source.ID, 0); !errors.Is(err, ErrInput) {
		t.Fatalf("通过成员不能按失败入口复测: %v", err)
	}
	run, err := s.RetryMember(ctx, source.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if run.Previous != source.ID || len(run.Batches) != 1 || run.Batches[0].Name != "失败成员" {
		t.Fatalf("错误的复测成员: %+v", run)
	}
	b.release <- struct{}{}
	awaitStatus(t, s, run.ID, Passed)
}
