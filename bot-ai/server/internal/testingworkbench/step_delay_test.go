package testingworkbench

import (
	"errors"
	"strings"
	"testing"
)

// TestStepDelaySnapshots 检查 YAML 默认值、手动覆盖、启动幂等和冻结速度复测。
func TestStepDelaySnapshots(t *testing.T) {
	service, browser, project, asset := setupService(t)
	ctx := t.Context()
	yaml := "schemaVersion: 1\nname: 慢速演示\nstepDelayMs: 2000 # 保留现场\nsteps:\n  - {name: 打开, phase: verify, action: open, value: /}\n"
	preview, err := PreviewAssetYAML(AssetYAMLForm{Kind: Case, Text: yaml})
	if err != nil {
		t.Fatal(err)
	}
	asset.Draft = preview.Draft
	asset, err = service.SaveAssetYAML(ctx, asset, true, false, AssetYAMLEdit{Text: &yaml})
	if err != nil || !strings.Contains(asset.YAMLSource, "stepDelayMs: 2000 # 保留现场") {
		t.Fatalf("YAML 速度或注释未保存：%v，%s", err, asset.YAMLSource)
	}
	start := Start{ProjectID: project.ID, EnvironmentID: project.Environments[0].ID, AssetID: asset.ID, Current: true, Viewport: Desktop, RequestID: "delay-first"}
	inherited, err := service.StartRun(ctx, start, "")
	if err != nil || inherited.StepDelayMS != StepDelayTwoSeconds {
		t.Fatalf("当前定义应采用 YAML 速度：%+v，%v", inherited, err)
	}
	normal := StepDelayNormal
	start.StepDelayMS = &normal
	if _, err = service.StartRun(ctx, start, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("同一请求 ID 不允许改变速度：%v", err)
	}
	start.RequestID = "delay-second"
	overridden, err := service.StartRun(ctx, start, "")
	if err != nil || overridden.StepDelayMS != StepDelayNormal || overridden.Start.StepDelayMS == nil {
		t.Fatalf("显式原速应覆盖 YAML 有效值：%+v，%v", overridden, err)
	}
	repeated, err := service.StartRun(ctx, start, "")
	if err != nil || repeated.ID != overridden.ID {
		t.Fatalf("相同速度应重用同一运行：%s，%v", repeated.ID, err)
	}
	browser.release <- struct{}{}
	browser.release <- struct{}{}
	awaitStatus(t, service, inherited.ID, Passed)
	awaitStatus(t, service, overridden.ID, Passed)
	asset.Draft.StepDelayMS = &normal
	if _, err := service.SaveCurrentAsset(ctx, project.ID, asset); err != nil {
		t.Fatal(err)
	}
	browser.release <- struct{}{}
	retry, err := service.Retry(ctx, inherited.ID)
	if err != nil || retry.StepDelayMS != StepDelayTwoSeconds {
		t.Fatalf("原版本复测应保留本轮速度：%+v，%v", retry, err)
	}
	awaitStatus(t, service, retry.ID, Passed)
	for _, invalidDelay := range []StepDelay{-1, 500, 3000} {
		start.RequestID, start.StepDelayMS = "", &invalidDelay
		if _, err := service.StartRun(ctx, start, ""); !errors.Is(err, ErrInput) {
			t.Fatalf("不支持的时长 %d 应被拒绝：%v", invalidDelay, err)
		}
	}
	if _, err := PreviewAssetYAML(AssetYAMLForm{Kind: Flow, Text: "schemaVersion: 1\nname: 流程\nstepDelayMs: 3000\nmembers: []\n"}); !errors.Is(err, ErrInput) {
		t.Fatalf("编排 YAML 应拒绝越界时长：%v", err)
	}
}

// TestHeadedBrowserChoiceSnapshots 核对本机窗口的手动运行、启动幂等与原报告复测。
func TestHeadedBrowserChoiceSnapshots(t *testing.T) {
	service, browser, project, asset := setupService(t)
	ctx := t.Context()
	start := Start{
		ProjectID: project.ID, EnvironmentID: project.Environments[0].ID, AssetID: asset.ID,
		Current: true, Viewport: Desktop, BrowserMode: BrowserModeHeaded, Browser: BrowserEdge, RequestID: "headed-demo",
	}
	run, err := service.StartRun(ctx, start, "")
	if err != nil || run.Start.BrowserMode != BrowserModeHeaded || run.Start.Browser != BrowserEdge {
		t.Fatalf("应冻结有界面浏览器：%+v，%v", run.Start, err)
	}
	start.BrowserMode = BrowserModeHeadless
	if _, err = service.StartRun(ctx, start, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("同一请求不允许改变浏览器显示方式：%v", err)
	}
	start.BrowserMode, start.Browser = BrowserModeHeaded, BrowserChrome
	if _, err = service.StartRun(ctx, start, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("同一请求不允许改变浏览器渠道：%v", err)
	}
	browser.release <- struct{}{}
	awaitStatus(t, service, run.ID, Passed)
	browser.release <- struct{}{}
	retry, err := service.Retry(ctx, run.ID)
	if err != nil || retry.Start.BrowserMode != BrowserModeHeaded || retry.Start.Browser != BrowserEdge {
		t.Fatalf("复测应保持有界面浏览器：%+v，%v", retry.Start, err)
	}
	awaitStatus(t, service, retry.ID, Passed)
	start.RequestID, start.BrowserMode = "", BrowserMode("unexpected")
	if _, err = service.StartRun(ctx, start, ""); !errors.Is(err, ErrInput) {
		t.Fatalf("未知显示方式应被拒绝：%v", err)
	}
	start.BrowserMode = BrowserModeHeadless
	start.Browser = BrowserSelection("unexpected")
	if _, err = service.StartRun(ctx, start, ""); !errors.Is(err, ErrInput) {
		t.Fatalf("未知浏览器应被拒绝：%v", err)
	}
	start.Browser = BrowserAuto
	browser.release <- struct{}{}
	headless, err := service.StartRun(ctx, start, "")
	if err != nil || headless.Start.BrowserMode != "" {
		t.Fatalf("后台选项应沿用兼容默认值：%+v，%v", headless.Start, err)
	}
	awaitStatus(t, service, headless.ID, Passed)
}
