package chat

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// withGroupPlanner 让同一普通模型连接按协调请求和成员执行请求返回不同的夹具结果。
func withGroupPlanner(model fakeChatModel, research, writer string) fakeChatModel {
	return fakeChatModel{stream: func(ctx context.Context, messages []ai.Text, delta func(string) error) error {
		if messages[0].Role != ai.RoleSystem || !strings.HasPrefix(messages[0].Body, "你是当前群聊的负责人。") {
			return model.Stream(ctx, messages, delta)
		}
		if strings.Contains(messages[len(messages)-1].Body, "最后继续调研") {
			return delta(`{"action":"assign","steps":[{"memberId":"非群成员","task":"非法步骤"}]}`)
		}
		plan, err := json.Marshal(map[string]any{"action": "assign", "steps": []map[string]string{
			{"memberId": research, "task": "调研竞品"},
			{"memberId": writer, "task": "根据上游结果撰写文案"},
		}})
		if err != nil {
			return err
		}
		return delta(string(plan))
	}}
}

// TestAutomaticGroupWorkbenchReplyKeepsOnlySource 验证工作台接管时原消息可读，群成员不执行也不留下空回复。
func TestAutomaticGroupWorkbenchReplyKeepsOnlySource(t *testing.T) {
	ctx := t.Context()
	db, lib := openDB(t, t.TempDir())
	research := createChatBot(t, lib, "研究助手", bot.KindAssistant)
	writer := createChatBot(t, lib, "写作伙伴", bot.KindAssistant)
	group := createMentionGroup(t, lib, research, writer)
	chat := newChatFixture(lib, withGroupPlanner(fakeChatModel{stream: func(context.Context, []ai.Text, func(string) error) error {
		t.Error("工作台接管后不应启动群成员")
		return nil
	}}, research, writer))
	chat.SetTestingCollector(func(context.Context, string, string, string, []ai.Text) string {
		return "请确认工作台的运行预览。"
	})
	input := TurnInput{ID: uuid.New().String(), Text: "先对比竞品，再写一段产品文案", Audience: ChatAudienceAuto}
	if err := chat.Send(ctx, group, input, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	thread := group + ":0"
	page, err := lib.Messages(ctx, group, thread, 0)
	if err != nil || len(page.Messages) != 1 || page.Messages[0].ID != input.ID+":user" || page.Messages[0].Dispatch != nil {
		t.Fatalf("应只保留没有群调度快照的原消息：%+v %v", page, err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT message_count FROM bot_conversations WHERE id=?`, thread).Scan(&count); err != nil || count != 1 {
		t.Fatalf("会话条数须和可见历史一致：%d %v", count, err)
	}
}

// TestAutomaticGroupRelayQueuesBusyMember 验证上游先保存、成员接手前排队和原始消息归属。
func TestAutomaticGroupRelayQueuesBusyMember(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, lib := openDB(t, t.TempDir())
	research := createChatBot(t, lib, "研究助手", bot.KindAssistant)
	writer := createChatBot(t, lib, "写作伙伴", bot.KindAssistant)
	group := createMentionGroup(t, lib, research, writer)
	busy, release := make(chan struct{}), make(chan struct{})
	autoPrompt := "先对比竞品，再写一段产品文案"
	chat := newChatFixture(lib, withGroupPlanner(fakeChatModel{stream: func(ctx context.Context, messages []ai.Text, delta func(string) error) error {
		if messages[len(messages)-1].Body == "占用写作成员" {
			close(busy)
			select {
			case <-release:
				return delta("完成原独立任务")
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if strings.Contains(messages[len(messages)-2].Body, "上游已保存结果") {
			if messages[len(messages)-1].Body != autoPrompt {
				t.Error("接力未保留最初用户消息")
			}
			return delta("下游交付成稿")
		}
		return delta("上游已保存结果")
	}}, research, writer))
	thread, err := lib.CreateConversation(ctx, group, uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	settings := chatsettings.Default()
	settings.Context = false
	if _, err := chat.SaveSettings(ctx, group, chatsettings.SaveConversationSettings{ConversationID: thread.ID, Settings: settings}); err != nil {
		t.Fatal(err)
	}
	directDone, groupDone := make(chan error, 1), make(chan error, 1)
	go func() {
		directDone <- chat.Send(ctx, writer, TurnInput{ID: uuid.New().String(), Text: "占用写作成员"}, discardChatEvent)
	}()
	select {
	case <-busy:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	seenQueue := make(chan struct{}, 1)
	input := TurnInput{ID: uuid.New().String(), ConversationID: thread.ID, Audience: ChatAudienceAuto, Text: autoPrompt}
	go func() {
		groupDone <- chat.Send(ctx, group, input, func(event TurnEvent) error {
			if event.Dispatch != nil && len(event.Dispatch.Steps) == 2 && event.Dispatch.Steps[1].State == conversation.GroupStepQueued {
				seenQueue <- struct{}{}
			}
			return nil
		})
	}()
	select {
	case <-seenQueue:
	case err := <-groupDone:
		t.Fatalf("没有等待忙碌成员：%v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	close(release)
	if err := <-directDone; err != nil {
		t.Fatal(err)
	}
	if err := <-groupDone; err != nil {
		t.Fatal(err)
	}
	page, err := lib.Messages(ctx, group, thread.ID, 0)
	if err != nil || len(page.Messages) != 3 {
		t.Fatalf("历史未保存完整：%+v %v", page, err)
	}
	source, first, second := page.Messages[0], page.Messages[1], page.Messages[2]
	if source.Body != autoPrompt || source.Dispatch == nil || source.Dispatch.Phase != conversation.GroupComplete ||
		source.Dispatch.Reason != "分工步骤已完成，当前连接无法执行独立交付复核。" ||
		first.Source == nil || second.Source == nil || first.Source.ID != source.ID || second.Source.ID != source.ID ||
		second.Body != "下游交付成稿" || second.Dispatch.Steps[1].After != first.ID {
		t.Fatalf("接力结果或来源错误：%+v", page)
	}
}

// TestAutomaticGroupReassignmentKeepsSource 验证待指定的任务可以显式安排且不会复制用户消息。
func TestAutomaticGroupReassignmentKeepsSource(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	research := createChatBot(t, lib, "研究助手", bot.KindAssistant)
	writer := createChatBot(t, lib, "写作伙伴", bot.KindAssistant)
	group := createMentionGroup(t, lib, research, writer)
	var calls int
	chat := newChatFixture(lib, withGroupPlanner(fakeChatModel{stream: func(_ context.Context, _ []ai.Text, delta func(string) error) error {
		calls++
		return delta("处理完成")
	}}, research, writer))
	input := TurnInput{ID: uuid.New().String(), Text: "先调研竞品，再写文案，最后继续调研", Audience: ChatAudienceAuto}
	if err := chat.Send(ctx, group, input, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	thread := group + ":0"
	page, err := lib.Messages(ctx, group, thread, 0)
	if err != nil || calls != 0 || len(page.Messages) != 1 || page.Messages[0].Dispatch == nil || page.Messages[0].Dispatch.Phase != conversation.GroupNeedsMember {
		t.Fatalf("未保留待指定输入：%+v %v", page, err)
	}
	request := TurnInput{ID: uuid.New().String(), ConversationID: thread, GroupSourceID: input.ID + ":user", MemberIDs: []string{writer}}
	if err := chat.Send(ctx, group, request, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	page, err = lib.Messages(ctx, group, thread, 0)
	if err != nil || calls != 1 || len(page.Messages) != 2 || page.Messages[1].Source == nil || page.Messages[1].Source.ID != page.Messages[0].ID || page.Messages[0].Dispatch.Phase != conversation.GroupComplete {
		t.Fatalf("重新安排后来源或完成状态错误：%+v %v", page, err)
	}
}

// TestAutomaticGroupFailurePreventsRelay 验证上游失败后不启动下游并保留失败终态。
func TestAutomaticGroupFailurePreventsRelay(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	research := createChatBot(t, lib, "研究助手", bot.KindAssistant)
	writer := createChatBot(t, lib, "写作伙伴", bot.KindAssistant)
	group := createMentionGroup(t, lib, research, writer)
	var calls int
	chat := newChatFixture(lib, withGroupPlanner(fakeChatModel{stream: func(_ context.Context, _ []ai.Text, _ func(string) error) error { calls++; return ai.ErrUpstream }}, research, writer))
	input := TurnInput{ID: uuid.New().String(), Text: "先调研，再写一段文案", Audience: ChatAudienceAuto}
	if err := chat.Send(ctx, group, input, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	page, err := lib.Messages(ctx, group, group+":0", 0)
	if err != nil || calls != 1 || len(page.Messages) != 3 || page.Messages[0].Dispatch == nil || page.Messages[0].Dispatch.Phase != conversation.GroupIncomplete || page.Messages[2].State != TurnInterrupted {
		t.Fatalf("失败后的依赖继续运行：%+v %v", page, err)
	}
}

// TestAutomaticGroupStopSettlesRound 验证停止整轮后保存部分正文，并跳过后续接力。
func TestAutomaticGroupStopSettlesRound(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, lib := openDB(t, t.TempDir())
	research := createChatBot(t, lib, "研究助手", bot.KindAssistant)
	writer := createChatBot(t, lib, "写作伙伴", bot.KindAssistant)
	group := createMentionGroup(t, lib, research, writer)
	running := make(chan struct{}, 1)
	var calls int
	chat := newChatFixture(lib, withGroupPlanner(fakeChatModel{stream: func(ctx context.Context, _ []ai.Text, delta func(string) error) error {
		calls++
		if err := delta("已收到的部分调研"); err != nil {
			return err
		}
		running <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	}}, research, writer))
	input := TurnInput{ID: uuid.New().String(), Text: "先调研，再写一段文案", Audience: ChatAudienceAuto}
	done := make(chan error, 1)
	go func() { done <- chat.Send(ctx, group, input, discardChatEvent) }()
	select {
	case <-running:
	case err := <-done:
		t.Fatalf("未启动首项任务：%v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := chat.StopGroup(group, input.ID); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	page, err := lib.Messages(ctx, group, group+":0", 0)
	if err != nil || calls != 1 || len(page.Messages) != 3 {
		t.Fatalf("停止后的轮次记录无效：%+v %v", page, err)
	}
	source, first, last := page.Messages[0], page.Messages[1], page.Messages[2]
	if source.Dispatch == nil || source.Dispatch.Phase != conversation.GroupCancelled ||
		first.Source == nil || first.Source.ID != source.ID || first.Body != "已收到的部分调研" ||
		last.State != TurnInterrupted || last.Body != "" {
		t.Fatalf("停止未结算整轮或原消息关系丢失：%+v", page)
	}
}
