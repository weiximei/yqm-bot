package testingworkbench

import (
	"context"
	"errors"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/projectfs"
)

// TestMissingModelDoesNotStopLinkedTask 验证连接未配置时后台单独结算失败，人员仍可以维护用例。
func TestMissingModelDoesNotStopLinkedTask(t *testing.T) {
	ctx := t.Context()
	dataDir := t.TempDir()
	db, err := sqlite.Open(ctx, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	runners, err := NewRunnerFactory(RunnerPlaywright, map[RunnerKind]RunnerBuilder{
		RunnerPlaywright: func() Runner { return fakeBrowser{} },
	})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(ctx, NewRepository(db), projectfs.New(dataDir), runners, func(context.Context, string) (ai.Model, error) { return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.SaveProject(ctx, Project{Name: "外部项目", Kind: ProjectExternal, Environments: []Environment{{Name: "QA", URL: "http://127.0.0.1/#/login"}}})
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.SaveTask(ctx, DevelopmentTask{ProjectID: p.ID, EnvironmentID: p.Environments[0].ID, Name: "共享任务"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveLink(ctx, Link{Kind: Bot, SessionID: "test-bot", TaskID: task.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddRequirement(ctx, task.ID, Bot, "test-bot", "验收示例", "登录页显示标签"); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if err := s.repo.get(ctx, taskDoc, task.ID, &task); err != nil {
			t.Fatal(err)
		}
		if task.Requirements[0].Coverage == CoverageFailed {
			if _, err := s.SaveAsset(ctx, p.ID, Asset{Kind: Case, Draft: Definition{Name: "人工保留的用例"}}, false); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("缺少模型时规则未结算为可重试的失败")
}

// TestTerminalCollectionWindow 验证迟到的终端事件按实际提交时间处理，不会在恢复后补采。
func TestTerminalCollectionWindow(t *testing.T) {
	s, _, project, _ := setupService(t)
	ctx := t.Context()
	task, err := s.SaveTask(ctx, DevelopmentTask{ProjectID: project.ID, EnvironmentID: project.Environments[0].ID, Name: "终端验收"})
	if err != nil {
		t.Fatal(err)
	}
	link, err := s.SaveLink(ctx, Link{Kind: Terminal, SessionID: "native-session", TaskID: task.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetAutoCollect(ctx, false); err != nil {
		t.Fatal(err)
	}
	beforeResume := time.Now().UTC()
	if err = s.SetAutoCollect(ctx, true); err != nil {
		t.Fatal(err)
	}
	link.Disabled = true
	if _, err = s.SaveLink(ctx, link); err != nil {
		t.Fatal(err)
	}
	whileWindowOff := time.Now().UTC()
	link.Disabled = false
	if _, err = s.SaveLink(ctx, link); err != nil {
		t.Fatal(err)
	}
	for id, submitted := range map[string]time.Time{"global-off": beforeResume, "window-off": whileWindowOff, "missing-time": {}, "fresh": time.Now().UTC()} {
		if err := s.CaptureTerminal(ctx, link.SessionID, id, "验收规则：订单展示支付状态", submitted, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.repo.get(ctx, taskDoc, task.ID, &task); err != nil {
		t.Fatal(err)
	}
	if len(task.Requirements) != 1 || task.Requirements[0].ID != "fresh" || task.Revision != 1 {
		t.Fatalf("无效期间的归档进入任务: %+v", task.Requirements)
	}
}

// TestLateCoverageRetainsProposal 验证后台旧结果仍有只读提案证据，不覆写现行人工选择。
func TestLateCoverageRetainsProposal(t *testing.T) {
	s, _, project, asset := setupService(t)
	ctx := t.Context()
	task, err := s.SaveTask(ctx, DevelopmentTask{ProjectID: project.ID, EnvironmentID: project.Environments[0].ID, Name: "规则修订"})
	if err != nil {
		t.Fatal(err)
	}
	old := Requirement{ID: "rule", Kind: Bot, SessionID: "bot", Expected: "旧预期", Coverage: CoveragePending, CoverageRevision: 1}
	current := old
	current.Expected, current.CoverageRevision, current.Coverage, current.AssetID = "人工确认的新预期", 2, CoverageExisting, asset.ID
	task.Revision, task.Requirements = 2, []Requirement{current}
	if err := s.repo.save(ctx, taskDoc, task.ID, task); err != nil {
		t.Fatal(err)
	}
	proposal := Asset{ID: newID(), ProjectID: project.ID, Kind: Case, Revision: 1, Draft: Definition{Name: "晚到的模型提案", Goal: old.Expected}}
	if err := s.settleCoverage(coverageJob{taskID: task.ID, projectID: project.ID, requirement: old}, coverageResult{status: CoverageDraft, asset: proposal.ID, draft: proposal}); err != nil {
		t.Fatal(err)
	}
	if err := s.repo.get(ctx, taskDoc, task.ID, &task); err != nil {
		t.Fatal(err)
	}
	rule := task.Requirements[0]
	if rule.Expected != current.Expected || rule.AssetID != asset.ID || len(rule.Attempts) != 1 || rule.Attempts[0].State != CoverageAttemptStale {
		t.Fatalf("后台覆盖了人工结果：%+v", rule)
	}
	detail, err := s.CoverageAttemptDetail(ctx, task.ID, rule.Attempts[0].ID)
	if err != nil || detail.Proposal == nil || detail.Proposal.Name != proposal.Draft.Name || detail.RuleRevision != 1 {
		t.Fatalf("缺少旧版提案：%+v %v", detail, err)
	}
	var unused Asset
	if err := s.repo.get(ctx, assetDoc, proposal.ID, &unused); !errors.Is(err, ErrMissing) {
		t.Fatal("旧提案进入了当前资产", err)
	}
}
