package testingworkbench

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/projectfs"
)

// testRunnerAlternate 是仅供测试的第二种策略，用来核对调度和历史兼容。
const testRunnerAlternate RunnerKind = "fixture-alternate"

// testRunnerMissing 模拟历史报告对应的策略已卸载。
const testRunnerMissing RunnerKind = "fixture-missing"

// markedRunner 只实现 Runner，将不同执行器的身份写进夹具步骤和取证结果。
type markedRunner RunnerKind

// Execute 结束单步夹具计划，报告实际进入的执行器。
func (r markedRunner) Execute(_ context.Context, _ Run, emit func(ExecutionUpdate) error) error {
	return emit(ExecutionUpdate{Step: &StepResult{Status: Passed, Actual: string(r), Artifact: "0-0.png"}})
}

// Artifact 返回读取证据的策略标记，以核对取证和执行选中同一实现。
func (r markedRunner) Artifact(_ Run, _ string) ([]byte, error) { return []byte(r), nil }

// TestRunnerSelectionKeepsYAMLAndFrozenEngine 验证只有执行能力的策略仍可保存 YAML，
// 更换默认引擎后复测和取证继续使用冻结引擎，旧报告则回退到 Playwright。
func TestRunnerSelectionKeepsYAMLAndFrozenEngine(t *testing.T) {
	ctx := t.Context()
	dataDir := t.TempDir()
	db, err := sqlite.Open(ctx, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	files := projectfs.New(dataDir)
	repo := NewRepository(db)
	builders := map[RunnerKind]RunnerBuilder{
		RunnerPlaywright:    func() Runner { return markedRunner(RunnerPlaywright) },
		testRunnerAlternate: func() Runner { return markedRunner(testRunnerAlternate) },
	}
	// openService 用相同数据目录重开服务，模拟执行器默认配置变化。
	openService := func(defaultKind RunnerKind) *Service {
		t.Helper()
		runners, err := NewRunnerFactory(defaultKind, builders)
		if err != nil {
			t.Fatal(err)
		}
		service, err := New(ctx, repo, files, runners, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(service.Close)
		return service
	}

	service := openService(testRunnerAlternate)
	project, err := service.SaveProject(ctx, Project{Name: "执行策略", Environments: []Environment{{Name: "QA", URL: "http://127.0.0.1:1234"}}})
	if err != nil {
		t.Fatal(err)
	}
	asset, err := service.SaveCurrentAsset(ctx, project.ID, Asset{Kind: Case, Draft: Definition{
		Name: "独立 YAML", Steps: []Step{{Name: "打开页面", Phase: Verify, Action: Open, Value: "/"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	source, err := files.ReadProjectFile(project.Directory, assetSourcePath(asset), 4096)
	if err != nil || !strings.Contains(string(source), "独立 YAML") {
		t.Fatalf("执行策略无文件接口时仍应落盘 YAML：%q %v", source, err)
	}
	run, err := service.StartRun(ctx, Start{
		ProjectID: project.ID, EnvironmentID: project.Environments[0].ID, AssetID: asset.ID, Current: true, Viewport: Desktop,
	}, "")
	if err != nil || run.RunnerKind != testRunnerAlternate {
		t.Fatalf("新运行应选择并冻结配置的执行器：%q %v", run.RunnerKind, err)
	}
	prior := awaitStatus(t, service, run.ID, Passed)
	if prior.Results[0].Actual != string(testRunnerAlternate) {
		t.Fatalf("新运行进入了错误的执行器：%+v", prior.Results)
	}
	service.Close()

	reopened := openService(RunnerPlaywright)
	artifact, err := reopened.Artifact(ctx, prior.ID, "0-0.png")
	if err != nil || string(artifact) != string(testRunnerAlternate) {
		t.Fatalf("取证应使用原执行器：%q %v", artifact, err)
	}
	retest, err := reopened.Retry(ctx, prior.ID)
	if err != nil || retest.RunnerKind != testRunnerAlternate {
		t.Fatalf("切换默认后，复测应冻结原执行器：%q %v", retest.RunnerKind, err)
	}
	again := awaitStatus(t, reopened, retest.ID, Passed)
	if again.Results[0].Actual != string(testRunnerAlternate) {
		t.Fatalf("复测进入了错误的执行器：%+v", again.Results)
	}

	legacy := prior
	legacy.ID, legacy.RunnerKind = "legacy-runner-report", ""
	if err := repo.save(ctx, runDoc, legacy.ID, legacy); err != nil {
		t.Fatal(err)
	}
	legacyRetry, err := reopened.Retry(ctx, legacy.ID)
	if err != nil || legacyRetry.RunnerKind != RunnerPlaywright {
		t.Fatalf("旧报告续跑应固定为 Playwright：%q %v", legacyRetry.RunnerKind, err)
	}
	old := awaitStatus(t, reopened, legacyRetry.ID, Passed)
	if old.Results[0].Actual != string(RunnerPlaywright) {
		t.Fatalf("旧报告续跑进入了错误的执行器：%+v", old.Results)
	}

	unavailable := prior
	unavailable.ID, unavailable.RunnerKind = "missing-runner-report", testRunnerMissing
	if err := repo.save(ctx, runDoc, unavailable.ID, unavailable); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.Retry(ctx, unavailable.ID); !errors.Is(err, ErrInput) {
		t.Fatalf("已卸载的执行器不得被默认实现替换：%v", err)
	}
}

// TestAssetSaveFailsWhenYAMLIsUnavailable 检查文件写入失败时服务不会只登记 SQLite 资产。
func TestAssetSaveFailsWhenYAMLIsUnavailable(t *testing.T) {
	service, _, project, first := setupService(t)
	files := service.files.(*projectfs.Store)
	root, err := files.OpenProject(project.Directory, false)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	// 在隔离测试目录中用普通文件挡住新编排源文件所需的父目录。
	if err := os.WriteFile(filepath.Join(root.Name(), "flows"), []byte("占用"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err := service.SaveAsset(ctx, project.ID, Asset{Kind: Flow, Draft: Definition{
		Name: "不可登记的编排", Members: []Member{{ID: first.ID}},
	}}, false); err == nil {
		t.Fatal("写入 YAML 失败时不得报告保存成功")
	}
	snapshot, err := service.Snapshot(ctx)
	if err != nil || len(snapshot.Assets) != 1 || snapshot.Assets[0].ID != first.ID {
		t.Fatalf("仅保留已有资产：%+v %v", snapshot.Assets, err)
	}
}
