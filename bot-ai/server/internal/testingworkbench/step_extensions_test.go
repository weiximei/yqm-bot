package testingworkbench

import (
	"errors"
	"reflect"
	"testing"
)

// TestExtendedStepSafety 核对静态字段、执行量和写入边界在草稿校验时生效。
func TestExtendedStepSafety(t *testing.T) {
	for name, body := range map[string]string{
		"禁止外部地址":     `[{name: 请求, phase: verify, action: http_request, value: 'https://example.test', method: POST}]`,
		"限制上传路径":     `[{name: 上传, phase: verify, action: upload, target: file, value: '../secret.txt'}]`,
		"禁止跨引擎选择器":   `[{name: 点击, phase: verify, action: click, locator: css, target: 'iframe >> internal:control=enter-frame'}]`,
		"收尾请求限定资源":   `[{name: 删除, phase: cleanup, action: http_request, value: /orders, method: DELETE}]`,
		"收尾精确定位限定资源": `[{name: 删除, phase: cleanup, action: click, locator: css, target: '.row[data-id="{{id}}"]'}]`,
		"控制展开预算":     `[{name: 循环, phase: verify, action: repeat, times: 10, steps: [{name: 循环, action: repeat, times: 10, steps: [{name: 循环, action: repeat, times: 3, steps: [{name: 点击, action: click, target: item}]}]}]}]`,
		"数量不能为负数":    `[{name: 计数, phase: verify, action: count_equals, target: item, count: -1}]`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := PreviewAssetYAML(AssetYAMLForm{Text: "schemaVersion: 1\nname: 核对边界\nsteps: " + body})
			if !errors.Is(err, ErrInput) {
				t.Fatalf("无效定义应返回输入错误: %v", err)
			}
		})
	}
}

// TestBrowserStepVariablesForBlocks 核对循环编号是临时变量，且只向后续环节公开两边都有的分支输出。
func TestBrowserStepVariablesForBlocks(t *testing.T) {
	definition := Definition{Steps: []Step{
		{Action: If, Phase: Verify, Condition: &StepCondition{Left: "{{mode}}", Right: "create"},
			Steps:     []Step{{Action: Read, Target: "{{from}}", Output: "order"}, {Action: Read, Target: "metadata", Output: "optional"}},
			ElseSteps: []Step{{Action: Read, Target: "{{alternate}}", Output: "order"}}},
		{Action: Repeat, Phase: Verify, Times: 2, Steps: []Step{
			{Action: Drag, Target: "row.{{iteration}}", Destination: "destination.{{order}}"},
			{Action: Read, Target: "{{query}}", Output: "line"},
		}},
		{Action: HTTPRequest, Phase: Verify, Value: "/api/{{line}}", Body: `{"other":"{{optional}}"}`, ExpectedJSON: `"{{expected}}"`},
	}}
	variables := caseVariables(definition)
	want := CaseVariables{Inputs: []string{"mode", "from", "alternate", "query", "optional", "expected"}, Outputs: []string{"order", "line"}}
	if !reflect.DeepEqual(variables, want) {
		t.Fatalf("嵌套参数或输出不符: %+v", variables)
	}
}
