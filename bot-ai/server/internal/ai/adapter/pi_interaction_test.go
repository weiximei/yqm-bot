package adapter

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// TestPiExtensionConfirmation 复现 RPC 扩展确认，核对正文、拒绝结果及对话卡关闭。
func TestPiExtensionConfirmation(t *testing.T) {
	ctx := t.Context()
	var request piRecord
	if err := json.Unmarshal([]byte(`{"type":"extension_ui_request","id":"permission","method":"confirm","title":"确认写入","message":"生成测试文件"}`), &request); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(request.Message, &request.piDialog.Body); err != nil {
		t.Fatal(err)
	}
	var control *ai.NativeControl
	var events []ai.NativeEventKind
	control = ai.NewNativeControl(ctx, func(event ai.NativeEvent) error {
		events = append(events, event.Kind)
		if event.Kind == ai.NativeQuestionOpened {
			if event.Question.Prompt != "确认写入\n生成测试文件" {
				t.Fatalf("确认内容未送达工作台：%+v", event.Question)
			}
			return control.Answer(event.Question.ID, ai.NativeAnswer{Selected: []int{1}})
		}
		return nil
	})
	var wire bytes.Buffer
	if err := request.piDialog.respond(ctx, json.NewEncoder(&wire), request.ID, control); err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err := json.Unmarshal(wire.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response["type"] != "extension_ui_response" || response["id"] != "permission" || response["confirmed"] != false ||
		!slices.Equal(events, []ai.NativeEventKind{ai.NativeQuestionOpened, ai.NativeQuestionClosed}) {
		t.Fatalf("拒绝未返回原交互：%v，事件 %v", response, events)
	}
}

// TestPiExtensionTimeout 验证原生期限结束后会关闭页面输入等待，并向 Pi 返回取消。
func TestPiExtensionTimeout(t *testing.T) {
	var events []ai.NativeEventKind
	control := ai.NewNativeControl(t.Context(), func(event ai.NativeEvent) error {
		events = append(events, event.Kind)
		return nil
	})
	var wire bytes.Buffer
	dialog := piDialog{Method: piSelect, Title: "请选择", Options: []string{"操作甲"}, TimeoutMS: 1}
	if err := dialog.respond(t.Context(), json.NewEncoder(&wire), "timed", control); err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err := json.Unmarshal(wire.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response["cancelled"] != true || !slices.Equal(events, []ai.NativeEventKind{ai.NativeQuestionOpened, ai.NativeQuestionClosed}) {
		t.Fatalf("超时仍在等待：%v，事件 %v", response, events)
	}
}
