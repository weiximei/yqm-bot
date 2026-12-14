package chat

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
	"github.com/google/uuid"
)

// TestConversationSettingsSnapshot 验证运行中的请求保留受理时的设置，新一轮读取新版。
func TestConversationSettingsSnapshot(t *testing.T) {
	ctx := t.Context()
	db, library := openDB(t, t.TempDir())
	botID := createChatBot(t, library, "设置助手", bot.KindAssistant)
	promptReceived := make(chan []ai.Text, 1)
	resume := make(chan struct{})
	chat := newChatFixture(library, fakeChatModel{stream: func(ctx context.Context, messages []ai.Text, delta func(string) error) error {
		promptReceived <- slices.Clone(messages)
		if messages[len(messages)-1].Body == "运行中的问题" {
			select {
			case <-resume:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return delta("已回复")
	}})
	original, err := chat.ConversationSettings(ctx, botID, "")
	if err != nil || original.ConversationID != "" || original.Version != 0 || !original.Settings.Context {
		t.Fatalf("未创建会话时的默认值错误：%+v %v", original, err)
	}
	old := original.Settings
	old.Instructions = "第一版补充"
	old.Style = chatsettings.StyleDetailed
	first, err := chat.SaveSettings(ctx, botID, chatsettings.SaveConversationSettings{Settings: old})
	if err != nil || first.Version != 1 || first.ConversationID == "" {
		t.Fatalf("首次保存失败：%+v %v", first, err)
	}
	if _, err := chat.SaveSettings(ctx, botID, chatsettings.SaveConversationSettings{Settings: old}); !errors.Is(err, chatsettings.ErrConflict) {
		t.Fatalf("第二次空地址保存应返回冲突：%v", err)
	}
	separate, err := library.CreateConversation(ctx, botID, uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	firstInput := TurnInput{ID: uuid.NewString(), ConversationID: first.ConversationID, Text: "运行中的问题"}
	finished := make(chan error, 1)
	go func() { finished <- chat.Send(ctx, botID, firstInput, discardChatEvent) }()
	select {
	case got := <-promptReceived:
		if !strings.Contains(got[0].Body, old.Instructions) || !strings.Contains(got[0].Body, "详细解释") {
			t.Fatalf("首轮未收到旧版设置：%+v", got)
		}
	case err := <-finished:
		t.Fatalf("首轮未调用模型：%v", err)
	}
	next := old
	next.Instructions = "第二版补充"
	next.Style = chatsettings.StyleStructured
	next.Context = false
	updated, err := chat.SaveSettings(ctx, botID, chatsettings.SaveConversationSettings{ConversationID: first.ConversationID, Version: first.Version, Settings: next})
	if err != nil || updated.Version != 2 {
		t.Fatalf("运行中更新失败：%+v %v", updated, err)
	}
	close(resume)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	secondInput := TurnInput{ID: uuid.NewString(), ConversationID: first.ConversationID, Text: "新问题"}
	if err := chat.Send(ctx, botID, secondInput, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	got := <-promptReceived
	if len(got) != 2 || !strings.Contains(got[0].Body, next.Instructions) ||
		!strings.Contains(got[0].Body, "结构化呈现") || strings.Contains(got[0].Body, old.Instructions) || got[1].Body != secondInput.Text {
		t.Fatalf("新一轮没有使用最新设置或泄漏历史：%+v", got)
	}
	isolated, err := chat.ConversationSettings(ctx, botID, separate.ID)
	if err != nil || isolated.Settings != original.Settings || isolated.Version != 0 {
		t.Fatalf("另一会话的默认值被修改：%+v %v", isolated, err)
	}
	for i, id := range []string{firstInput.ID, secondInput.ID} {
		var revision int
		if err := db.QueryRowContext(ctx, "SELECT settings_revision FROM bot_chat_turns WHERE id=?", id).Scan(&revision); err != nil || revision != i+1 {
			t.Fatalf("轮次 %s 记录了错误的设置版本 %d：%v", id, revision, err)
		}
	}
}

// TestConversationSettingsRejectStaleRetry 验证旧版重试入口和展示提示同时受保存版本约束。
func TestConversationSettingsRejectStaleRetry(t *testing.T) {
	ctx := t.Context()
	_, library := openDB(t, t.TempDir())
	botID := createChatBot(t, library, "重试设置助手", bot.KindAssistant)
	chat := newChatFixture(library, fakeChatModel{stream: func(context.Context, []ai.Text, func(string) error) error {
		return ai.ErrUpstream
	}})
	first := TurnInput{ID: uuid.NewString(), Text: "原始问题"}
	if err := chat.Send(ctx, botID, first, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	id := botID + ":0"
	page, err := library.Messages(ctx, botID, id, 0)
	if err != nil || len(page.Messages) != 2 || !page.Messages[1].Retryable {
		t.Fatalf("旧会话的失败回复应可重试：%+v %v", page, err)
	}
	settings := chatsettings.Default()
	settings.Context = false
	if _, err := chat.SaveSettings(ctx, botID, chatsettings.SaveConversationSettings{ConversationID: id, Settings: settings}); err != nil {
		t.Fatal(err)
	}
	retry := TurnInput{ID: uuid.NewString(), ConversationID: id, RetryReplyID: first.ID + ":assistant"}
	if err := chat.Send(ctx, botID, retry, discardChatEvent); !errors.Is(err, ErrChatRetry) {
		t.Fatalf("旧设置版本的重试应返回冲突：%v", err)
	}
	page, err = library.Messages(ctx, botID, id, 0)
	if err != nil || len(page.Messages) != 2 || page.Messages[1].Retryable || !page.Messages[1].CanPrepareFollowup {
		t.Fatalf("会话改动后仍应保留原消息及准备草稿入口：%+v %v", page, err)
	}
}
