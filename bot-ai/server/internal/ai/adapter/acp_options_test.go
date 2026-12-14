package adapter

import (
	"encoding/json"
	"reflect"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

// TestACPCatalogUsesAdvertisedValues 验证按原顺序展示分组选项，保留 CLI 的原始中英文和符号，对无名选项回退到原始值。
func TestACPCatalogUsesAdvertisedValues(t *testing.T) {
	var response acp.NewSessionResponse
	err := json.Unmarshal([]byte(`{"sessionId":"s","configOptions":[
		{"id":"model","type":"select","category":"model","name":"Model","currentValue":"default","options":[{"group":"native","name":"Native","options":[{"value":"default","name":"Default"},{"value":"gateway[1m]","name":"Gateway"}]}]},
		{"id":"effort","type":"select","category":"thought_level","name":"Effort","currentValue":"max","options":[{"value":"max","name":"Max"},{"value":"🧠:deep","name":"Deep ▲"},{"value":"x2","name":"⚡"},{"value":"focus+","name":""},{"value":"bad\nvalue","name":"Invalid"}]}
	]}`), &response)
	if err != nil {
		t.Fatal(err)
	}
	models := visibleOptions(response.ConfigOptions, acp.SessionConfigOptionCategoryModel)
	if !reflect.DeepEqual(models, []ai.Option{{Value: "default", Label: "Default"}, {Value: "gateway[1m]", Label: "Gateway"}}) {
		t.Fatalf("模型目录映射错误：%+v", models)
	}
	efforts := visibleOptions(response.ConfigOptions, acp.SessionConfigOptionCategoryThoughtLevel)
	if !reflect.DeepEqual(efforts, []ai.Option{{Value: "max", Label: "Max"}, {Value: "🧠:deep", Label: "Deep ▲"}, {Value: "x2", Label: "⚡"}, {Value: "focus+", Label: "focus+"}}) {
		t.Fatalf("思考等级映射错误：%+v", efforts)
	}
}
