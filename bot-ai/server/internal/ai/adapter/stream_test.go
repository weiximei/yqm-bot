package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/coder/acp-go-sdk"
)

// TestACPTextEvents 验证只接受当前 ACP 会话的文本并拒绝未经授权的工具请求。
func TestACPTextEvents(t *testing.T) {
	var output strings.Builder
	client := &textACPClient{deliver: func(text string) error { _, err := output.WriteString(text); return err }}
	client.bind("active")
	for _, id := range []acp.SessionId{"stale", "active"} {
		value := acp.SessionNotification{SessionId: id, Update: acp.SessionUpdate{
			AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{Content: acp.TextBlock(string(id))},
		}}
		if err := client.SessionUpdate(context.Background(), value); err != nil {
			t.Fatal(err)
		}
	}
	result, err := client.RequestPermission(context.Background(), acp.RequestPermissionRequest{})
	if output.String() != "active" || err != nil || result.Outcome.Cancelled == nil {
		t.Fatalf("错误的 ACP 边界：正文 %q，授权 %+v (%v)", output.String(), result, err)
	}
}

// TestACPStopUsesSessionCancel 验证停止通过对应 ACP 会话的通知结束服务端提示请求。
func TestACPStopUsesSessionCancel(t *testing.T) {
	client, adapter := net.Pipe()
	defer client.Close()
	defer adapter.Close()
	if err := adapter.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	connection := acp.NewClientSideConnection(&textACPClient{}, client, client)
	settled := make(chan error, 1)
	go func() {
		_, err := promptACP(ctx, context.WithoutCancel(ctx), connection, "active", "正在执行")
		settled <- err
	}()
	decoder := json.NewDecoder(adapter)
	var request struct {
		ID     json.RawMessage
		Method string
	}
	if err := decoder.Decode(&request); err != nil || request.Method != acp.AgentMethodSessionPrompt {
		t.Fatalf("ACP 提示请求错误：%+v (%v)", request, err)
	}
	cancel()
	var notification struct {
		Method string
		Params acp.CancelNotification
	}
	if err := decoder.Decode(&notification); err != nil || notification.Method != acp.AgentMethodSessionCancel || notification.Params.SessionId != "active" {
		t.Fatalf("ACP 取消通知错误：%+v (%v)", notification, err)
	}
	if err := json.NewEncoder(adapter).Encode(map[string]any{
		"jsonrpc": "2.0", "id": request.ID, "result": acp.PromptResponse{StopReason: acp.StopReasonCancelled},
	}); err != nil {
		t.Fatal(err)
	}
	if err := <-settled; !errors.Is(err, context.Canceled) {
		t.Fatalf("停止返回 %v，期望 context.Canceled", err)
	}
}
