package testingworkbench

import (
	"context"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/builtin"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestToolProposal 验证预览无执行、范围隔离、撤权、并发确认、停止、复测及草稿冲突。
func TestToolProposal(t *testing.T) {
	ctx := t.Context()
	s, b, p, a := setupService(t)
	var deployed atomic.Bool
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		version := "old"
		if deployed.Load() {
			version = "1"
		}
		w.Header().Set("X-YQM-Deployment-Version", version)
	}))
	defer site.Close()
	p.Environments[0].URL = site.URL
	p, err := s.SaveProject(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	allowed := true
	s.AuthorizeTool = func(context.Context, builtin.Scope) bool { return allowed }
	scope := builtin.Scope{CallID: "test", Turn: "message", Target: contract.Target{Owner: "agent", Agent: true, Conversation: "agent"}}
	target := ToolTarget{Kind: Case, ID: a.ID}
	propose := func() (ConversationRun, error) {
		return s.ProposeToolRun(ctx, scope, p.ID, p.Environments[0].ID, target, Desktop, "", false, 0)
	}
	if _, e := propose(); !errors.Is(e, ErrMissing) {
		t.Fatal("未绑定应隐藏项目", e)
	}
	task, e := s.SaveTask(ctx, DevelopmentTask{Name: "验收", ProjectID: p.ID, EnvironmentID: p.Environments[0].ID})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.SaveLink(ctx, Link{Kind: Agent, SessionID: "agent", TaskID: task.ID}); e != nil {
		t.Fatal(e)
	}
	card, e := propose()
	if e != nil {
		t.Fatal(e)
	}
	if len(b.started) != 0 {
		t.Fatal("预览不应启动浏览器")
	}
	confirm := func() (*ConversationRunProgress, error) {
		return s.ConfirmConversationRun(ctx, Agent, "agent", card.ID, card.Preview.Token, nil)
	}
	var stored contextJob
	if e = s.repo.get(ctx, contextDoc, card.ID, &stored); e != nil {
		t.Fatal(e)
	}
	stored.Proposal.Expires = time.Now().Add(-time.Minute)
	if e = s.repo.save(ctx, contextDoc, card.ID, stored); e != nil {
		t.Fatal(e)
	}
	if _, e = confirm(); !errors.Is(e, ErrConflict) {
		t.Fatal("接受了过期提案", e)
	}
	if _, e = s.ReviseProposal(ctx, Agent, "agent", card.ID, card.Preview.Token, nil, false); e != nil {
		t.Fatal(e)
	}
	refreshed, e := s.ConversationRuns(ctx, Agent, "agent")
	if e != nil || len(refreshed) != 1 || refreshed[0].Preview == nil || refreshed[0].Preview.Token == card.Preview.Token {
		t.Fatal("刷新未替换过期令牌", e)
	}
	card = refreshed[0]
	allowed = false
	if _, e = confirm(); !errors.Is(e, ErrConflict) {
		t.Fatal("撤权未拒绝", e)
	}
	allowed = true
	if _, e = confirm(); !errors.Is(e, ErrConflict) || len(b.started) != 0 {
		t.Fatal("错误部署仍可执行", e)
	}
	deployed.Store(true)
	var wg sync.WaitGroup
	ids := make(chan string, 4)
	for range 4 {
		wg.Go(func() {
			v, err := confirm()
			if err != nil {
				t.Error(err)
				return
			}
			ids <- v.ID
		})
	}
	wg.Wait()
	close(ids)
	id := <-ids
	for actual := range ids {
		if id != actual {
			t.Fatal("重复启动")
		}
	}
	if id == "" {
		t.Fatal("未能受理")
	}
	awaitStatus(t, s, id, Running)
	if e = s.Cancel(ctx, id); e != nil {
		t.Fatal(e)
	}
	awaitStatus(t, s, id, Canceled)
	scope.Turn = "retry"
	card, e = s.ProposeToolRun(ctx, scope, p.ID, p.Environments[0].ID, target, Desktop, id, true, 0)
	if e != nil {
		t.Fatal(e)
	}
	retried, e := confirm()
	if e != nil {
		t.Fatal(e)
	}
	b.release <- struct{}{}
	if run := awaitStatus(t, s, retried.ID, Passed); run.Previous != id {
		t.Fatal("复测丢失来源")
	}
	scope.Turn = "draft"
	target.DraftRevision = a.Revision
	card, e = propose()
	if e != nil {
		t.Fatal(e)
	}
	a.Draft.Name = "另一处修改"
	if _, e = s.SaveAsset(ctx, p.ID, a, false); e != nil {
		t.Fatal(e)
	}
	if _, e = confirm(); !errors.Is(e, ErrConflict) {
		t.Fatal("草稿已变化仍可确认", e)
	}
}

