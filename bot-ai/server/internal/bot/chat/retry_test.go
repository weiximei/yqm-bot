package chat

import (
	"context"
	"errors"
	"slices"
	"testing"
	"uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
)

// TestRetryReplyPreservesOriginal 验证多次重试沿用原输入和上下文，独立保留每次结果。
func TestRetryReplyPreservesOriginal(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	botID := createChatBot(t, lib, "写作助手", bot.KindAssistant)
	thread := botID + ":0"
	original := TurnInput{ID: uuid.New().String(), Text: "原始输入"}
	firstRetry := TurnInput{ID: uuid.New().String(), ConversationID: thread, RetryReplyID: original.ID + ":assistant"}
	var prompts [][]ai.Text
	chat := newChatFixture(lib, fakeChatModel{stream: func(ctx context.Context, messages []ai.Text, delta func(string) error) error {
		prompts = append(prompts, slices.Clone(messages))
		switch len(prompts) {
		case 1:
			return delta("上文回复")
		case 2:
			if err := delta("首次部分正文"); err != nil {
				return err
			}
			return ai.ErrUpstream
		case 3:
			if err := delta("停止时已有正文"); err != nil {
				return err
			}
			return ctx.Err()
		default:
			return delta("完整重试正文")
		}
	}})
	if err := chat.Send(ctx, botID, TurnInput{ID: uuid.New().String(), Text: "上文"}, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	if err := chat.Send(ctx, botID, original, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	page, err := lib.Messages(ctx, botID, thread, 0)
	if err != nil || len(page.Messages) != 4 || !page.Messages[3].Retryable {
		t.Fatalf("已保存的最近失败回复不可重试：%+v (%v)", page, err)
	}
	if err := chat.Send(ctx, botID, firstRetry, func(event TurnEvent) error {
		if event.Kind == ChatStarted && (event.RetryOf != firstRetry.RetryReplyID || event.UserText != original.Text) {
			t.Fatalf("重试开始事件缺少原回复或正文：%+v", event)
		}
		if event.Kind == ChatDelta {
			return chat.StopReply(botID, firstRetry.ID+":assistant")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := chat.Send(ctx, botID, firstRetry, discardChatEvent); !errors.Is(err, ErrChatDuplicate) {
		t.Fatalf("同一次重试重复受理：%v", err)
	}
	again := TurnInput{ID: uuid.New().String(), ConversationID: thread, RetryReplyID: firstRetry.ID + ":assistant"}
	if err := chat.Send(ctx, botID, again, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	page, err = lib.Messages(ctx, botID, thread, 0)
	if err != nil || len(page.Messages) != 6 || len(prompts) != 4 ||
		!slices.Equal(prompts[1], prompts[2]) || !slices.Equal(prompts[1], prompts[3]) {
		t.Fatalf("重试追加了用户气泡或改变了模型上下文：%+v，%+v (%v)", page, prompts, err)
	}
	for i, want := range []struct {
		body  string
		state TurnState
		retry string
	}{
		{"首次部分正文", TurnFailed, ""},
		{"停止时已有正文", TurnInterrupted, firstRetry.RetryReplyID},
		{"完整重试正文", TurnCompleted, firstRetry.RetryReplyID},
	} {
		got := page.Messages[i+3]
		if got.Body != want.body || got.State != want.state || got.RetryOf != want.retry || got.Retryable {
			t.Fatalf("回复历史不一致：%+v", got)
		}
		if got.Source == nil || got.Source.ID != original.ID+":user" || got.Source.Summary != original.Text || got.Source.Sequence < 1 {
			t.Fatalf("原始发送和重试应引用同一条用户消息：%+v", got.Source)
		}
	}
	source := page.Messages[5].Source
	older, err := lib.Messages(ctx, botID, thread, source.Sequence+1)
	if err != nil || len(older.Messages) == 0 || older.Messages[len(older.Messages)-1].ID != source.ID {
		t.Fatalf("无法通过来源游标精确定位：%+v (%v)", older, err)
	}
	if err := chat.Send(ctx, botID, TurnInput{ID: uuid.New().String(), ConversationID: thread,
		RetryReplyID: again.ID + ":assistant"}, discardChatEvent); !errors.Is(err, ErrChatRetry) {
		t.Fatalf("已成功的回复仍可重试：%v", err)
	}
}

// TestRetryReplyChecksOwnershipAndState 验证跨会话、未知状态和配置变化均不能触发重放。
func TestRetryReplyChecksOwnershipAndState(t *testing.T) {
	ctx := t.Context()
	db, lib := openDB(t, t.TempDir())
	botID := createChatBot(t, lib, "测试助手", bot.KindAssistant)
	original := TurnInput{ID: uuid.New().String(), Text: "失败输入"}
	chat := newChatFixture(lib, fakeChatModel{stream: func(context.Context, []ai.Text, func(string) error) error {
		return ai.ErrUpstream
	}})
	if err := chat.Send(ctx, botID, original, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	thread := botID + ":0"
	other, err := lib.CreateConversation(ctx, botID, uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	retry := TurnInput{ID: uuid.New().String(), ConversationID: other.ID, RetryReplyID: original.ID + ":assistant"}
	if err := chat.Send(ctx, botID, retry, discardChatEvent); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("跨会话可重试回复：%v", err)
	}
	retry.ConversationID = thread
	retry.Text = "自行构造的正文"
	if err := chat.Send(ctx, botID, retry, discardChatEvent); !errors.Is(err, bot.ErrInput) {
		t.Fatalf("重试接受了额外正文：%v", err)
	}
	retry.Text = ""
	if _, err := db.ExecContext(ctx, "UPDATE bot_chat_turns SET state=?,deadline=0 WHERE id=?", TurnRunning, original.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE bot_chat_replies SET state=? WHERE turn_id=?", TurnRunning, original.ID); err != nil {
		t.Fatal(err)
	}
	page, err := lib.Messages(ctx, botID, thread, 0)
	if err != nil || len(page.Messages) != 2 || page.Messages[1].State != TurnInterrupted || page.Messages[1].Retryable {
		t.Fatalf("未知轮次终态错误地可重试：%+v (%v)", page, err)
	}
	if err := chat.Send(ctx, botID, retry, discardChatEvent); !errors.Is(err, ErrChatRetry) {
		t.Fatalf("未确认终态仍可重试：%v", err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE bot_chat_turns SET state=?,model=? WHERE id=?", TurnFailed, "old-model", original.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE bot_chat_replies SET state=? WHERE turn_id=?", TurnFailed, original.ID); err != nil {
		t.Fatal(err)
	}
	if err := chat.Send(ctx, botID, retry, discardChatEvent); !errors.Is(err, ErrChatRetry) {
		t.Fatalf("模型变化后仍可重试：%v", err)
	}
	page, err = lib.Messages(ctx, botID, thread, 0)
	if err != nil || len(page.Messages) != 2 {
		t.Fatalf("无效重试改变了原会话：%+v (%v)", page, err)
	}
}
