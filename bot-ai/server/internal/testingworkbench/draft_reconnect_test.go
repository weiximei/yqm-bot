package testingworkbench

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// reconnectDraftModel 在测试关闭读者前暂停模型响应。
type reconnectDraftModel struct {
	// started 确认已进入模型执行。
	started chan struct{}
	// release 允许模型生成最终结果。
	release chan struct{}
}

// TestTestingModelWaitsForSharedMaintenance 检查起草与资料分析无法绕过公共维护锁，等待取消不调用模型。
func TestTestingModelWaitsForSharedMaintenance(t *testing.T) {
	budget := conversation.NewBudget()
	service, _, project, _ := setupService(t, budget)
	resolved := false
	service.resolver = func(context.Context, string) (ai.Model, error) {
		resolved = true
		return nil, ai.ErrUnavailable
	}
	release := budget.TryMaintenance()
	if release == nil {
		t.Fatal("空闲时应取得公共维护锁")
	}
	defer release()
	draft, cancelDraft := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancelDraft()
	if _, err := service.propose(draft, project.ID, "验证状态", "", "", draftContext{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("起草应可取消额度等待: %v", err)
	}
	analysis, cancelAnalysis := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancelAnalysis()
	if err := service.analysisJSON(analysis, "", "分析资料", "已确认的要求", nil, &struct{}{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("资料分析应可取消额度等待: %v", err)
	}
	if resolved {
		t.Fatal("公共工具维护期间不应解析或启动模型")
	}
}

// Mode 表示无工具能力的固定夹具模型。
func (reconnectDraftModel) Mode() ai.Mode { return ai.ModeHTTP }

// Name 返回草稿夹具名称。
func (reconnectDraftModel) Name() string { return "草稿续接夹具" }

// Stream 模拟浏览器关闭后才返回经校验的草稿。
func (m reconnectDraftModel) Stream(ctx context.Context, _ []ai.Text, emit func(string) error) error {
	close(m.started)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-m.release:
		return emit(`{"name":"断线后保存的草稿","goal":"读取状态","steps":[{"name":"检查状态","phase":"verify","action":"http_status","value":"/","expectedStatus":200}]}`)
	}
}

// TestDraftContinuesAfterDisconnect 验证已受理的草稿在浏览器关闭后继续落库。
func TestDraftContinuesAfterDisconnect(t *testing.T) {
	service, _, project, _ := setupService(t)
	model := reconnectDraftModel{started: make(chan struct{}), release: make(chan struct{})}
	service.resolver = func(context.Context, string) (ai.Model, error) { return model, nil }
	request, cancel := context.WithCancel(t.Context())
	defer cancel()
	returned := make(chan error, 1)
	go func() {
		_, err := service.GenerateCaseDraft(request, CaseDraftRequest{DraftRequest: DraftRequest{
			ProjectID: project.ID, Goal: "读取状态", Module: "测试", RequestID: "reconnect-case",
		}})
		returned <- err
	}()
	select {
	case <-model.started:
	case <-time.After(2 * time.Second):
		t.Fatal("测试草稿未进入模型")
	}
	job, err := service.DraftProgress(project.ID, "reconnect-case")
	if err != nil || job.Status != DraftInProgress || job.Stages[len(job.Stages)-1].Stage != DraftGenerating {
		t.Fatalf("模型阻塞时不可报告后续阶段：%+v %v", job, err)
	}
	if _, err := service.DraftProgress("other-project", "reconnect-case"); !errors.Is(err, ErrMissing) {
		t.Fatalf("其他项目不应读取该进度：%v", err)
	}
	cancel()
	if err := <-returned; !errors.Is(err, context.Canceled) {
		t.Fatalf("关闭页面只取消请求等待: %v", err)
	}
	active, err := service.Snapshot(t.Context())
	if err != nil || !slices.Contains(active.DraftingProjects, project.ID) {
		t.Fatalf("断开后草稿应继续运行: %v", err)
	}
	close(model.release)
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		view, err := service.Snapshot(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(view.Assets, func(asset Asset) bool { return asset.Draft.Name == "断线后保存的草稿" }) {
			job, err := service.DraftProgress(project.ID, "reconnect-case")
			if err == nil && job.Status == DraftSucceeded {
				want := []DraftStage{DraftAccepted, DraftReferencesStage, DraftWaitingModel, DraftGenerating, DraftValidating, DraftSaving}
				for index, stage := range job.Stages {
					if index >= len(want) || want[index] != stage.Stage || (index > 0 && stage.At.Before(job.Stages[index-1].At)) {
						t.Fatalf("阶段顺序或时刻无效：%+v", job.Stages)
					}
				}
				if len(job.Stages) != len(want) || job.Asset == nil || job.Asset.ID == "" {
					t.Fatalf("终态未带回真实草稿：%+v", job)
				}
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("断开后未保存原测试草稿")
}
