package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/compaction"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
)

// TestBotContextCompactionBackground 保证后台更新、重启读回、主动引用去重及关闭历史遵循同一会话边界。
func TestBotContextCompactionBackground(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	db, lib := openDB(t, root)
	botID := createChatBot(t, lib, "整理助手", bot.KindAssistant)
	thread := botID + ":0"
	var received []ai.Text
	model := fakeChatModel{stream: func(_ context.Context, messages []ai.Text, delta func(string) error) error {
		received = slices.Clone(messages)
		return delta("收到")
	}}
	chat := newChatFixture(lib, model)
	worker, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		chat.RunContextCompaction(worker)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})
	first := TurnInput{ID: uuid.New().String(), Text: "背景材料\n已确认约束：全稿保留原始单位"}
	if err := chat.Send(ctx, botID, first, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	for index := 1; index <= 10; index++ {
		input := TurnInput{ID: uuid.New().String(), ConversationID: thread, Text: fmt.Sprintf("草稿第 %d 段", index)}
		if err := chat.Send(ctx, botID, input, discardChatEvent); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := waitForContextSnapshot(t, chat.repository.read(), thread)
	if snapshot.Through != 10 || snapshot.Excerpts[0].ID != first.ID+":user" || snapshot.Excerpts[0].Body != "已确认约束：全稿保留原始单位" {
		t.Fatalf("没有按阈值保存早期上下文：%+v", snapshot)
	}
	stop()
	<-done
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, lib = openDB(t, root)
	chat = newChatFixture(lib, model)
	input := TurnInput{ID: uuid.New().String(), ConversationID: thread, Text: "请给出整合后的草稿"}
	if err := chat.Send(ctx, botID, input, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(received[1].Body, "全稿保留原始单位") || strings.Contains(received[1].Body, "背景材料") ||
		!slices.Contains(received, ai.Text{Role: ai.RoleUser, Body: "草稿第 10 段"}) || received[len(received)-1].Body != input.Text {
		t.Fatalf("快照重启读回或近期原文有误：%+v", received)
	}
	input.ID, input.QuotedMessageID = uuid.New().String(), first.ID+":user"
	if err := chat.Send(ctx, botID, input, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(received[1].Body, "全稿保留原始单位") || !strings.Contains(received[len(received)-2].Body, "全稿保留原始单位") {
		t.Fatalf("明确引用应以原文独立注入并从摘要排除：%+v", received)
	}
	if _, err := db.ExecContext(ctx, "UPDATE bot_context_snapshots SET excerpts='无效摘要' WHERE conversation_id=?", thread); err != nil {
		t.Fatal(err)
	}
	input.ID = uuid.New().String()
	if err := chat.Send(ctx, botID, input, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(received, ai.Text{Role: ai.RoleUser, Body: "草稿第 10 段"}) ||
		!strings.Contains(received[len(received)-2].Body, "全稿保留原始单位") || strings.Contains(received[1].Body, "压缩摘录") {
		t.Fatalf("无效缓存不应阻断发送或丢掉近期正文：%+v", received)
	}
	settings := chatsettings.Default()
	settings.Context = false
	if _, err := chat.SaveSettings(ctx, botID, chatsettings.SaveConversationSettings{ConversationID: thread, Settings: settings}); err != nil {
		t.Fatal(err)
	}
	input.ID = uuid.New().String()
	if err := chat.Send(ctx, botID, input, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	if len(received) != 3 || !strings.Contains(received[1].Body, "全稿保留原始单位") {
		t.Fatalf("关闭历史后的输入包含额外消息或缺失显式引用：%+v", received)
	}
	page, err := lib.Messages(ctx, botID, thread, 2)
	public, marshalErr := json.Marshal(page)
	if err != nil || marshalErr != nil || len(page.Messages) != 1 || page.Messages[0].Body != first.Text || strings.Contains(string(public), "压缩摘录") {
		t.Fatalf("后台摘要混入公开历史或改变原始正文：%+v (%v, %v)", page, err, marshalErr)
	}
}

// waitForContextSnapshot 等待单个后台任务提交，并以短时间上限报告失败。
func waitForContextSnapshot(t *testing.T, reader chatReader, conversationID string) compaction.Snapshot {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ticks := time.NewTicker(10 * time.Millisecond)
	defer ticks.Stop()
	for {
		snapshot, err := compaction.ReadSnapshot(ctx, reader.db, conversationID, math.MaxInt64)
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.Through > 0 {
			return snapshot
		}
		select {
		case <-ctx.Done():
			t.Fatal("后台没有在限定时间内提交摘要")
		case <-ticks.C:
		}
	}
}

// TestBotContextRetryCutoff 保证重试只选用原发送位置之前的快照。
func TestBotContextRetryCutoff(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	botID := createChatBot(t, lib, "重试助手", bot.KindAssistant)
	thread := botID + ":0"
	var received []ai.Text
	chat := newChatFixture(lib, fakeChatModel{stream: func(_ context.Context, messages []ai.Text, _ func(string) error) error {
		received = slices.Clone(messages)
		return ai.ErrUpstream
	}})
	first := TurnInput{ID: uuid.New().String(), Text: "此前确认的格式"}
	original := TurnInput{ID: uuid.New().String(), Text: "要重试的任务"}
	for _, input := range []TurnInput{first, original} {
		if err := chat.Send(ctx, botID, input, discardChatEvent); err != nil {
			t.Fatal(err)
		}
	}
	for _, excerpt := range []compaction.Excerpt{
		{ID: first.ID + ":user", Sequence: 1, Role: bot.MessageUser, Body: first.Text},
		{ID: original.ID + ":user", Sequence: 3, Role: bot.MessageUser, Body: "从原任务开始的快照"},
	} {
		if err := compaction.SaveSnapshot(ctx, chat.repository.db, thread, compaction.Snapshot{Through: excerpt.Sequence, Excerpts: []compaction.Excerpt{excerpt}}); err != nil {
			t.Fatal(err)
		}
	}
	retry := TurnInput{ID: uuid.New().String(), ConversationID: thread, RetryReplyID: original.ID + ":assistant"}
	if err := chat.Send(ctx, botID, retry, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	if len(received) != 3 || !strings.Contains(received[1].Body, first.Text) || received[2].Body != original.Text {
		t.Fatalf("重试的摘要越过原消息序号：%+v", received)
	}
}
