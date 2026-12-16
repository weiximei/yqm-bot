package testingworkbench

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// TestStructuredElements 校验双读、重扫保留、并发保存、激活和历史计划隔离。
func TestStructuredElements(t *testing.T) {
	ctx := t.Context()
	s, _, p, _ := setupService(t)
	source, err := s.Elements(ctx, ElementSource{ProjectID: p.ID, ID: "order"}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	source.Text = `schemaVersion: 2
kind: elements
id: order
path: /
elements:
  cancel:
    description: 人工定义 # 不可覆盖
    locators:
      - {type: role, role: button, name: 取消订单}
      - {type: text, value: 取消订单}
`
	view := RecordingSnapshot{Path: "/", Targets: []RecordingTarget{{Step: Step{Locator: RoleName, Role: "button", Target: "取消订单"}, Diagnostic: LocatorDiagnostic{Count: 1, Actionable: true}}}}
	merged, err := mergeScan(source, view)
	if err != nil || !strings.Contains(merged.Text, "人工定义 # 不可覆盖") {
		t.Fatal(merged, err)
	}
	current, err := s.Elements(ctx, merged, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Elements(ctx, merged, true, true); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	raw := `schemaVersion: 2
kind: case
id: cancel
name: 取消
steps:
  - {id: click, name: 点击, phase: verify, action: click, target: '@order.cancel'} # 保留
`
	for _, bad := range []string{raw + "extra: true", raw + strings.Split(raw, "steps:\n")[1], strings.Replace(raw, "kind: case", "kind: flow", 1), strings.Replace(raw, "id: click,", "", 1)} {
		if _, err := parseAssetYAML(Case, bad); err == nil {
			t.Fatal(bad)
		}
	}
	draft, err := parseAssetYAML(Case, raw)
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.SaveAssetYAML(ctx, Asset{ProjectID: p.ID, Kind: Case, Draft: draft}, true, false, AssetYAMLEdit{Text: &raw})
	if err != nil || !strings.Contains(a.YAMLSource, "# 保留") {
		t.Fatal(err, a.YAMLSource)
	}
	if _, err := s.SaveAssetYAML(ctx, Asset{ProjectID: p.ID, Kind: Case, Draft: draft}, true, false, AssetYAMLEdit{Text: &raw}); err == nil {
		t.Fatal("重复 V2 身份")
	}
	first, err := s.plan(ctx, a, currentDefinitionVersion)
	if err != nil {
		t.Fatal(err)
	}
	current.Text = strings.ReplaceAll(current.Text, "取消订单", "取消付款")
	updated, err := s.Elements(ctx, current, true, false)
	if err != nil {
		t.Fatal(err)
	}
	check, err := s.plan(ctx, a, currentDefinitionVersion)
	if err != nil || planDigest(first) != planDigest(check) {
		t.Fatal(err)
	}
	updated, err = s.Elements(ctx, updated, true, true)
	if err != nil || len(updated.References) != 1 {
		t.Fatal(err, updated)
	}
	next, err := s.plan(ctx, a, currentDefinitionVersion)
	if err != nil || next[0].Steps[0].Target != "取消付款" || first[0].Steps[0].Target != "取消订单" {
		t.Fatal(err, next)
	}
	updated.Text = strings.Replace(updated.Text, "cancel:", "other:", 1)
	if _, err = s.Elements(ctx, updated, true, true); err == nil {
		t.Fatal("不应删除已引用的控件")
	}
	if err := s.files.SaveProjectFile(p.Directory, "elements/order.yaml", []byte("# 外改\n"+current.Text)); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Elements(ctx, updated, true, true); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}

// TestDefinitionRecovery 验证多文件中途失败及重启日志回滚，不覆盖后来外改。
func TestDefinitionRecovery(t *testing.T) {
	s, _, p, _ := setupService(t)
	ctx := t.Context()
	files := []sourceChange{{Path: "cases/recovery.yaml", After: "test"}, {Path: "cases/conflict.yaml", Before: "old", Exists: true, After: "new"}}
	if err := s.commitDefinitions(ctx, p, files, nil); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err := s.files.ReadProjectFile(p.Directory, files[0].Path, 100); err == nil {
		t.Fatal("残留文件")
	}
	if err := s.files.SaveProjectFile(p.Directory, files[0].Path, []byte("test")); err != nil {
		t.Fatal(err)
	}
	if err := s.restoreSources(ctx, sourceJournal{p.ID, p.Directory, files[:1]}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.files.ReadProjectFile(p.Directory, files[0].Path, 100); err == nil {
		t.Fatal("恢复失败")
	}
}

// TestPortableRoundTrip 验证来源不带凭据、跨项目重建资产、预检不写入和非法路径拒绝。
func TestPortableRoundTrip(t *testing.T) {
	s, _, p, a := setupService(t)
	ctx := t.Context()
	suite, err := s.SaveCurrentAsset(ctx, p.ID, Asset{Kind: Suite, Draft: Definition{Name: "套件", Members: []Member{{ID: a.ID}}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.SaveRule(ctx, Rule{Name: "定时", Trigger: Schedule, Enabled: true, Interval: 10, Start: Start{ProjectID: p.ID, EnvironmentID: p.Environments[0].ID, AssetID: suite.ID, Viewport: Desktop, Parameters: map[string]string{"data": "private-value"}}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.ExchangeDefinitions(ctx, DefinitionExchange{ProjectID: p.ID})
	if err != nil || strings.Contains(out.Text, "private-value") || strings.Contains(out.Text, "127.0.0.1") {
		t.Fatal(out, err)
	}
	target, err := s.SaveProject(ctx, Project{Name: "另一个项目", Environments: []Environment{{Name: "目标", URL: "http://localhost:6789"}}})
	if err != nil {
		t.Fatal(err)
	}
	in := DefinitionExchange{ProjectID: target.ID, EnvironmentID: target.Environments[0].ID, Text: out.Text}
	preview, err := s.ExchangeDefinitions(ctx, in)
	if err != nil {
		t.Fatal(err, out.Text)
	}
	if items, _ := s.repo.projectAssets(ctx, target.ID); len(items) != 0 {
		t.Fatal(items)
	}
	in.Token = preview.Token
	changed := in
	changed.Text += "\n"
	if _, err := s.ExchangeDefinitions(ctx, changed); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if _, err := s.ExchangeDefinitions(ctx, in); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ExchangeDefinitions(ctx, in); !errors.Is(err, ErrConflict) {
		t.Fatal("重复确认不应创建第二批", err)
	}
	if items, _ := s.repo.projectAssets(ctx, target.ID); len(items) != 2 {
		t.Fatal(items)
	}
	rules, _ := list[Rule](ctx, s.repo, ruleDoc, -1)
	for _, r := range rules {
		if r.Start.ProjectID == target.ID && r.Enabled {
			t.Fatal("导入不允许自动启用")
		}
	}
	in.Token = ""
	in.Text = strings.Replace(in.Text, "cases/", "../", 1)
	if _, err := s.ExchangeDefinitions(ctx, in); err == nil {
		t.Fatal("越界路径")
	}
}

// TestRuleEvidenceAfterCleanup 对断言缺失、清理失败和中断一律不计算通过。
func TestRuleEvidenceAfterCleanup(t *testing.T) {
	entry := Acceptance{Evidence: []AssertionResultRef{{Batch: 1, Index: 0}}}
	run := Run{Status: Passed, Batches: []Batch{{Reset: true, Steps: []Step{{Phase: Cleanup}}}, {Steps: []Step{{Phase: Verify}}}}, Results: []StepResult{{Batch: 1, Status: Passed}}}
	if ruleOutcome(run, entry) != Blocked {
		t.Fatal("漏记清理结果")
	}
	run.Results = append(run.Results, StepResult{Status: Passed})
	if ruleOutcome(run, entry) != Passed {
		t.Fatal("未识别断言")
	}
	run.Results[1].Status = Failed
	if ruleOutcome(run, entry) != Blocked {
		t.Fatal("清理失败")
	}
	run.Status = Interrupted
	run.Finished = new(time.Time)
	if ruleOutcome(run, entry) == Passed {
		t.Fatal("中断")
	}
}

// limitedRunner 模拟无法提供目标能力的执行器。
type limitedRunner struct{ markedRunner }

// CheckPlan 拒绝所有浏览器操作以核对能力边界。
func (limitedRunner) CheckPlan(Run) error { return errors.New("步骤 1 缺少浏览器能力") }

// TestExplicitRunnerCapability 确认能力缺失不会降级成默认浏览器。
func TestExplicitRunnerCapability(t *testing.T) {
	s, _, p, a := setupService(t)
	s.runners.runners[testRunnerAlternate] = limitedRunner{markedRunner(testRunnerAlternate)}
	s.runners.defaultKind = testRunnerAlternate
	_, err := s.StartRun(t.Context(), Start{ProjectID: p.ID, EnvironmentID: p.Environments[0].ID, AssetID: a.ID, Viewport: Desktop, Version: 1}, "")
	if !errors.Is(err, ErrInput) || !strings.Contains(err.Error(), "缺少浏览器能力") {
		t.Fatal(err)
	}
}

// TestEvidenceScope 直接用隔离库核对输入组、业务预期和部署切换，旧证据不跨范围。
func TestEvidenceScope(t *testing.T) {
	s, _, p, _ := setupService(t)
	ctx := t.Context()
	task := DevelopmentTask{ID: "task", ProjectID: p.ID}
	env := p.Environments[0]
	now := time.Now().UTC()
	var items []TaskAcceptanceItem
	for i, id := range []string{"a", "b"} {
		entry := Acceptance{Digest: "snapshot", Included: true, Requirement: Requirement{ID: id, Expected: "库存恢复"}, Evidence: []AssertionResultRef{{}}}
		items = append(items, TaskAcceptanceItem{Acceptance: entry, covered: true, Parameters: []string{"product"}})
		run := Run{ID: id, TaskID: task.ID, Environment: env, Deployment: &DeploymentEvidence{Version: env.Version}, Created: now.Add(time.Duration(i) * time.Second), Finished: &now, Status: Passed,
			Start:      Start{ProjectID: p.ID, EnvironmentID: env.ID, Parameters: map[string]string{"product": id}},
			Acceptance: []Acceptance{entry}, Batches: []Batch{{Reset: true, Steps: []Step{{Phase: Verify}}}}, Results: []StepResult{{Status: Passed}}}
		if err := s.repo.save(ctx, runDoc, id, run); err != nil {
			t.Fatal(err)
		}
	}
	// 参数不同，不能把商品 a 的报告合并为商品 b 的通过证据。
	preview := TaskAcceptance{Environment: env, Items: items}
	if err := s.summarize(ctx, task, &preview); err != nil || preview.Summary.Passed != 1 || preview.Items[1].LastRun != "b" {
		t.Fatal(err, preview)
	}
	items[0].Parameters = nil
	items[1].Requirement.Expected = "新预期"
	preview = TaskAcceptance{Environment: env, Items: items}
	if err := s.summarize(ctx, task, &preview); err != nil || preview.Summary.Passed != 1 || preview.Items[0].LastRun != "a" || preview.Items[1].Outcome != "" {
		t.Fatal(err, preview)
	}
	env.Version = "2"
	preview = TaskAcceptance{Environment: env, Items: items}
	if err := s.summarize(ctx, task, &preview); err != nil || preview.Summary.Passed != 0 || preview.Items[0].LastRun != "" {
		t.Fatal(err, preview)
	}
}

// TestMissingSource 拒绝使用删除前的指纹覆盖磁盘，重读后允许显式恢复。
func TestMissingSource(t *testing.T) {
	s, _, p, a := setupService(t)
	ctx := t.Context()
	prev, err := s.ReadAssetYAML(ctx, p.ID, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.files.RemoveProjectFile(p.Directory, assetSourcePath(a)); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveAssetYAML(ctx, a, true, false, AssetYAMLEdit{Fingerprint: prev.Fingerprint}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	next, err := s.ReadAssetYAML(ctx, p.ID, a.ID)
	if err != nil || !next.Changed || next.Text != prev.Text {
		t.Fatal(next, err)
	}
	if _, err = s.SaveAssetYAML(ctx, a, true, false, AssetYAMLEdit{Fingerprint: next.Fingerprint}); err != nil {
		t.Fatal(err)
	}
}