// TestToolDraftDetached 验证代理返回后作业独立结算、同项目限流和工作台回读。
func TestToolDraftDetached(t *testing.T) {
	s, _, project, _ := setupService(t)
	model := caseDraftModel{reply: caseGapProposal, started: make(chan struct{}), release: make(chan struct{})}
	s.resolver = func(context.Context, string) (ai.Model, error) { return model, nil }
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	id, err := s.QueueToolDraft(ctx, project.ID, "核对订单状态", Case)
	if err != nil {
		t.Fatal(err)
	}
	stop()
	select {
	case <-model.started:
	case <-time.After(3 * time.Second):
		t.Fatal("未进入模型")
	}
	if _, err = s.QueueToolDraft(t.Context(), project.ID, "重复申请", Flow); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err = s.DraftProgress("other", id); !errors.Is(err, ErrMissing) {
		t.Fatal(err)
	}
	close(model.release)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		job, e := s.DraftProgress(project.ID, id)
		if e != nil || job.Status == DraftFailed {
			t.Fatal(e, job.Error)
		}
		if job.Status == DraftSucceeded {
			if job.Asset == nil {
				t.Fatal("缺少保存结果")
			}
			a, e := s.ProjectAsset(t.Context(), project.ID, job.Asset.ID)
			if e != nil || a.Revision != job.Asset.Revision || a.Current != nil || len(a.DraftGaps) != 2 {
				t.Fatal("工作台草稿不一致或被激活", e)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("生成未结算")
}

// TestToolTaskSelection 从两条已绑定规则缩小到单条，验证过期令牌、输入与拒绝的边界。
func TestToolTaskSelection(t *testing.T) {
	ctx := t.Context()
	s, b, p, a := setupService(t)
	s.runners.runners[RunnerPlaywright] = assertionBrowser{b}
	s.AuthorizeTool = func(context.Context, builtin.Scope) bool { return true }
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-YQM-Deployment-Version", "1") }))
	defer site.Close()
	p.Environments[0].URL = site.URL
	p, err := s.SaveProject(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	a.Draft.Steps = append(a.Draft.Steps, Step{Name: "核对订单", Phase: Verify, Action: TextEquals, Target: "order.status", Value: "{{orderState}}"})
	a, err = s.SaveAsset(ctx, p.ID, a, true)
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.SaveTask(ctx, DevelopmentTask{Name: "验收", ProjectID: p.ID, EnvironmentID: p.Environments[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"first", "second"} {
		task.Requirements = append(task.Requirements, Requirement{ID: id, Kind: Bot, SessionID: "chat", AssetID: a.ID, Expected: "已完成", CoverageRevision: 1, Verification: &RuleVerification{AssetID: a.ID, Version: a.Versions[len(a.Versions)-1].Number, RuleRevision: 1, Steps: []int{1}}})
	}
	if err = s.repo.save(ctx, taskDoc, task.ID, task); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveLink(ctx, Link{Kind: Bot, SessionID: "chat", TaskID: task.ID}); err != nil {
		t.Fatal(err)
	}
	scope := builtin.Scope{CallID: "call", Turn: "turn", Target: contract.Target{Owner: "bot", Conversation: "chat"}}
	target := ToolTarget{Kind: TaskTarget, ID: task.ID}
	card, err := s.ProposeToolRun(ctx, scope, p.ID, task.EnvironmentID, target, Desktop, "", false, 0)
	if err != nil {
		t.Fatal(err)
	}
	token := card.Preview.Token
	if _, err = s.ReviseProposal(ctx, Bot, "chat", card.ID, token, []string{"second"}, false); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmConversationRun(ctx, Bot, "chat", card.ID, token, nil); !errors.Is(err, ErrConflict) {
		t.Fatal("接受了旧范围", err)
	}
	cards, err := s.ConversationRuns(ctx, Bot, "chat")
	if err != nil || len(cards) != 1 || cards[0].Preview == nil {
		t.Fatal("提案不存在", err)
	}
	token = cards[0].Preview.Token
	if _, err = s.ConfirmConversationRun(ctx, Bot, "chat", card.ID, token, nil); !errors.Is(err, ErrInput) {
		t.Fatal("接受了缺失参数", err)
	}
	receipt, err := s.ConfirmConversationRun(ctx, Bot, "chat", card.ID, token, map[string]string{"orderState": "已完成"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConfirmConversationRun(ctx, Bot, "chat", card.ID, token, map[string]string{"orderState": "另一状态"}); !errors.Is(err, ErrConflict) {
		t.Fatal("重复提交内容不一致", err)
	}
	b.release <- struct{}{}
	run := awaitStatus(t, s, receipt.ID, Passed)
	if len(run.Acceptance) != 2 || run.Acceptance[0].Included || !run.Acceptance[1].Included || run.TaskID != task.ID {
		t.Fatal("报告范围不符合确认内容")
	}
	card, err = s.ProposeToolRun(ctx, scope, p.ID, task.EnvironmentID, target, Desktop, run.ID, false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if state, e := s.ReviseProposal(ctx, Bot, "chat", card.ID, card.Preview.Token, nil, true); e != nil || state != ProposalRejected {
		t.Fatal(state, e)
	}
	if _, err = s.ConfirmConversationRun(ctx, Bot, "chat", card.ID, card.Preview.Token, nil); !errors.Is(err, ErrConflict) {
		t.Fatal("接受了已拒绝的提案", err)
	}
}

// assertionBrowser 在首个打开步骤后补交实际断言坐标，覆盖验收证据完整性检查。
type assertionBrowser struct {
	fakeBrowser // 复用测试中的可取消浏览器与受控结束信号。
}

// Execute 按同一批次顺序提交两步结果，缺少断言步骤时由执行器校验拒绝。
func (b assertionBrowser) Execute(ctx context.Context, run Run, emit func(ExecutionUpdate) error) error {
	if err := b.fakeBrowser.Execute(ctx, run, emit); err != nil {
		return err
	}
	return emit(ExecutionUpdate{Step: &StepResult{Index: 1, Status: Passed, Actual: "已完成"}})
}
