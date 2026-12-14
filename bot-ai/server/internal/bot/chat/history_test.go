package chat

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
)

// TestCreateConversationKeepsLegacyHistory 验证幂等创建、默认会话和当前消息上下文。
func TestCreateConversationKeepsLegacyHistory(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	botID := createChatBot(t, lib, "资料助手", bot.KindAssistant)
	modelCalls := 0
	chat := newChatFixture(lib, fakeChatModel{stream: func(_ context.Context, messages []ai.Text, delta func(string) error) error {
		modelCalls++
		if modelCalls == 2 && (len(messages) != 2 || messages[1].Body != "新会话正文") {
			t.Fatalf("新对话携带了旧会话上下文：%+v", messages)
		}
		return delta("模型回复")
	}})
	old := TurnInput{ID: uuid.New().String(), Text: "只属于旧会话的内容"}
	if err := chat.Send(ctx, botID, old, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	oldID := botID + ":0"
	before, err := lib.Messages(ctx, botID, oldID, 0)
	if err != nil || len(before.Messages) != 2 {
		t.Fatalf("无法建立有历史的旧会话：%+v (%v)", before, err)
	}
	request := uuid.New().String()
	type result struct {
		item history.Conversation
		err  error
	}
	results := make(chan result, 4)
	for range cap(results) {
		go func() {
			item, err := lib.CreateConversation(ctx, botID, request)
			results <- result{item: item, err: err}
		}()
	}
	var first history.Conversation
	for range cap(results) {
		got := <-results
		if got.err != nil || got.item.Ordinal != 1 || !got.item.Active || got.item.MessageCount != 0 ||
			got.item.ID == oldID || (first.ID != "" && first != got.item) {
			t.Fatalf("相同请求返回了不同的新会话：%+v (%v)", got.item, got.err)
		}
		first = got.item
	}
	newest, err := lib.CreateConversation(ctx, botID, uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	retry, err := lib.CreateConversation(ctx, botID, strings.ToUpper(request))
	if err != nil || retry.ID != first.ID || retry.Active {
		t.Fatalf("重试创建或重新激活了旧的目标：%+v (%v)", retry, err)
	}
	if modelCalls != 1 {
		t.Fatalf("创建会话触发了模型：%d", modelCalls)
	}
	next := TurnInput{ID: uuid.New().String(), ConversationID: first.ID, Text: "新会话正文"}
	if err := chat.Send(ctx, botID, next, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	after, err := lib.Messages(ctx, botID, oldID, 0)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("旧会话正文被改写：%+v (%v)", after, err)
	}
	items, err := lib.Conversations(ctx, botID)
	if err != nil || len(items) != 3 || items[0].ID != newest.ID || items[0].Active ||
		items[1].ID != first.ID || !items[1].Active || items[1].MessageCount != 2 || items[2].Active {
		t.Fatalf("会话列表或默认会话错误：%+v (%v)", items, err)
	}
}

// TestCreateConversationRejectsBusyAndLimit 验证执行占用和原工作台的会话上限。
func TestCreateConversationRejectsBusyAndLimit(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	botID := createChatBot(t, lib, "测试助手", bot.KindAssistant)
	if _, err := lib.CreateConversation(ctx, botID, "invalid"); !errors.Is(err, bot.ErrInput) {
		t.Fatalf("无效的新建请求 ID 未拒绝：%v", err)
	}
	if _, err := lib.CreateConversation(ctx, uuid.New().String(), uuid.New().String()); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("不存在的 Bot 可新建对话：%v", err)
	}
	request := uuid.New().String()
	chat := newChatFixture(lib, fakeChatModel{stream: func(ctx context.Context, _ []ai.Text, delta func(string) error) error {
		if _, err := lib.CreateConversation(ctx, botID, request); !errors.Is(err, ErrChatBusy) {
			t.Fatalf("已有活动回复的 Bot 可新建对话：%v", err)
		}
		return delta("结束本轮")
	}})
	if err := chat.Send(ctx, botID, TurnInput{ID: uuid.New().String(), Text: "活动轮次"}, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	first, err := lib.CreateConversation(ctx, botID, request)
	if err != nil || first.Ordinal != 1 {
		t.Fatalf("活动轮次结束后无法新建第二个会话：%+v (%v)", first, err)
	}
	for i := 2; i < bot.MaxConversations; i++ {
		if _, err := lib.CreateConversation(ctx, botID, uuid.New().String()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := lib.CreateConversation(ctx, botID, uuid.New().String()); !errors.Is(err, history.ErrConversationLimit) {
		t.Fatalf("达到上限之后仍可新建对话：%v", err)
	}
	items, err := lib.Conversations(ctx, botID)
	if err != nil || len(items) != bot.MaxConversations || !items[0].Active {
		t.Fatalf("超限请求影响了现存会话：%+v (%v)", items, err)
	}
	if repeated, err := lib.CreateConversation(ctx, botID, request); err != nil || repeated.ID != first.ID || repeated.Active {
		t.Fatalf("已达上限后丢失原请求的幂等结果：%+v (%v)", repeated, err)
	}
}

// TestSelectConversationPersistsChoice 验证切回原会话持久化，归属和运行占用由 Go 校验。
func TestSelectConversationPersistsChoice(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	botID := createChatBot(t, lib, "测试助手", bot.KindAssistant)
	other := createChatBot(t, lib, "其他助手", bot.KindAssistant)
	first, err := lib.CreateConversation(ctx, botID, uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	second, err := lib.CreateConversation(ctx, botID, uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.SelectConversation(ctx, other, first.ID); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("跨 Bot 选择未拒绝：%v", err)
	}
	if err := lib.SelectConversation(ctx, botID, first.ID); err != nil {
		t.Fatal(err)
	}
	chat := newChatFixture(lib, fakeChatModel{stream: func(ctx context.Context, _ []ai.Text, delta func(string) error) error {
		if err := lib.SelectConversation(ctx, botID, first.ID); err != nil {
			t.Fatalf("重新选中当前会话失败：%v", err)
		}
		if err := lib.SelectConversation(ctx, botID, second.ID); !errors.Is(err, ErrChatBusy) {
			t.Fatalf("活动轮次期间切换未拒绝：%v", err)
		}
		return delta("结束当前会话的回复")
	}})
	if err := chat.Send(ctx, botID, TurnInput{ID: uuid.New().String(), Text: "按保存的默认会话发送"}, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	items, err := lib.Conversations(ctx, botID)
	if err != nil || len(items) != 2 || items[0].Active || items[0].MessageCount != 0 ||
		!items[1].Active || items[1].ID != first.ID || items[1].MessageCount != 2 {
		t.Fatalf("选择或会话正文归属异常：%+v (%v)", items, err)
	}
}
