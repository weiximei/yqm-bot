package testingworkbench

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// caseDraftModel 返回指定的普通提案或字段补丁，可在响应前等待测试放行。
type caseDraftModel struct {
	reply   string        // 模型的完整 JSON。
	started chan struct{} // 有值时报告实际进入模型。
	release chan struct{} // 有值时等待测试允许返回。
}

// Mode 声明夹具不调用工具。
func (caseDraftModel) Mode() ai.Mode { return ai.ModeHTTP }

// Name 返回测试诊断名称。
func (caseDraftModel) Name() string { return "单用例补齐夹具" }

// Stream 返回本轮预置 JSON 并支持受控阻塞。
func (m caseDraftModel) Stream(ctx context.Context, _ []ai.Text, emit func(string) error) error {
	if m.started != nil {
		close(m.started)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-m.release:
		}
	}
	return emit(m.reply)
}

// caseGapProposal 提供已确认的页面步骤，以及缺少两项的同一断言。
const caseGapProposal = `{"name":"核对订单","goal":"验证订单状态","steps":[
	{"name":"打开订单","phase":"verify","action":"open","value":"/orders"},
	{"name":"核对状态","phase":"verify","action":"text_equals","target":"","value":""}]}`

// TestCaseDraftOnlyAppliesConfirmedMissingFields 验证逐项补齐只改缺项，保留已确认步骤、注释和 ID。
func TestCaseDraftOnlyAppliesConfirmedMissingFields(t *testing.T) {
	s, _, project, _ := setupService(t)
	ctx := t.Context()
	reply := caseGapProposal
	s.resolver = func(context.Context, string) (ai.Model, error) { return caseDraftModel{reply: reply}, nil }
	first, err := s.GenerateCaseDraft(ctx, CaseDraftRequest{
		DraftRequest: DraftRequest{ProjectID: project.ID, Goal: "验证订单状态", RequestID: "case-first"},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantGaps := []CaseDraftGap{{Step: 2, Field: CaseDraftTarget}, {Step: 2, Field: CaseDraftExpected}}
	if !reflect.DeepEqual(first.DraftGaps, wantGaps) {
		t.Fatalf("缺项不正确：%+v", first.DraftGaps)
	}
	if _, err := s.plan(ctx, first, 0); !errors.Is(err, ErrInput) {
		t.Fatalf("待补用例不能试跑：%v", err)
	}
	read, err := s.ReadAssetYAML(ctx, project.ID, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	source := "# 已确认的测试前置\n" + read.Text
	first, err = s.SaveAssetYAML(ctx, first, false, false, AssetYAMLEdit{Text: &source, Fingerprint: read.Fingerprint, StepOrder: []int{0, 1}})
	if err != nil {
		t.Fatal(err)
	}
	ref := &DraftRevision{ID: first.ID, Revision: first.Revision}
	reply = `{"updates":[{"step":1,"field":"path","value":"/别的页面"}]}`
	if _, err := s.GenerateCaseDraft(ctx, CaseDraftRequest{
		DraftRequest: DraftRequest{ProjectID: project.ID, RequestID: "case-invalid-model", Resume: ref},
		CaseAnswers:  []CaseDraftAnswer{{CaseDraftGap: wantGaps[0], Value: "order.status"}},
	}); !errors.Is(err, ErrInput) {
		t.Fatalf("不应接受未确认的模型补丁：%v", err)
	}
	view, err := s.DraftProgress(project.ID, "case-invalid-model")
	if err != nil || view.Status != DraftFailed || view.Stages[len(view.Stages)-1].Stage != DraftValidating {
		t.Fatalf("失败应保留实际校验阶段：%+v %v", view, err)
	}
	reply = `{"updates":[{"step":2,"field":"target","value":"order.status"}]}`
	second, err := s.GenerateCaseDraft(ctx, CaseDraftRequest{
		DraftRequest: DraftRequest{ProjectID: project.ID, Resume: ref},
		CaseAnswers:  []CaseDraftAnswer{{CaseDraftGap: wantGaps[0], Value: "order.status"}},
	})
	if err != nil || !reflect.DeepEqual(second.DraftGaps, wantGaps[1:]) {
		t.Fatalf("部分补齐应保留其他缺项：%+v %v", second.DraftGaps, err)
	}
	reply = `{"updates":[{"step":2,"field":"expected_text","value":"待付款"}]}`
	last, err := s.GenerateCaseDraft(ctx, CaseDraftRequest{
		DraftRequest: DraftRequest{ProjectID: project.ID, Resume: &DraftRevision{ID: second.ID, Revision: second.Revision}},
		CaseAnswers:  []CaseDraftAnswer{{CaseDraftGap: wantGaps[1], Value: "待付款"}},
	})
	if err != nil || last.ID != first.ID || last.Revision != first.Revision+2 || len(last.DraftGaps) != 0 ||
		!reflect.DeepEqual(last.Draft.Steps[0], first.Draft.Steps[0]) ||
		last.Draft.Steps[1].Target != "order.status" || last.Draft.Steps[1].Value != "待付款" ||
		!strings.Contains(last.YAMLSource, "# 已确认的测试前置") {
		t.Fatalf("补齐后没有保留既有内容：%+v %v", last, err)
	}
	if _, err := s.plan(ctx, last, 0); err != nil {
		t.Fatalf("补齐后应可试跑：%v", err)
	}
}

// TestCaseResumeRejectsConcurrentEdit 验证模型已开始后保存的人工编辑不会被较旧补丁覆盖。
func TestCaseResumeRejectsConcurrentEdit(t *testing.T) {
	s, _, project, _ := setupService(t)
	ctx := t.Context()
	model := caseDraftModel{reply: caseGapProposal}
	s.resolver = func(context.Context, string) (ai.Model, error) { return model, nil }
	first, err := s.GenerateCaseDraft(ctx, CaseDraftRequest{
		DraftRequest: DraftRequest{ProjectID: project.ID, Goal: "核对订单"},
	})
	if err != nil {
		t.Fatal(err)
	}
	model = caseDraftModel{
		reply:   `{"updates":[{"step":2,"field":"target","value":"order.status"}]}`,
		started: make(chan struct{}), release: make(chan struct{}),
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.GenerateCaseDraft(ctx, CaseDraftRequest{
			DraftRequest: DraftRequest{
				ProjectID: project.ID, RequestID: "case-old-revision", Resume: &DraftRevision{ID: first.ID, Revision: first.Revision},
			},
			CaseAnswers: []CaseDraftAnswer{{CaseDraftGap: first.DraftGaps[0], Value: "order.status"}},
		})
		done <- err
	}()
	select {
	case <-model.started:
	case <-time.After(2 * time.Second):
		close(model.release)
		t.Fatal("模型未启动")
	}
	manual := first
	manual.Draft.Steps[0].Name = "人工确认的打开步骤"
	saved, err := s.SaveAsset(ctx, project.ID, manual, false)
	close(model.release)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, ErrConflict) {
		t.Fatalf("迟到补丁应因修订变化被拒绝：%v", err)
	}
	var got Asset
	if err := s.repo.get(ctx, assetDoc, first.ID, &got); err != nil || !reflect.DeepEqual(saved.Draft, got.Draft) {
		t.Fatalf("迟到补丁覆盖了人工草稿：%+v %v", got, err)
	}
}

// TestEmptyCaseCanGenerateSteps 验证信息不足而没有步骤的用例可保留身份后重新生成步骤。
func TestEmptyCaseCanGenerateSteps(t *testing.T) {
	s, _, project, _ := setupService(t)
	ctx := t.Context()
	reply := "{\"name\":\"待补用例\",\"steps\":[]}"
	s.resolver = func(context.Context, string) (ai.Model, error) { return caseDraftModel{reply: reply}, nil }
	first, err := s.GenerateCaseDraft(ctx, CaseDraftRequest{
		DraftRequest: DraftRequest{ProjectID: project.ID, Goal: "访问订单页面"},
	})
	if err != nil || !reflect.DeepEqual(first.DraftGaps, []CaseDraftGap{{Field: CaseDraftSteps}}) {
		t.Fatalf("空用例缺少可恢复信息：%+v %v", first, err)
	}
	reply = "{\"name\":\"新提案\",\"steps\":[{\"name\":\"打开订单\",\"phase\":\"verify\",\"action\":\"open\",\"value\":\"/orders\"}]}"
	last, err := s.GenerateCaseDraft(ctx, CaseDraftRequest{
		DraftRequest: DraftRequest{
			ProjectID: project.ID, Goal: first.Draft.Goal, Resume: &DraftRevision{ID: first.ID, Revision: first.Revision},
		},
		CaseAnswers: []CaseDraftAnswer{{CaseDraftGap: first.DraftGaps[0], Value: "打开 /orders 并观察订单页面"}},
	})
	if err != nil || last.ID != first.ID || last.Draft.Name != first.Draft.Name ||
		len(last.DraftGaps) != 0 || len(last.Draft.Steps) != 1 || last.Draft.Steps[0].Value != "/orders" {
		t.Fatalf("空用例没有按同一草稿保存步骤：%+v %v", last, err)
	}
}
