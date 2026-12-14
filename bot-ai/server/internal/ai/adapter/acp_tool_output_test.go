package adapter

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

// TestACPExecutionSealFlushesPendingLog 验证终态立即刷新最近日志，跨通知剥离 ANSI 并保留换行。
func TestACPExecutionSealFlushesPendingLog(t *testing.T) {
	var records []ai.ExecutionRecord
	control := ai.NewNativeControl(t.Context(), func(event ai.NativeEvent) error {
		records = append(records, *event.Execution)
		return nil
	})
	client := &textACPClient{session: "active", consent: control, deliver: func(string) error { return nil }}
	t.Cleanup(client.seal)
	for _, wire := range []string{
		`{"sessionId":"active","update":{"sessionUpdate":"tool_call","toolCallId":"run","title":"测试","kind":"execute","status":"in_progress"}}`,
		`{"sessionId":"active","update":{"sessionUpdate":"tool_call_update","toolCallId":"run","_meta":{"terminal_output_delta":{"data":"首行\r\n\u001b["}}}}`,
		`{"sessionId":"active","update":{"sessionUpdate":"tool_call_update","toolCallId":"run","_meta":{"terminal_output_delta":{"data":"31m末行\u001b[0m\n"}}}}`,
	} {
		var update acp.SessionNotification
		if err := json.Unmarshal([]byte(wire), &update); err != nil {
			t.Fatal(err)
		}
		if err := client.SessionUpdate(t.Context(), update); err != nil {
			t.Fatal(err)
		}
	}
	client.seal()
	if len(records) < 2 || records[len(records)-1].Log != "首行\n末行\n" {
		t.Fatalf("结算前应交付完整日志：%#v", records)
	}
}

// TestACPToolPreviewBounds 验证 Unicode 截断和长文件中的实际变更位置。
func TestACPToolPreviewBounds(t *testing.T) {
	log, truncated := logTail(strings.Repeat("界", acpLogBytes) + "末尾")
	if !truncated || !utf8.ValidString(log) || len(log) > acpLogBytes || !strings.HasSuffix(log, "末尾") {
		t.Fatal("命令日志必须按 UTF-8 边界保留末尾")
	}
	prefix := strings.Repeat("相同文件内容\n", acpFilePreviewBytes)
	before := prefix + "原内容\n"
	diff := fileChangePreview("项目.txt", &before, prefix+"新内容\n")
	if diff.Truncated || diff.Before == nil || *diff.Before != "原内容\n" || diff.After == nil || *diff.After != "新内容\n" {
		t.Fatalf("变更应展示真实差异：%#v", diff)
	}
	created := fileChangePreview("新文件.txt", nil, "")
	if created.Before != nil || created.After == nil || *created.After != "" {
		t.Fatalf("新增空文件应保留明确的空内容：%#v", created)
	}
}
