package chat

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
)

// TestChatExplicitQuoteSeparatesHistory 验证引用不会截断近期历史，开关关闭仍允许显式引用并保留来源关系。
func TestChatExplicitQuoteSeparatesHistory(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	botID := createChatBot(t, lib, "引用助手", bot.KindAssistant)
	thread := botID + ":0"
	var received []ai.Text
	chat := newChatFixture(lib, fakeChatModel{stream: func(_ context.Context, prompt []ai.Text, delta func(string) error) error {
		received = slices.Clone(prompt)
		return delta("正常回复")
	}})
	first := TurnInput{ID: uuid.New().String(), Text: "较早且要引用"}
	second := TurnInput{ID: uuid.New().String(), Text: "引用之后的近期背景"}
	for _, input := range []TurnInput{first, second} {
		if err := chat.Send(ctx, botID, input, discardChatEvent); err != nil {
			t.Fatal(err)
		}
	}
	third := TurnInput{ID: uuid.New().String(), ConversationID: thread, Text: "新问题", QuotedMessageID: first.ID + ":user"}
	if err := chat.Send(ctx, botID, third, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	if len(received) != 6 || !slices.Contains(received, ai.Text{Role: ai.RoleUser, Body: second.Text}) ||
		slices.Contains(received, ai.Text{Role: ai.RoleUser, Body: first.Text}) ||
		!strings.Contains(received[len(received)-2].Body, first.Text) || received[len(received)-1].Body != third.Text {
		t.Fatalf("引用不应截断窗口或重复并入自然历史：%+v", received)
	}
	settings := chatsettings.Default()
	settings.Context = false
	if _, err := chat.SaveSettings(ctx, botID, chatsettings.SaveConversationSettings{ConversationID: thread, Settings: settings}); err != nil {
		t.Fatal(err)
	}
	fourth := TurnInput{ID: uuid.New().String(), ConversationID: thread, Text: "只看明确引用", QuotedMessageID: first.ID + ":user"}
	if err := chat.Send(ctx, botID, fourth, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	if len(received) != 3 || !strings.Contains(received[1].Body, first.Text) || received[2].Body != fourth.Text {
		t.Fatalf("关闭普通历史后只应带入显式引用和当前正文：%+v", received)
	}
	page, err := lib.Messages(ctx, botID, thread, 0)
	if err != nil || len(page.Messages) != 8 {
		t.Fatalf("引用发送后的消息页错误：%+v %v", page, err)
	}
	user, reply := page.Messages[6], page.Messages[7]
	if user.Quote == nil || user.Quote.ID != first.ID+":user" || user.Quote.Author != "你" || user.Quote.Summary != first.Text ||
		reply.Source == nil || reply.Source.ID != user.ID || reply.Source.ID == user.Quote.ID || user.Body != fourth.Text {
		t.Fatalf("回复的任务来源不能替换成旧引用：%+v %+v", user, reply)
	}
	other, err := lib.CreateConversation(ctx, botID, uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	fourth.ID, fourth.ConversationID = uuid.New().String(), other.ID
	if err := chat.Send(ctx, botID, fourth, discardChatEvent); !errors.Is(err, bot.ErrInput) {
		t.Fatalf("跨会话的引用必须在写入前拒绝：%v", err)
	}
}
