package testingworkbench

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	h "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/handoff"
)

// handoffFixture 不触发模型，记录每一次实际投递及撤销。
type handoffFixture struct {
	sent    []string // 模拟已成功送达的文本。
	readErr error    // 临时查询失败不得被当作任务已结束。
	stopped int      // 只统计尚未结束的尝试。
}

// Report 模拟本机摘要送达，不改变群派发计数。
func (b *handoffFixture) Report(context.Context, h.Record) error { return nil }

// Dispatch 登记投递次数，检查重放不会再次调用。
func (b *handoffFixture) Dispatch(_ context.Context, _ h.Record, _ h.Job, text string) error {
	b.sent = append(b.sent, text)
	return nil
}

// Inspect 以持久引用模拟任务查询，不读取模型正文。
func (b *handoffFixture) Inspect(_ context.Context, _ h.Record, j h.Job, stop bool) (h.Job, error) {
	if b.readErr != nil {
		return j, b.readErr
	}
	j.Graph, j.Attempt, j.Node = j.ID, "attempt", "step0"
	j.Phase = task.Succeeded
	if stop {
		b.stopped++
		j.Phase = task.Cancelled
	}
	return j, nil
}

// TestHandoffRefusal 核对权限撤销、拒绝分享、停止新任务和旧指令重放。
func TestHandoffRefusal(t *testing.T) {
	s, _, p, _ := setupService(t)
	ctx := t.Context()
	b := &handoffFixture{}
	allow := true
	s.handoffs.bridge = b
	s.handoffs.allow = func(context.Context, h.Record) bool { return allow }
	s.handoffs.active = map[string]bool{}
	target := DevelopmentTask{ID: "task", ProjectID: p.ID, EnvironmentID: p.Environments[0].ID, Revision: 1}
	if err := s.repo.save(ctx, taskDoc, target.ID, target); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveLink(ctx, Link{SessionID: "group", Kind: Bot, TaskID: target.ID}); err != nil {
		t.Fatal(err)
	}
	c := h.Command{Group: "owner", Session: "group", Task: "task", Action: h.Begin, Developer: "a", Tester: "b", Brief: "核对库存", Limit: 2, Minutes: 5}
	r, err := s.Handoff(ctx, c)
	if err != nil || len(b.sent) != 2 {
		t.Fatal(r, err)
	}
	if _, err = s.Handoff(ctx, c); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	b.readErr = errors.New("读取暂时失败")
	if err = s.advanceHandoff(ctx, &r); !errors.Is(err, b.readErr) || r.Phase != h.Preparing {
		t.Fatal(err, r)
	}
	b.readErr = nil
	allow = false
	if err = s.advanceHandoff(ctx, &r); err != nil || r.Phase != h.Stopped || !strings.Contains(r.Note, "授权") || b.stopped != 2 {
		t.Fatal(err, r)
	}
	allow = true
	if !r.Pending {
		t.Fatal("缺少终态投递")
	}
	if err = s.deliverHandoff(ctx, &r); err != nil || r.Pending {
		t.Fatal(err, r)
	}
	c.Revision = r.Revision
	c.Limit = 3
	if _, err = s.Handoff(ctx, c); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	c.Limit = 2
	c.Minutes = 31
	if _, err = s.Handoff(ctx, c); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	c.Minutes = 5
	r, err = s.Handoff(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.advanceHandoff(ctx, &r); err != nil || r.Phase != h.Ready {
		t.Fatal(err, r)
	}
	r.Phase, r.Share = h.Defect, "失败位置"
	if err = s.storeHandoff(ctx, &r); err != nil {
		t.Fatal(err)
	}
	c.Action, c.Revision = h.Stop, r.Revision
	r, err = s.Handoff(ctx, c)
	if err != nil || r.Phase != h.Stopping {
		t.Fatal(err, r)
	}
	c.Action = h.Repair
	if _, err = s.Handoff(ctx, c); !errors.Is(err, ErrConflict) || len(b.sent) != 4 {
		t.Fatal(err, b.sent)
	}
	if err = s.advanceHandoff(ctx, &r); err != nil || r.Phase != h.Stopped || b.stopped != 2 {
		t.Fatal(err, r)
	}
}

// TestHandoffScope 核对只有本轮真实业务失败可分享，重复失败、缺失部署和环境故障不能继续。
func TestHandoffScope(t *testing.T) {
	s, _, p, a := setupService(t)
	ctx := t.Context()
	a.Draft.Steps = []Step{{Name: "状态", Action: TextEquals, Target: "status", Value: "secret", Phase: Verify}}
	a, err := s.SaveAsset(ctx, p.ID, a, true)
	if err != nil {
		t.Fatal(err)
	}
	rule := Requirement{ID: "rule", Expected: "状态正确", CoverageRevision: 1, AssetID: a.ID, Verification: &RuleVerification{RuleRevision: 1, AssetID: a.ID, Version: 2, Steps: []int{0}}}
	target := DevelopmentTask{ID: "task", ProjectID: p.ID, EnvironmentID: p.Environments[0].ID, Revision: 1, Requirements: []Requirement{rule}}
	if err = s.repo.save(ctx, taskDoc, target.ID, target); err != nil {
		t.Fatal(err)
	}
	preview, err := s.PreviewTaskAcceptance(ctx, target.ID)
	if err != nil || !preview.Items[0].Included {
		t.Fatal(err, preview)
	}
	entry := preview.Items[0].Acceptance
	entry.Evidence = []AssertionResultRef{{}}
	run := Run{ID: "run", Status: Failed, Start: Start{AcceptanceToken: preview.Token}, Environment: preview.Environment, Acceptance: []Acceptance{entry}, Batches: preview.Items[0].batches, Results: []StepResult{{Status: Failed, Actual: "secret", Diagnostic: &LocatorDiagnostic{Issue: LocatorMismatch}}}}
	r := h.Record{Task: target.ID, Version: preview.Environment.Version, Limit: 2, Jobs: make([]h.Job, 2), Deadline: time.Now().Add(time.Minute)}
	if err = s.settleHandoff(ctx, &r, run); err != nil || r.Phase != h.Blocked {
		t.Fatal(err, r)
	}
	run.Deployment = &DeploymentEvidence{Version: r.Version}
	if err = s.settleHandoff(ctx, &r, run); err != nil || !r.CanRepair(time.Now()) || strings.Contains(r.Share, "secret") {
		t.Fatal(err, r)
	}
	if r.CanRepair(r.Deadline) {
		t.Fatal("超时仍允许交接")
	}
	if err = s.settleHandoff(ctx, &r, run); err != nil || r.Phase != h.Blocked {
		t.Fatal(err, r)
	}
	r.Failures = nil
	r.Limit = 1
	r.Jobs = append(r.Jobs, h.Job{Member: "dev"})
	if err = s.settleHandoff(ctx, &r, run); err != nil || r.Phase != h.Blocked || !strings.Contains(r.Note, "次数") {
		t.Fatal(err, r)
	}
	r.Jobs = r.Jobs[:2]
	run.Results[0].Diagnostic.Issue = LocatorMissing
	if err = s.settleHandoff(ctx, &r, run); err != nil || r.Phase != h.Blocked {
		t.Fatal(err, r)
	}

	// 已授权时仅对真实业务断言派发一次，恢复后按原任务身份等待新部署。
	b := &handoffFixture{}
	run.Results[0].Diagnostic.Issue = LocatorMismatch
	run.TaskID, run.Start.RequestID = target.ID, "chat-test-handoff_one"
	run.ID = "REQ-" + run.Start.RequestID
	r.Phase, r.Auto, r.Session, r.Project = h.Running, true, "group", p.ID
	r.Environment, r.Requirement, r.Run, r.Proposal = target.EnvironmentID, target.Revision, run.ID, run.Start.RequestID
	r.Jobs = []h.Job{{Member: "dev", Phase: task.Succeeded}, {Member: "tester", Phase: task.Succeeded}}
	if _, err = s.SaveLink(ctx, Link{Kind: Bot, SessionID: r.Session, TaskID: r.Task}); err != nil {
		t.Fatal(err)
	}
	if err = s.repo.save(ctx, runDoc, run.ID, run); err != nil {
		t.Fatal(err)
	}
	allow := func(context.Context, h.Record) bool { return true }
	s.handoffs = handoffRegistry{bridge: b, allow: allow, active: map[string]bool{}}
	if err = s.advanceHandoff(ctx, &r); err != nil || r.Phase != h.Repairing || len(b.sent) != 1 || strings.Contains(b.sent[0], "secret") || !strings.Contains(b.sent[0], run.ID) {
		t.Fatal(err, r, b.sent)
	}
	s.handoffs = handoffRegistry{}
	s.ConnectHandoffs(b, allow)
	until := time.Now().Add(4 * time.Second)
	for {
		current, err := s.Handoff(ctx, h.Command{Action: h.Read, Group: "owner", Session: r.Session, Task: r.Task})
		if err != nil {
			t.Fatal(err)
		}
		if current.Phase == h.Ready {
			s.handoffs.Lock()
			count := len(b.sent)
			s.handoffs.Unlock()
			if count != 1 || current.Run != run.ID || len(current.Jobs) != 3 {
				t.Fatal(count, current)
			}
			break
		}
		if time.Now().After(until) {
			t.Fatal(current)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// TestHandoffCancelOwnership 同一任务的不同入口可并存，只取消明确归属的测试，并等待终态。
func TestHandoffCancelOwnership(t *testing.T) {
	s, _, _, _ := setupService(t)
	ctx := t.Context()
	s.handoffs.active = map[string]bool{}
	r := h.Record{Phase: h.Stopping, Session: "group", Task: "task", Proposal: "chat-test-handoff_owned"}
	r.Run = "REQ-" + r.Proposal
	for _, id := range []string{r.Proposal, "other"} {
		run := Run{ID: "REQ-" + id, TaskID: r.Task, Start: Start{RequestID: id}, Status: Queued}
		if err := s.repo.save(ctx, runDoc, run.ID, run); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []h.Phase{h.Stopping, h.Stopped} {
		if err := s.advanceHandoff(ctx, &r); err != nil || r.Phase != want {
			t.Fatal(err, r)
		}
	}
	for id, want := range map[string]Outcome{r.Run: Canceled, "REQ-other": Queued} {
		if run, err := s.Run(ctx, id); err != nil || run.Status != want {
			t.Fatal(err, run)
		}
	}
}
