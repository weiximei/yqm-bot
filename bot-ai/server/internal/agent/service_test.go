package agent_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"github.com/google/uuid"
)

// promptRecorder 收集测试轮次实际发送给模型的角色和文本。
type promptRecorder struct {
	// last 保存最近一次模型输入，由串行测试核对。
	last []ai.Text
}

// Name 返回固定的测试连接名称。
func (*promptRecorder) Name() string { return "fixture" }

// Mode 使用当前工作台的 ACP 文本对话方式。
func (*promptRecorder) Mode() ai.Mode { return ai.ModeACP }

// Stream 保留本次模型输入并返回确定的公开回复。
func (model *promptRecorder) Stream(_ context.Context, messages []ai.Text, emit func(string) error) error {
	model.last = messages
	return emit("正常结论")
}

// TestClaudeLegacyToolTextIsNotReplayed 验证已经保存的受污染轮次可安全读回及续接。
func TestClaudeLegacyToolTextIsNotReplayed(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	model := &promptRecorder{}
	service := agent.NewService(agent.NewRepository(db), map[ai.Provider]ai.Model{ai.ProviderClaude: model}, conversation.NewBudget())
	session, err := service.CreateSession(ctx, uuid.NewString(), "", ai.ProviderClaude)
	if err != nil {
		t.Fatal(err)
	}
	send := func(text string) string {
		t.Helper()
		id := uuid.NewString()
		if err := service.Send(ctx, session.ID, agent.Input{ID: id, Text: text}, func(conversation.TurnEvent) error { return nil }); err != nil {
			t.Fatal(err)
		}
		return id
	}
	send("请记住上一轮结果")
	legacy := send("请保留原任务")
	const raw = "早期公开进度\n<｜｜DSML｜｜ calls>旧工具内容"
	if _, err := db.ExecContext(ctx, "UPDATE agent_turns SET reply=? WHERE id=?", raw, legacy); err != nil {
		t.Fatal(err)
	}
	turns, err := service.Turns(ctx, session.ID)
	if err != nil || len(turns) != 2 {
		t.Fatalf("无法读回旧轮次: %+v (%v)", turns, err)
	}
	if last := turns[1]; last.State != conversation.TurnFailed || last.Issue != agent.TurnIssueToolProtocol || last.Reply != "早期公开进度\n" {
		t.Fatalf("旧工具文本未正确隔离：%+v", last)
	}
	send("继续")
	want := []ai.Text{
		{Role: ai.RoleUser, Body: "请记住上一轮结果"},
		{Role: ai.RoleAssistant, Body: "正常结论"},
		{Role: ai.RoleUser, Body: "请保留原任务"},
		{Role: ai.RoleUser, Body: "继续"},
	}
	if !reflect.DeepEqual(model.last, want) {
		t.Fatalf("上下文续接得到 %+v，期望 %+v", model.last, want)
	}
	var saved string
	if err := db.QueryRowContext(ctx, "SELECT reply FROM agent_turns WHERE id=?", legacy).Scan(&saved); err != nil || saved != raw {
		t.Fatalf("历史原件被改写：%q (%v)", saved, err)
	}
}

// waitingModel 在写一段公开正文后等待取消，用于验证两个服务的共享额度和独立取消边界。
type waitingModel struct {
	// started 记录本轮正文已经进入消费端。
	started chan struct{}
}

// Mode 使用测试中的本机接入协议。
func (waitingModel) Mode() ai.Mode { return ai.ModeACP }

// Name 固定为测试模型标识。
func (waitingModel) Name() string { return "fixture" }

// Stream 先返回部分正文，再等待调用者取消。
func (m waitingModel) Stream(ctx context.Context, _ []ai.Text, emit func(string) error) error {
	if err := emit("已收到的部分正文"); err != nil {
		return err
	}
	m.started <- struct{}{}
	<-ctx.Done()
	return ctx.Err()
}

// TestBotAndAgentShareBudgetAndIsolateStops 验证拆分后仍共享四轮额度，两套停止入口各自鉴别轮次。
func TestBotAndAgentShareBudgetAndIsolateStops(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	library := catalog.New(db)
	if err := library.Save(ctx, "", catalog.Form{
		Kind: bot.KindAssistant, Name: "助手", Instructions: "只输出文本", Provider: ai.ProviderCodex, Avatar: bot.AvatarResearch,
	}); err != nil {
		t.Fatal(err)
	}
	view, err := library.List(ctx, catalog.Query{})
	if err != nil || view.SelectedID == "" {
		t.Fatalf("读取测试 Bot 失败：%v", err)
	}
	botID := view.SelectedID
	budget := conversation.NewBudget()
	model := waitingModel{started: make(chan struct{}, 4)}
	chat := botchat.NewChatService(botchat.NewChatRepository(db), model, nil, budget)
	agents := agent.NewService(agent.NewRepository(db), map[ai.Provider]ai.Model{ai.ProviderClaude: model}, budget)

	var sessions []agent.Session
	for range 4 {
		item, err := agents.CreateSession(ctx, uuid.NewString(), "", ai.ProviderClaude)
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, item)
	}
	draft, err := agents.SaveDraft(ctx, sessions[0].ID, sessions[0].Revision, "留给下一轮")
	if err != nil || draft.Draft != "留给下一轮" || draft.Revision != sessions[0].Revision+1 {
		t.Fatalf("独立草稿保存失败：%+v (%v)", draft, err)
	}
	if _, err := agents.SaveDraft(ctx, sessions[0].ID, sessions[0].Revision, "旧草稿"); !errors.Is(err, conversation.ErrSettingsConflict) {
		t.Fatalf("旧草稿版本得到 %v", err)
	}
	complete := make(chan error, 4)
	emit := func(conversation.TurnEvent) error { return nil }
	botTurn := uuid.NewString()
	go func() { complete <- chat.Send(ctx, botID, botchat.TurnInput{ID: botTurn, Text: "Bot 任务"}, emit) }()
	turns := make([]string, 0, 3)
	for _, session := range sessions[:3] {
		turnID := uuid.NewString()
		turns = append(turns, turnID)
		go func() { complete <- agents.Send(ctx, session.ID, agent.Input{ID: turnID, Text: "Agent 任务"}, emit) }()
	}
	for range 4 {
		select {
		case <-model.started:
		case err := <-complete:
			t.Fatalf("轮次在停止前返回：%v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if err := agents.Send(ctx, sessions[3].ID, agent.Input{ID: uuid.NewString(), Text: "第五轮"}, emit); !errors.Is(err, conversation.ErrBusy) {
		t.Fatalf("第五轮应被共享额度拒绝，得到 %v", err)
	}
	if err := agents.Stop(botTurn + ":assistant"); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("Agent 停止接口接收了 Bot 回复：%v", err)
	}
	if err := chat.StopReply(botID, turns[0]); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("Bot 停止接口接收了 Agent 轮次：%v", err)
	}
	if err := chat.StopReply(botID, botTurn+":assistant"); err != nil {
		t.Fatal(err)
	}
	for _, id := range turns {
		if err := agents.Stop(id); err != nil {
			t.Fatal(err)
		}
	}
	for range 4 {
		select {
		case err := <-complete:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	items, err := agents.Turns(ctx, sessions[0].ID)
	if err != nil || len(items) != 1 || items[0].State != conversation.TurnInterrupted || items[0].Reply != "已收到的部分正文" {
		t.Fatalf("中断轮次未保留部分正文：%+v (%v)", items, err)
	}
	for range 4 {
		release, ok := budget.TryAcquire()
		if !ok {
			t.Fatal("停止后没有归还全部配额")
		}
		defer release()
	}
}
