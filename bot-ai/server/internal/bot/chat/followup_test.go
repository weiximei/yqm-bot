package chat

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
)

// TestPrepareFollowupReadsSettledConversation 验证草稿沿用 Desktop 格式且保持原库不变。
func TestPrepareFollowupReadsSettledConversation(t *testing.T) {
	ctx := t.Context()
	db, lib := openDB(t, t.TempDir())
	owner := createChatBot(t, lib, "资料助手", bot.KindAssistant)
	other := createChatBot(t, lib, "其他助手", bot.KindAssistant)
	input := TurnInput{ID: uuid.New().String(), Text: "原任务正文"}
	chat := newChatFixture(lib, fakeChatModel{stream: func(_ context.Context, _ []ai.Text, delta func(string) error) error {
		if err := delta("已保存的部分结果"); err != nil {
			return err
		}
		return ai.ErrUpstream
	}})
	if err := chat.Send(ctx, owner, input, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	thread, reply := owner+":0", input.ID+":assistant"
	before, err := lib.Messages(ctx, owner, thread, 0)
	if err != nil || len(before.Messages) != 2 || !before.Messages[1].CanPrepareFollowup {
		t.Fatalf("失败回复缺少准备入口：%+v (%v)", before, err)
	}
	draft, err := lib.PrepareFollowup(ctx, owner, thread, reply)
	const want = "请在核对当前项目后继续处理以下任务。\n\n原任务：原任务正文\n\n已保存的公开结果：已保存的部分结果"
	if err != nil || draft.Text != want {
		t.Fatalf("草稿不符合已保存结果：%q (%v)", draft.Text, err)
	}
	if _, err := lib.PrepareFollowup(ctx, other, thread, reply); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("获取了其他 Bot 的公开结果：%v", err)
	}
	after, err := lib.Messages(ctx, owner, thread, 0)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("准备草稿修改了消息：%+v (%v)", after, err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE bot_chat_turns SET state=?,deadline=0 WHERE id=?", TurnRunning, input.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE bot_chat_replies SET state=? WHERE turn_id=?", TurnRunning, input.ID); err != nil {
		t.Fatal(err)
	}
	unknown, err := lib.Messages(ctx, owner, thread, 0)
	if err != nil || len(unknown.Messages) != 2 || unknown.Messages[1].CanPrepareFollowup {
		t.Fatalf("未知终态出现准备入口：%+v (%v)", unknown, err)
	}
	if _, err := lib.PrepareFollowup(ctx, owner, thread, reply); !errors.Is(err, history.ErrFollowupUnavailable) {
		t.Fatalf("未知终态允许准备草稿：%v", err)
	}
}
