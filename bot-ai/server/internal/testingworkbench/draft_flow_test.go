package testingworkbench

import (
	"context"
	"errors"
	"strings"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// navigationDraftModel 为生成验证返回固定结构，故意忽略用户有没有提供路径和按钮。
type navigationDraftModel struct{}

// Mode 声明夹具不需要真实 ACP 或模型账号。
func (navigationDraftModel) Mode() ai.Mode { return ai.ModeHTTP }

// Name 返回测试诊断中使用的模型名称。
func (navigationDraftModel) Name() string { return "导航编排夹具" }

// Stream 把包含路径、语义按钮和地址断言的新用例提案交给真实服务校验。
func (navigationDraftModel) Stream(_ context.Context, _ []ai.Text, emit func(string) error) error {
	return emit(`{
		"name":"导航流程","members":[
			{"case":{"name":"进入页面","steps":[{"name":"访问起始页","phase":"verify","action":"open","value":"/start"}]}},
			{"case":{"name":"点击进入","steps":[{"name":"点击查看详情","phase":"verify","action":"click","locator":"role","role":"button","target":"查看详情"}]}},
			{"case":{"name":"确认页面","steps":[{"name":"核对跳转路径","phase":"verify","action":"url_equals","value":"/details"}]}}
		]
	}`)
}

// TestFlowDraftValidatesEvidenceAndResumes 检查未经证实的提案被保留为待补项，补齐时保留原身份并拒绝迟到重试。
func TestFlowDraftValidatesEvidenceAndResumes(t *testing.T) {
	service, _, project, _ := setupService(t)
	ctx := t.Context()
	service.resolver = func(context.Context, string) (ai.Model, error) { return navigationDraftModel{}, nil }
	incomplete, err := service.GenerateFlowDraft(ctx, DraftRequest{ProjectID: project.ID, Goal: "验证按钮跳转"})
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range incomplete.Draft.Members {
		if member.ID != "" || member.Purpose == "" {
			t.Fatalf("未知页面或定位应明确标为待补项：%+v", member)
		}
	}
	before, err := service.repo.flowCandidates(ctx, project.ID)
	if err != nil || len(before) != 1 {
		t.Fatalf("未知定位不能创建已保存的项目用例：%d，%v", len(before), err)
	}
	const goal = "打开/start，点击「查看详情」，验证跳转到/details。"
	resume := DraftRequest{
		ProjectID: project.ID, Goal: goal, Resume: &DraftRevision{ID: incomplete.ID, Revision: incomplete.Revision},
	}
	saved, err := service.GenerateFlowDraft(ctx, resume)
	if err != nil || saved.ID != incomplete.ID || saved.Revision != incomplete.Revision+1 {
		t.Fatalf("补齐应沿用原编排：%+v，%v", saved, err)
	}
	batches, err := service.plan(ctx, saved, 0)
	if err != nil || len(batches) != 3 || batches[1].Reset || batches[2].Steps[0].Action != URLEquals {
		t.Fatalf("补齐后应可形成顺序试跑计划：%+v，%v", batches, err)
	}
	after, err := service.repo.flowCandidates(ctx, project.ID)
	if err != nil || len(after) != 4 {
		t.Fatalf("编排应原子保存三个新用例：%d，%v", len(after), err)
	}
	for _, asset := range after {
		if asset.Current != nil && !strings.Contains(asset.YAMLSource, "steps:") {
			t.Fatalf("新用例缺少 YAML 恢复副本：%s", asset.ID)
		}
	}
	if _, err := service.GenerateFlowDraft(ctx, resume); !errors.Is(err, ErrConflict) {
		t.Fatalf("旧修订不能重复补齐：%v", err)
	}
	fresh, err := service.GenerateFlowDraft(ctx, DraftRequest{ProjectID: project.ID, Goal: goal})
	if err != nil {
		t.Fatal(err)
	}
	if planned, err := service.plan(ctx, fresh, 0); err != nil || len(planned) != 3 {
		t.Fatalf("无需预先手工保存用例即可生成试跑计划：%+v，%v", planned, err)
	}
}

// TestKnownFlowPathRequiresWholePath 验证证据与相对路径完整匹配，不能从更长路径猜测另一个地址。
func TestKnownFlowPathRequiresWholePath(t *testing.T) {
	if !knownFlowPath("/orders", "打开/orders，再继续。", nil) ||
		knownFlowPath("/orders", "打开/orders/new", nil) ||
		knownFlowPath("/new", "打开/orders/new", nil) ||
		knownFlowPath("/", "打开/orders/new", nil) {
		t.Fatal("页面路径必须完整出现在用户提供的目标中")
	}
}
