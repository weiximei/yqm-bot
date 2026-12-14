package testingworkbench

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// TestRetryBrowserRecoveryConfirmUnknown 验证旧报告必须确认，重复请求复用同一运行，并核对冻结环境。
func TestRetryBrowserRecoveryConfirmUnknown(t *testing.T) {
	service, browser, project, asset := setupService(t)
	ctx := t.Context()
	report := Run{
		ID: newID(), ProjectDirectory: project.Directory,
		Start: Start{ProjectID: project.ID, EnvironmentID: project.Environments[0].ID, AssetID: asset.ID,
			Current: true, Viewport: Desktop, Parameters: map[string]string{"orderId": "original"}},
		Name: asset.Draft.Name, Environment: project.Environments[0], Status: Blocked, Created: time.Now().UTC(),
		Error:   "浏览器运行受阻: Playwright Chromium：未安装",
		Batches: []Batch{{AssetID: asset.ID, Steps: asset.Draft.Steps}},
		Recovery: &BrowserRecovery{ID: newID(), Phase: BrowserRecoveryReady,
			Selection: BrowserChromium, Browser: &BrowserRuntime{Kind: BrowserChromium, Version: "159.0.8154.6"}},
	}
	if err := service.repo.save(ctx, runDoc, report.ID, report); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Retry(ctx, report.ID); !errors.Is(err, ErrInput) {
		t.Fatalf("旧报告应进入恢复流程，不能绕过确认：%v", err)
	}
	if _, err := service.RetryBrowserRecovery(ctx, report.ID, report.Recovery.ID, false); !errors.Is(err, ErrInput) {
		t.Fatalf("业务状态未知应要求确认，即使旧恢复标记里没有确认字段：%v", err)
	}
	browser.release <- struct{}{}
	retried, err := service.RetryBrowserRecovery(ctx, report.ID, report.Recovery.ID, true)
	if err != nil || retried.Previous != report.ID || retried.Environment != report.Environment ||
		retried.Start.Browser != BrowserChromium || !maps.Equal(retried.Start.Parameters, report.Start.Parameters) {
		t.Fatalf("确认后应重放原环境和参数：%+v，%v", retried, err)
	}
	again, err := service.RetryBrowserRecovery(ctx, report.ID, report.Recovery.ID, true)
	if err != nil || again.ID != retried.ID {
		t.Fatalf("相同检测不能重复触发业务步骤：%+v，%v", again, err)
	}
	awaitStatus(t, service, retried.ID, Passed)

	report.ID, report.Recovery.ID = newID(), newID()
	report.Business = BusinessNotStarted
	if err := service.repo.save(ctx, runDoc, report.ID, report); err != nil {
		t.Fatal(err)
	}
	project.Environments[0].URL = "http://127.0.0.1:1235"
	if _, err := service.SaveProject(ctx, project); err != nil {
		t.Fatal(err)
	}
	if _, err := service.RetryBrowserRecovery(ctx, report.ID, report.Recovery.ID, false); !errors.Is(err, ErrInput) || !strings.Contains(err.Error(), "测试环境已经变更") {
		t.Fatalf("环境配置变化时不得静默采用新目标：%v", err)
	}
}

// browserAdviceModel 捕获隔离模型实际收到的输入，再返回固定的纯文本建议。
type browserAdviceModel struct {
	caseDraftModel        // 复用模型接口标识和固定 JSON 返回。
	input          string // 模型收到的结构化用户消息。
}

// Stream 记录实际模型输入并返回预置诊断。
func (m *browserAdviceModel) Stream(ctx context.Context, messages []ai.Text, emit func(string) error) error {
	m.input = messages[len(messages)-1].Body
	return m.caseDraftModel.Stream(ctx, messages, emit)
}

// TestBrowserRecoveryAdviceUsesPublicFacts 核对诊断使用最近检测的模式、分类，排除原报告和运行参数。
func TestBrowserRecoveryAdviceUsesPublicFacts(t *testing.T) {
	service, _, _, _ := setupService(t)
	ctx := t.Context()
	model := &browserAdviceModel{caseDraftModel: caseDraftModel{reply: `{"explanation":"下载未完成","suggestions":["重试下载"]}`}}
	service.resolver = func(context.Context, string) (ai.Model, error) { return model, nil }
	run := Run{
		ID: newID(), Status: Blocked, Created: time.Now().UTC(),
		Start:          Start{BrowserMode: BrowserModeHeaded, Parameters: map[string]string{"orderId": "private-order"}},
		Environment:    Environment{URL: "http://internal.test"},
		Batches:        []Batch{{}},
		BrowserFailure: &BrowserFailure{Issue: BrowserIssueLaunch, Message: "private-first-log"},
		Recovery:       &BrowserRecovery{Phase: BrowserRecoveryFailed, Failure: &BrowserFailure{Issue: BrowserIssueDownload, Message: "private-download-log"}},
	}
	if err := service.repo.save(ctx, runDoc, run.ID, run); err != nil {
		t.Fatal(err)
	}
	advice, err := service.ExplainBrowserRecovery(ctx, run.ID)
	if err != nil || advice.Explanation != "下载未完成" || len(advice.Suggestions) != 1 {
		t.Fatalf("诊断建议未正确回传：%+v，%v", advice, err)
	}
	var input map[string]any
	if err := json.Unmarshal([]byte(model.input), &input); err != nil || len(input) != 3 || input["issue"] != string(BrowserIssueDownload) || input["headed"] != false || input["attempts"] != nil {
		t.Fatal("受限模型应只收到最近一次的脱敏故障分类、模式与候选摘要")
	}
}
