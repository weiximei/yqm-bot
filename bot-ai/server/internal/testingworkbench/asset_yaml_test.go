package testingworkbench

import (
	"reflect"
	"strings"
	"testing"
)

// TestLegacyCaseYAML 保证旧草稿首次保存 YAML 时仍使用同一 ID、旧当前版本和历史快照。
func TestLegacyCaseYAML(t *testing.T) {
	service, _, project, legacy := setupService(t)
	ctx := t.Context()
	legacy.YAMLSource = ""
	if err := service.repo.save(ctx, assetDoc, legacy.ID, legacy); err != nil {
		t.Fatal(err)
	}
	source, err := service.ReadAssetYAML(ctx, project.ID, legacy.ID)
	if err != nil {
		t.Fatal(err)
	}
	modified := "# 这是人工写的说明\n" + source.Text
	preview, err := PreviewAssetYAML(AssetYAMLForm{Text: modified})
	if err != nil {
		t.Fatal(err)
	}
	legacy.Draft = preview.Draft
	legacy.Draft.Steps[0].Value = "/updated"
	next, err := service.SaveAssetYAML(ctx, legacy, false, false, AssetYAMLEdit{
		Text: &modified, Fingerprint: source.Fingerprint, StepOrder: []int{0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if next.ID != legacy.ID || !reflect.DeepEqual(next.Versions, legacy.Versions) ||
		!strings.Contains(next.YAMLSource, "# 这是人工写的说明") {
		t.Fatalf("旧资产未完整接续: %+v", next)
	}
	draft, err := definition(next, 0)
	if err != nil || draft.Steps[0].Value != "/updated" {
		t.Fatalf("未从 YAML 读取新草稿: %+v, %v", draft, err)
	}
	current, err := definition(next, currentDefinitionVersion)
	if err != nil || current.Steps[0].Value != "/" {
		t.Fatalf("旧运行定义被草稿覆盖: %+v, %v", current, err)
	}
}

// TestCaseYAMLRejectsUnknownInput 防止外部文档或模型输出绕开既有用例校验。
func TestCaseYAMLRejectsUnknownInput(t *testing.T) {
	for _, input := range []string{
		"schemaVersion: 2\nname: 未知版本\n",
		"schemaVersion: 1\nname: 用例\nname: 重复字段\n",
		"schemaVersion: 1\nname: &a 用例\nmodule: *a\n",
		"schemaVersion: 1\nname: 用例\n---\nname: 多文档\n",
		"schemaVersion: 1\nname: 用例\nsteps: [{name: 步骤, phase: verify, action: exec}]\n",
		"schemaVersion: 1\nname: 用例\nsteps: [{name: 选择, phase: verify, action: select_option, target: status, optionBy: index}]\n",
		"schemaVersion: 1\nname: 用例\nsteps: [{name: 点击, phase: verify, action: click, target: status, optionBy: label}]\n",
		"schemaVersion: 1\nname: 用例\nsteps: [{name: 选择, phase: cleanup, action: select_option, target: status, value: done}]\n",
	} {
		if _, err := PreviewAssetYAML(AssetYAMLForm{Text: input}); err == nil {
			t.Errorf("错误地接受了不受支持的 YAML: %q", input)
		}
	}
}

// TestCaseYAMLSelectOptionParameter 保证用例参数和收尾范围都参与运行计划校验。
func TestCaseYAMLSelectOptionParameter(t *testing.T) {
	const source = `schemaVersion: 1
name: 选择字典状态
steps:
  - name: 选择订单状态
    phase: cleanup
    action: select_option
    target: order.status
    scope: 'order.{{orderId}}'
    optionBy: label
    value: '{{statusLabel}}'
`
	preview, err := PreviewAssetYAML(AssetYAMLForm{Text: source})
	if err != nil {
		t.Fatal(err)
	}
	if options := requiredAcceptanceParameters(preview.Draft.Steps); !reflect.DeepEqual(options, []string{"orderId", "statusLabel"}) {
		t.Fatalf("选项参数或收尾范围缺失: %v", options)
	}
}

// TestLegacyFlowYAML 校验旧编排接续、引用身份与有序环节的原有注释。
func TestLegacyFlowYAML(t *testing.T) {
	service, _, project, first := setupService(t)
	ctx := t.Context()
	second, err := service.SaveCurrentAsset(ctx, project.ID, Asset{Kind: Case, Draft: first.Draft})
	if err != nil {
		t.Fatal(err)
	}
	legacy := Asset{ID: newID(), ProjectID: project.ID, Kind: Flow, Revision: 1, Draft: Definition{
		Name: "旧编排",
		Members: []Member{
			{ID: first.ID},
			{ID: second.ID, Bindings: map[string]string{"order": "demo"}},
		},
	}}
	if err := service.repo.save(ctx, assetDoc, legacy.ID, legacy); err != nil {
		t.Fatal(err)
	}
	source, err := service.ReadAssetYAML(ctx, project.ID, legacy.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(source.Path, "/flows/") || strings.Contains(source.Text, "steps:") {
		t.Fatalf("编排源文件路径或字段错误: %+v", source)
	}
	text := strings.Replace(source.Text, "  - id: "+second.ID, "  # 这里核对新订单\n  - id: "+second.ID, 1)
	preview, err := PreviewAssetYAML(AssetYAMLForm{Kind: Flow, Text: text})
	if err != nil {
		t.Fatal(err)
	}
	legacy.Draft = preview.Draft
	legacy.Draft.Members[0], legacy.Draft.Members[1] = legacy.Draft.Members[1], legacy.Draft.Members[0]
	next, err := service.SaveAssetYAML(ctx, legacy, true, false, AssetYAMLEdit{
		Text: &text, Fingerprint: source.Fingerprint, StepOrder: []int{1, 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if next.ID != legacy.ID || next.Current.Definition.Members[0].ID != second.ID ||
		!strings.Contains(next.YAMLSource, "# 这里核对新订单\n  - id: "+second.ID) {
		t.Fatalf("未保留编排身份和环节注释: %+v", next)
	}
	if _, err := PreviewAssetYAML(AssetYAMLForm{Kind: Flow, Text: "schemaVersion: 1\nname: 不匹配\nsteps: []\n"}); err == nil {
		t.Fatal("编排不应接受用例字段")
	}
}
