package testingworkbench

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// TestCaseDraftData 检查只推荐唯一完整覆盖，部分覆盖接续准备输出与文件环境。
func TestCaseDraftData(t *testing.T) {
	s, _, project, _ := setupService(t)
	ctx := t.Context()
	prepare, err := s.SaveCurrentAsset(ctx, project.ID, Asset{Kind: Case, Draft: Definition{
		Name: "准备订单", Goal: "创建待付款订单",
		Steps: []Step{
			{Name: "打开测试入口", Phase: Prepare, Action: Open, Value: "/orders"},
			{Name: "读取本轮订单", Phase: Prepare, Action: Read, Target: "latest", Output: "orderId"},
			{Name: "核查原步骤", Phase: Verify, Action: Visible, Target: "result"},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	request := CaseDraftRequest{DraftRequest: DraftRequest{ProjectID: project.ID, Goal: prepare.Draft.Goal}}
	recommended, err := s.GenerateCaseDraft(ctx, request)
	if err != nil || !recommended.Reused || recommended.ID != prepare.ID {
		t.Fatalf("应直接推荐现有用例：%+v %v", recommended, err)
	}
	for file, content := range map[string]string{
		"fixtures/catalog.json": fmt.Sprintf(`[{"file":"order.csv","purpose":"导入本轮订单","environmentIds":[%q]}]`, project.Environments[0].ID),
		"fixtures/order.csv":    "order,state\nexample,new\n",
	} {
		if err := s.files.SaveProjectFile(project.Directory, file, []byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	reply := fmt.Sprintf(`{"name":"验证订单附件","prepareFrom":%q,"steps":[
		{"name":"上传夹具","phase":"verify","action":"upload","target":"attachment","value":"order.csv"},
		{"name":"核对结果","phase":"verify","action":"text_equals","scope":"order.{{orderId}}","target":"status","value":"已上传"}]}`, prepare.ID)
	s.resolver = func(context.Context, string) (ai.Model, error) { return caseDraftModel{reply: reply}, nil }
	request.Goal = "验证新订单可以上传附件"
	request.FixtureEnvironment = project.Environments[0].ID
	generated, err := s.GenerateCaseDraft(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	batches, err := s.plan(ctx, generated, 0)
	if err != nil || len(batches) != 1 || len(batches[0].DataSources) != 3 ||
		batches[0].Steps[0].Phase != Prepare || batches[0].Steps[2].Value != "order.csv" {
		t.Fatalf("应冻结实际采用的准备与夹具来源：%+v %v", batches, err)
	}
	if got := caseVariables(generated.Draft); len(got.Inputs) != 0 || !slices.Contains(got.Outputs, "orderId") {
		t.Fatalf("本轮必须使用准备步骤生成的业务 ID：%+v", got)
	}
	request.UseExisting = new(false)
	if _, err := s.GenerateCaseDraft(ctx, request); err == nil {
		t.Fatal("关闭关联后不得采纳模型提出的原用例")
	}
	reply = `{"name":"验证订单附件","steps":[{"name":"上传夹具","phase":"verify","action":"upload","target":"attachment","value":"order.csv"}]}`
	withoutCases, err := s.GenerateCaseDraft(ctx, request)
	if err != nil || len(withoutCases.Draft.DataSources) != 1 || withoutCases.Draft.DataSources[0].Kind != DraftDataFixture {
		t.Fatalf("关闭关联后仍可采用符合环境的夹具：%+v %v", withoutCases, err)
	}
	request.FixtureEnvironment = ""
	incomplete, err := s.GenerateCaseDraft(ctx, request)
	if err != nil || len(incomplete.DraftGaps) != 1 || incomplete.DraftGaps[0].Field != CaseDraftFixture {
		t.Fatalf("缺少适用环境时只询问夹具文件：%+v %v", incomplete, err)
	}
}

// TestFlowDraftDataRejectsAmbiguousOutput 检查重复的前序输出必须由人员补齐。
func TestFlowDraftDataRejectsAmbiguousOutput(t *testing.T) {
	values, provenance := checkedFlowBindings(3, map[string]string{"selected": "{{orderId}}"},
		[]string{"selected", "orderId"}, map[string][]int{"orderId": {0, 1}}, "", nil)
	if len(values) != 1 || values["orderId"] == "{{orderId}}" || len(provenance) != 2 ||
		provenance[0].Kind != DraftDataInput || provenance[1].Kind != DraftDataInput {
		t.Fatalf("不能将后一个同名结果当作唯一数据：%+v %+v", values, provenance)
	}
}
