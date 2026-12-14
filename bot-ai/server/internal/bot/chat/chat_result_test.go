package chat

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
)

// TestAcceptResultMatchesCompletedReply 验证结果必须归属原会话，重复确认保留第一次接受时间。
func TestAcceptResultMatchesCompletedReply(t *testing.T) {
	ctx := t.Context()
	db, library := openDB(t, t.TempDir())
	owner := createChatBot(t, library, "结果助手", bot.KindAssistant)
	other := createChatBot(t, library, "另一助手", bot.KindAssistant)
	chat := newChatFixture(library, fakeChatModel{stream: func(_ context.Context, _ []ai.Text, delta func(string) error) error {
		return delta("## 可核验结果")
	}})
	regular, flagged := uuid.New().String(), uuid.New().String()
	for _, input := range []TurnInput{
		{ID: regular, Text: "普通对话"},
		{ID: flagged, Text: "请给出结果", ResultRequested: true},
	} {
		if err := chat.Send(ctx, owner, input, discardChatEvent); err != nil {
			t.Fatal(err)
		}
	}
	thread, reply := owner+":0", flagged+":assistant"
	if err := library.AcceptResult(ctx, owner, thread, regular+":assistant"); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("普通回复不能接受结果: %v", err)
	}
	if err := library.AcceptResult(ctx, other, thread, reply); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("拒绝跨 Bot 状态写入: %v", err)
	}
	if page, err := library.Messages(ctx, owner, thread, 0); err != nil || len(page.Messages) != 4 || page.Messages[3].Result != bot.ResultReady {
		t.Fatalf("确认前显示结果已就绪: %+v (%v)", page, err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := library.AcceptResult(ctx, owner, thread, reply); err != nil {
			t.Fatal(err)
		}
		if attempt == 0 {
			if _, err := db.ExecContext(ctx, "UPDATE bot_chat_replies SET result_accepted_at=1000 WHERE id=?", reply); err != nil {
				t.Fatal(err)
			}
		}
	}
	var accepted int64
	if err := db.QueryRowContext(ctx, "SELECT result_accepted_at FROM bot_chat_replies WHERE id=?", reply).Scan(&accepted); err != nil || accepted != 1000 {
		t.Fatalf("重复确认不应覆写首次时间: %d (%v)", accepted, err)
	}
	if page, err := library.Messages(ctx, owner, thread, 0); err != nil || len(page.Messages) != 4 || page.Messages[3].Result != bot.ResultAccepted {
		t.Fatalf("确认后显示结果已接受: %+v (%v)", page, err)
	}
}
