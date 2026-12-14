package testingworkbench

import (
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"github.com/google/uuid"
)

// TestLocatorRepairPreservesNewerDraft 确认人在模型核对时保存的新稿不会被旧结果覆盖。
func TestLocatorRepairPreservesNewerDraft(t *testing.T) {
	service, _, project, asset := setupService(t)
	ctx := t.Context()
	registry := workspace.New(service.repo.db)
	item, err := registry.SaveWorkspace(ctx, workspace.Workspace{ID: uuid.NewString(), Name: "并发修订目录", Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	project.WorkspaceID = &item.ID
	if project, err = service.SaveProject(ctx, project); err != nil {
		t.Fatal(err)
	}
	asset.Draft.Steps = append(asset.Draft.Steps, Step{
		Name: "核对订单", Phase: Verify, Action: Visible, Target: "order.old",
	})
	asset, err = service.SaveAsset(ctx, project.ID, asset, false)
	if err != nil {
		t.Fatal(err)
	}
	run := Run{
		ID: newID(), Start: Start{ProjectID: project.ID}, Status: Failed,
		LocatorRepair: &LocatorRepairReport{State: LocatorRepairPending},
	}
	if err := service.repo.save(ctx, runDoc, run.ID, run); err != nil {
		t.Fatal(err)
	}
	proposal := locatorRepairProposal{
		change:   LocatorRepairChange{AssetID: asset.ID, Before: "order.old", After: "order.new"},
		revision: asset.Revision, stepIndex: 1, step: asset.Draft.Steps[1],
	}
	asset.Draft.Name = "人员刚保存的版本"
	latest, err := service.SaveAsset(ctx, project.ID, asset, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.settleLocatorRepairs(locatorRepairJob{
		run: run, workspaceID: item.ID, workspaceVersion: item.Version,
	}, []locatorRepairProposal{proposal}); err != nil {
		t.Fatal(err)
	}
	var stored Asset
	if err := service.repo.get(ctx, assetDoc, asset.ID, &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Revision != latest.Revision || stored.Draft.Name != latest.Draft.Name || stored.Draft.Steps[1].Target != "order.old" {
		t.Fatalf("旧修订不应覆盖人员刚编辑的草稿，实际 %+v", stored)
	}
	finished, err := service.Run(ctx, run.ID)
	if err != nil || finished.Status != Failed || finished.LocatorRepair.State != LocatorRepairUnresolved || len(finished.LocatorRepair.Changes) != 0 {
		t.Fatalf("保留旧失败报告并登记未应用的修订，实际 %+v，%v", finished, err)
	}
}

// TestPassedLocatorRetestPreservesConcurrentSave 保留自动复测期间人员立即生效的脚本。
func TestPassedLocatorRetestPreservesConcurrentSave(t *testing.T) {
	service, _, project, asset := setupService(t)
	ctx := t.Context()
	asset.Draft.Steps[0].Value = "/repaired"
	revised, err := service.SaveAsset(ctx, project.ID, asset, false)
	if err != nil {
		t.Fatal(err)
	}
	run := Run{
		ID: newID(), Start: Start{ProjectID: project.ID}, Status: Running, Trigger: LocatorRetest,
		RetestedDrafts: []RetestedDraft{{AssetID: revised.ID, Revision: revised.Revision}},
		Batches:        []Batch{{AssetID: revised.ID, Revision: revised.Revision, Steps: revised.Draft.Steps}},
		Results:        []StepResult{{Status: Passed}},
	}
	if err = service.repo.save(ctx, runDoc, run.ID, run); err != nil {
		t.Fatal(err)
	}
	revised.Draft.Steps = append([]Step(nil), revised.Draft.Steps...)
	revised.Draft.Steps[0].Value = "/saved"
	saved, err := service.SaveCurrentAsset(ctx, project.ID, revised)
	if err != nil {
		t.Fatal(err)
	}
	service.finish(run.ID, nil, nil, locatorRepairJob{})
	report := awaitStatus(t, service, run.ID, Passed)
	var active Asset
	if err := service.repo.get(ctx, assetDoc, asset.ID, &active); err != nil {
		t.Fatal(err)
	}
	if len(report.ActivatedDrafts) != 0 || report.Batches[0].Steps[0].Value != "/repaired" ||
		active.Current == nil || active.Current.Revision != saved.Revision || active.Current.Definition.Steps[0].Value != "/saved" {
		t.Fatalf("复测结果或并发保存的脚本未正确保留: %+v %+v", report, active)
	}
}
