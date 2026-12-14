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
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
)

// TestGroupChatUsesCurrentThreadAndMember 验证成员归属、群上下文隔离与流式身份快照。
func TestGroupChatUsesCurrentThreadAndMember(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	db, lib := openDB(t, root)
	writerForm := catalog.Form{Kind: bot.KindAssistant, Name: "写作助手", Instructions: "写作助手的独立指令", Avatar: bot.AvatarWriter, Provider: bot.ProviderCodex}
	if err := lib.Save(ctx, "", writerForm); err != nil {
		t.Fatal(err)
	}
	view, err := lib.List(ctx, catalog.Query{})
	if err != nil {
		t.Fatal(err)
	}
	writer := view.SelectedID
	other := createChatBot(t, lib, "研究助手", bot.KindAssistant)
	outsider := createChatBot(t, lib, "非群成员", bot.KindAssistant)
	groupForm := catalog.Form{Kind: bot.KindGroup, Name: "资料组", Instructions: "不使用群聊占位指令", Avatar: bot.AvatarGeneral, Provider: bot.ProviderCodex, Members: []string{writer, other}}
	if err := lib.Save(ctx, "", groupForm); err != nil {
		t.Fatal(err)
	}
	view, err = lib.List(ctx, catalog.Query{})
	if err != nil {
		t.Fatal(err)
	}
	group := view.SelectedID
	current, different, private := group+":0", group+":1", writer+":0"
	if _, err := db.ExecContext(ctx, `INSERT INTO bot_conversations
		(id,bot_id,ordinal,configuration_version,active,create_time,update_time,message_count)
		VALUES(?,?,0,1,0,1000,1000,1),(?,?,1,1,1,1000,1000,1),(?,?,0,1,1,1000,1000,1)`,
		current, group, different, group, private, writer); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO bot_messages(id,conversation_id,sequence,role,body,speaker,create_time,update_time)
		VALUES('group-prev',?,1,'assistant','本群历史','研究助手',1000,1000),
		('other-thread',?,1,'user','另一个群会话','',1000,1000),('member-private',?,1,'user','成员私聊','',1000,1000)`,
		current, different, private); err != nil {
		t.Fatal(err)
	}
	var modelCalls int
	chat := newChatFixture(lib, fakeChatModel{stream: func(ctx context.Context, messages []ai.Text, delta func(string) error) error {
		modelCalls++
		if len(messages) != 3 || !strings.Contains(messages[0].Body, writerForm.Instructions) ||
			!strings.Contains(messages[0].Body, "资料组") || strings.Contains(messages[0].Body, groupForm.Instructions) ||
			messages[1].Body != "[研究助手] 本群历史" || messages[2].Body != "整理一下" {
			t.Fatalf("群聊上下文错误：%+v", messages)
		}
		// 流开始以后改名，既不能改变本轮展示，也不能替换稳定回复身份。
		renamed := writerForm
		renamed.Name, renamed.Avatar, renamed.Version = "更名后的助手", bot.AvatarMoon, 1
		if err := lib.Save(ctx, writer, renamed); err != nil {
			return err
		}
		return delta("群聊回复")
	}})
	for _, input := range []TurnInput{
		{ID: uuid.New().String(), ConversationID: current, Text: "没选成员"},
		{ID: uuid.New().String(), ConversationID: current, Text: "不能越界", MemberID: outsider},
	} {
		if err := chat.Send(ctx, group, input, discardChatEvent); !errors.Is(err, bot.ErrInput) {
			t.Fatalf("无效 @ 未拒绝：%v", err)
		}
	}
	if err := chat.Send(ctx, group, TurnInput{ID: uuid.New().String(), ConversationID: private, Text: "错误归属", MemberID: writer}, discardChatEvent); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("成员私聊地址未被拒绝：%v", err)
	}
	input := TurnInput{ID: uuid.New().String(), ConversationID: current, Text: "整理一下", MemberID: writer}
	var events []TurnEvent
	if err := chat.Send(ctx, group, input, func(event TurnEvent) error { events = append(events, event); return nil }); err != nil {
		t.Fatal(err)
	}
	if modelCalls != 1 || len(events) != 3 || events[0].Kind != ChatStarted || events[0].ConversationID != current ||
		events[0].UserText != "@写作助手 整理一下" || events[0].Speaker == nil || events[0].Speaker.ID != writer ||
		events[0].Speaker.Name != "写作助手" || events[0].Speaker.Avatar != bot.AvatarWriter || events[2].State != TurnCompleted {
		t.Fatalf("流事件缺少正确的群成员快照：%+v", events)
	}
	groupForm.Members = []string{other, outsider}
	groupForm.Version = 1
	if err := lib.Save(ctx, group, groupForm); err != nil {
		t.Fatal(err)
	}
	if err := chat.Send(ctx, group, TurnInput{ID: uuid.New().String(), ConversationID: current, Text: "旧页面的选择", MemberID: writer}, discardChatEvent); !errors.Is(err, bot.ErrInput) {
		t.Fatalf("已移出的成员仍被接受：%v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	_, reopened := openDB(t, root)
	page, err := reopened.Messages(ctx, group, current, 0)
	if err != nil || len(page.Messages) != 3 || page.Messages[1].Body != events[0].UserText ||
		page.Messages[2].Body != "群聊回复" || page.Messages[2].SpeakerID != writer ||
		page.Messages[2].Speaker != "写作助手" || page.Messages[2].SpeakerAvatar != bot.AvatarWriter {
		t.Fatalf("重启后群回复归属或内容错误：%+v (%v)", page, err)
	}
	for _, pair := range [][2]string{{group, different}, {writer, private}} {
		stored, err := reopened.Messages(ctx, pair[0], pair[1], 0)
		if err != nil || len(stored.Messages) != 1 {
			t.Fatalf("其他会话被写入：%+v (%v)", stored, err)
		}
	}
}

// TestGroupChatMultipleMembers 验证一次发出一条群消息、顺序调用和独立保存结果。
func TestGroupChatMultipleMembers(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	first := createChatBot(t, lib, "第一位", bot.KindAssistant)
	second := createChatBot(t, lib, "第二位", bot.KindAssistant)
	group := createMentionGroup(t, lib, first, second)
	var snapshots [][]ai.Text
	chat := newChatFixture(lib, fakeChatModel{stream: func(_ context.Context, messages []ai.Text, delta func(string) error) error {
		snapshots = append(snapshots, slices.Clone(messages))
		if len(snapshots) == 1 {
			if err := delta("第一位的部分回复"); err != nil {
				return err
			}
			return ai.ErrUpstream
		}
		return delta("第二位的完整回复")
	}})
	if err := chat.Send(ctx, group, TurnInput{ID: uuid.New().String(), Text: "重复指定", MemberIDs: []string{first, first}}, discardChatEvent); !errors.Is(err, bot.ErrInput) {
		t.Fatalf("重复成员未拒绝：%v", err)
	}
	input := TurnInput{ID: uuid.New().String(), Text: "分别评审", MemberIDs: []string{first, second}}
	var events []TurnEvent
	if err := chat.Send(ctx, group, input, func(event TurnEvent) error { events = append(events, event); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(snapshots) != 2 || !strings.Contains(snapshots[0][0].Body, "第一位") || !strings.Contains(snapshots[1][0].Body, "第二位") ||
		!slices.Equal(snapshots[0][1:], snapshots[1][1:]) {
		t.Fatalf("请求使用了不同的公开上下文或错误成员：%+v", snapshots)
	}
	if len(events) != 8 || len(events[0].Replies) != 2 || events[3].State != TurnFailed || events[6].State != TurnCompleted ||
		events[3].ReplyID != events[0].Replies[0].ID || events[6].ReplyID != events[0].Replies[1].ID || events[7].State != TurnFailed {
		t.Fatalf("成员事件顺序或状态异常：%+v", events)
	}
	if err := chat.Send(ctx, group, input, discardChatEvent); !errors.Is(err, ErrChatDuplicate) {
		t.Fatalf("原消息重复受理：%v", err)
	}
	threadPage, err := lib.Messages(ctx, group, group+":0", 0)
	if err != nil || len(threadPage.Messages) != 3 || threadPage.Messages[0].Body != "@第一位 @第二位 分别评审" ||
		threadPage.Messages[1].SpeakerID != first || threadPage.Messages[1].State != TurnFailed || threadPage.Messages[1].Body != "第一位的部分回复" ||
		threadPage.Messages[2].SpeakerID != second || threadPage.Messages[2].State != TurnCompleted || threadPage.Messages[2].Body != "第二位的完整回复" {
		t.Fatalf("SQLite 群消息及成员结果错误：%+v (%v)", threadPage, err)
	}
	for _, reply := range threadPage.Messages[1:] {
		if reply.Source == nil || reply.Source.ID != threadPage.Messages[0].ID || reply.Source.Summary != threadPage.Messages[0].Body {
			t.Fatalf("同一条群消息的各个回复须共享来源：%+v", reply.Source)
		}
	}
}

// TestGroupChatAllUsesAcceptedMembership 验证全员轮次使用受理时的顺序，编辑只影响下一轮。
func TestGroupChatAllUsesAcceptedMembership(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	first := createChatBot(t, lib, "第一位", bot.KindAssistant)
	retired := createChatBot(t, lib, "第二位", bot.KindAssistant)
	newcomer := createChatBot(t, lib, "后来者", bot.KindAssistant)
	group := createMentionGroup(t, lib, retired, first)
	names := []string{"后来者", "第一位", "第二位", "第二位", "第一位"}
	calls := 0
	chat := newChatFixture(lib, fakeChatModel{stream: func(_ context.Context, messages []ai.Text, delta func(string) error) error {
		if calls >= len(names) {
			t.Fatal("全员轮次触发了额外的模型调用")
		}
		name := names[calls]
		calls++
		if !strings.Contains(messages[0].Body, "「"+name+"」") {
			t.Fatalf("模型收到错误的成员身份：%q", messages[0].Body)
		}
		return delta(name + "的回复")
	}})
	updateGroup := func(version int, ids ...string) error {
		return lib.Save(ctx, group, catalog.Form{Kind: bot.KindGroup, Name: "多人临时群",
			Avatar: bot.AvatarGeneral, Provider: bot.ProviderCodex, Members: ids, Version: version})
	}
	if err := updateGroup(1, newcomer, first, retired); err != nil {
		t.Fatal(err)
	}
	input := TurnInput{ID: uuid.New().String(), Text: "请检查", Audience: ChatAudienceAll}
	err := chat.Send(ctx, group, input, func(event TurnEvent) error {
		if event.Kind != ChatStarted {
			return nil
		}
		var ids []string
		for _, reply := range event.Replies {
			ids = append(ids, reply.Speaker.ID)
		}
		if event.UserText != "@全员 请检查" || !slices.Equal(ids, []string{newcomer, first, retired}) {
			t.Fatalf("全员消息或受理顺序有误：%+v", event)
		}
		return updateGroup(2, retired, first)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := chat.Send(ctx, group, input, discardChatEvent); !errors.Is(err, ErrChatDuplicate) {
		t.Fatalf("重复请求未去重：%v", err)
	}
	next := TurnInput{ID: uuid.New().String(), ConversationID: group + ":0", Text: "再检查", Audience: ChatAudienceAll}
	if err := chat.Send(ctx, group, next, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	page, err := lib.Messages(ctx, group, next.ConversationID, 0)
	if err != nil || calls != 5 || len(page.Messages) != 7 {
		t.Fatalf("群会话应保存两条用户消息和五条回复：%+v，调用 %d 次（%v）", page, calls, err)
	}
	if page.Messages[0].Body != "@全员 请检查" || page.Messages[4].Body != "@全员 再检查" {
		t.Fatalf("全员标签未保存：%+v", page.Messages)
	}
	var responders []string
	for _, message := range page.Messages {
		if message.Role == bot.MessageAssistant {
			if message.State != TurnCompleted {
				t.Fatalf("成员回复未正常结算：%+v", message)
			}
			responders = append(responders, message.SpeakerID)
		}
	}
	if !slices.Equal(responders, []string{newcomer, first, retired, retired, first}) {
		t.Fatalf("SQLite 中的回复者或顺序错误：%v", responders)
	}
}

// TestGroupChatAllRejectsInvalidRequests 验证受众互斥、单聊限制与连接检查均在写入前完成。
func TestGroupChatAllRejectsInvalidRequests(t *testing.T) {
	ctx := t.Context()
	db, lib := openDB(t, t.TempDir())
	first := createChatBot(t, lib, "Codex 助手", bot.KindAssistant)
	if err := lib.Save(ctx, "", catalog.Form{Kind: bot.KindAssistant, Name: "其他助手", Instructions: "测试不可用连接", Avatar: bot.AvatarGeneral, Provider: bot.ProviderClaude}); err != nil {
		t.Fatal(err)
	}
	view, err := lib.List(ctx, catalog.Query{})
	if err != nil {
		t.Fatal(err)
	}
	group := createMentionGroup(t, lib, first, view.SelectedID)
	chat := newChatFixture(lib, fakeChatModel{stream: func(context.Context, []ai.Text, func(string) error) error {
		t.Fatal("无效全员请求不能调用模型")
		return nil
	}})
	request := TurnInput{ID: uuid.New().String(), Text: "请检查", Audience: ChatAudienceAll}
	both := request
	both.MemberIDs = []string{first}
	old := request
	old.MemberID = first
	unknown := request
	unknown.Audience = ChatAudience("unknown")
	for _, input := range []TurnInput{both, old, unknown} {
		if err := chat.Send(ctx, group, input, discardChatEvent); !errors.Is(err, bot.ErrInput) {
			t.Fatalf("无效受众字段未拒绝：%+v (%v)", input, err)
		}
	}
	if err := chat.Send(ctx, first, request, discardChatEvent); !errors.Is(err, bot.ErrInput) {
		t.Fatalf("单聊使用全员未拒绝：%v", err)
	}
	if err := chat.Send(ctx, group, request, discardChatEvent); !errors.Is(err, ai.ErrUnavailable) {
		t.Fatalf("全员中的连接不可用应在受理前返回：%v", err)
	}
	for _, query := range []string{"SELECT count(*) FROM bot_conversations", "SELECT count(*) FROM bot_chat_turns", "SELECT count(*) FROM bot_messages"} {
		var count int
		if err := db.QueryRowContext(ctx, query).Scan(&count); err != nil || count != 0 {
			t.Fatalf("无效全员请求写入了会话、轮次或消息：%d (%v)", count, err)
		}
	}
}

// TestGroupChatCancelsQueuedMembers 确保关闭客户端时跳过排队成员并保存已收到正文。
func TestGroupChatCancelsQueuedMembers(t *testing.T) {
	_, lib := openDB(t, t.TempDir())
	first := createChatBot(t, lib, "第一位", bot.KindAssistant)
	second := createChatBot(t, lib, "第二位", bot.KindAssistant)
	group := createMentionGroup(t, lib, first, second)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	modelCalls := 0
	chat := newChatFixture(lib, fakeChatModel{stream: func(ctx context.Context, _ []ai.Text, delta func(string) error) error {
		modelCalls++
		if err := delta("发送到一半"); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	}})
	err := chat.Send(ctx, group, TurnInput{ID: uuid.New().String(), Text: "中断案例", MemberIDs: []string{first, second}}, func(event TurnEvent) error {
		if event.Kind == ChatDelta {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || modelCalls != 1 {
		t.Fatalf("中断后还调用了排队成员：%d (%v)", modelCalls, err)
	}
	threadPage, err := lib.Messages(t.Context(), group, group+":0", 0)
	if err != nil || len(threadPage.Messages) != 3 || threadPage.Messages[1].State != TurnInterrupted ||
		threadPage.Messages[1].Body != "发送到一半" || threadPage.Messages[2].State != TurnInterrupted || threadPage.Messages[2].Body != "" {
		t.Fatalf("中断后的群聊回复不一致：%+v (%v)", threadPage, err)
	}
}

// TestGroupChatStopReplyKeepsOtherMembers 验证停止按群归属隔离，并继续运行后续成员。
func TestGroupChatStopReplyKeepsOtherMembers(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	first := createChatBot(t, lib, "第一位", bot.KindAssistant)
	second := createChatBot(t, lib, "第二位", bot.KindAssistant)
	group := createMentionGroup(t, lib, first, second)
	input := TurnInput{ID: uuid.New().String(), Text: "分别回复", Audience: ChatAudienceAll}
	firstReplyID := input.ID + ":assistant"
	secondReplyID := firstReplyID + ":" + second
	calls := 0
	chat := newChatFixture(lib, fakeChatModel{stream: func(ctx context.Context, _ []ai.Text, delta func(string) error) error {
		calls++
		if calls == 1 {
			if err := delta("已收到的正文"); err != nil {
				return err
			}
			return ctx.Err()
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return delta("第二位完整回复")
	}})
	var states []TurnState
	err := chat.Send(ctx, group, input, func(event TurnEvent) error {
		switch {
		case event.Kind == ChatDelta && event.ReplyID == firstReplyID:
			if err := chat.StopReply(first, firstReplyID); !errors.Is(err, bot.ErrMissing) {
				t.Fatalf("成员单聊入口可停止群聊回复：%v", err)
			}
			if err := chat.StopReply(group, secondReplyID); !errors.Is(err, bot.ErrMissing) {
				t.Fatalf("未开始的回复可被停止：%v", err)
			}
			if err := chat.StopReply(group, firstReplyID); err != nil {
				return err
			}
			return chat.StopReply(group, firstReplyID)
		case event.Kind == ChatReplyStarted && event.ReplyID == secondReplyID:
			if err := chat.StopReply(group, firstReplyID); !errors.Is(err, bot.ErrMissing) {
				t.Fatalf("已经离开的回复仍可停止：%v", err)
			}
		case event.Kind == ChatReplyFinished || event.Kind == ChatFinished:
			states = append(states, event.State)
		}
		return nil
	})
	if err != nil || calls != 2 || !slices.Equal(states, []TurnState{TurnInterrupted, TurnCompleted, TurnInterrupted}) {
		t.Fatalf("停止影响了其他回复或终态异常：%v，调用 %d 次（%v）", states, calls, err)
	}
	page, err := lib.Messages(ctx, group, group+":0", 0)
	if err != nil || len(page.Messages) != 3 || page.Messages[1].Body != "已收到的正文" ||
		page.Messages[1].State != TurnInterrupted || page.Messages[2].Body != "第二位完整回复" ||
		page.Messages[2].State != TurnCompleted {
		t.Fatalf("SQLite 未保存正确的成员结果：%+v (%v)", page, err)
	}
}

// createMentionGroup 通过公开写入口创建群组并取得选中身份。
func createMentionGroup(t *testing.T, lib *testLibrary, members ...string) string {
	t.Helper()
	form := catalog.Form{Kind: bot.KindGroup, Name: "多人临时群", Avatar: bot.AvatarGeneral, Provider: bot.ProviderCodex, Members: members}
	if err := lib.Save(t.Context(), "", form); err != nil {
		t.Fatal(err)
	}
	view, err := lib.List(t.Context(), catalog.Query{})
	if err != nil || view.SelectedID == "" {
		t.Fatalf("取得新群组：%+v (%v)", view, err)
	}
	return view.SelectedID
}
