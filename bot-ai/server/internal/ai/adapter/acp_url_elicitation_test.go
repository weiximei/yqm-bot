package adapter

import (
	"context"
	"errors"
	"slices"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

// TestACPURLStopsWithRound 确认只有本轮 URL 决定能回答该问题，停止会释放问题和协议登记。
func TestACPURLStopsWithRound(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	var events []ai.NativeEventKind
	var control *ai.NativeControl
	control = ai.NewNativeControl(t.Context(), func(event ai.NativeEvent) error {
		events = append(events, event.Kind)
		if event.Kind == ai.NativeQuestionOpened {
			err := control.Answer(event.Question.ID, ai.NativeAnswer{Text: "普通回复"})
			if !errors.Is(err, ai.ErrNativeInput) {
				t.Fatalf("网页授权不能使用普通回答：%v", err)
			}
			stop()
		}
		return nil
	})
	client := &textACPClient{brand: acpClaude, session: "active", showCommands: true, consent: control, replyContext: ctx}
	request := acp.CreateElicitationRequest{Url: &acp.CreateElicitationUrl{
		ElicitationId: "authorize", Message: "打开登录页", Url: "https://example.com/login",
		Session: &acp.ElicitationSessionScope{SessionId: "unrelated"},
	}}
	ack, err := client.CreateElicitation(t.Context(), request)
	if err != nil || ack.Cancel == nil || len(events) != 0 {
		t.Fatalf("其他会话的请求不得打开卡片：%+v，%v，%v", ack, err, events)
	}
	request.Url.Session.SessionId = client.session
	ack, err = client.CreateElicitation(t.Context(), request)
	if err != nil || ack.Cancel == nil || !slices.Equal(events, []ai.NativeEventKind{ai.NativeQuestionOpened, ai.NativeQuestionClosed}) {
		t.Fatalf("取消没有关闭网页授权：%+v，%v，%v", ack, err, events)
	}
	if len(client.urlElicitations) != 0 {
		t.Fatal("取消后仍保留协议 ID")
	}
}

// TestACPElicitationURLValidation 覆盖完整 OAuth 地址、回环开发地址，以及会改变浏览器解析的输入。
func TestACPElicitationURLValidation(t *testing.T) {
	for address, want := range map[string]bool{
		"https://example.com/oauth?client_id=fixture&state=ab%2Fcd": true,
		"https://xn--bcher-kva.example":                             true,
		"http://localhost:8080/auth":                                true,
		"http://127.1.2.3/auth":                                     true,
		"http://[::1]:8080/auth":                                    true,
		"http://example.com/oauth":                                  false,
		"https://login.example@evil.example/":                       false,
		"https://login.example\\@evil.example/":                     false,
		"https://login.example:99999/":                              false,
		"https://login.example/\u200b":                              false,
		"https://login.example/\nauth":                              false,
		"https:///login.example/auth":                               false,
		"//login.example/auth":                                      false,
		"javascript:alert(1)":                                       false,
	} {
		if got := validACPElicitationURL(address); got != want {
			t.Errorf("validACPElicitationURL(%q) = %t，期望 %t", address, got, want)
		}
	}
}
