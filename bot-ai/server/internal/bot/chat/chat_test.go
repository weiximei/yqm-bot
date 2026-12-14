package chat

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
)

// fakeChatModel 是纯文本连接夹具，测试只通过传入的回调模拟流。
type fakeChatModel struct {
	// stream 是本次测试的上游响应脚本。
	stream func(context.Context, []ai.Text, func(string) error) error
}

// Mode 返回测试持久化使用的连接模式。
func (fakeChatModel) Mode() ai.Mode { return ai.ModeHTTP }

// Name 返回稳定的测试模型标识。
func (fakeChatModel) Name() string { return "fixture" }

// Stream 传递测试脚本的增量与结束语义。
func (m fakeChatModel) Stream(ctx context.Context, messages []ai.Text, delta func(string) error) error {
	return m.stream(ctx, messages, delta)
}

// TestChatAppendsToCurrentConversation 验证单聊归属、最近文本上下文、增量及重启读回。
func TestChatAppendsToCurrentConversation(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	db, library := openDB(t, root)
	id := createChatBot(t, library, "测试助手", bot.KindAssistant)
	older, active := id+":0", id+":1"
	if _, err := db.ExecContext(ctx, `INSERT INTO bot_conversations(id,bot_id,ordinal,configuration_version,active,create_time,update_time,message_count)
		VALUES(?,?,0,1,0,1000,1000,1),(?,?,1,1,1,1000,1000,1)`, older, id, active, id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO bot_messages(id,conversation_id,sequence,role,body,create_time,update_time)
		VALUES('first',?,1,'user','当前指定会话的历史',1000,1000),('second',?,1,'user','别的会话的历史',1000,1000)`, older, active); err != nil {
		t.Fatal(err)
	}
	var given []ai.Text
	chat := newChatFixture(library, fakeChatModel{stream: func(_ context.Context, messages []ai.Text, delta func(string) error) error {
		given = slices.Clone(messages)
		if err := delta("第一段"); err != nil {
			return err
		}
		return delta("第二段")
	}})
	input := TurnInput{ID: uuid.New().String(), ConversationID: older, Text: "新问题"}
	var events []TurnEvent
	if err := chat.Send(ctx, id, input, func(event TurnEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(given) != 3 || given[0].Role != ai.RoleSystem || given[1].Body != "当前指定会话的历史" || given[2].Body != input.Text {
		t.Fatalf("模型收到错误会话上下文：%+v", given)
	}
	if len(events) != 4 || events[0].ConversationID != older || events[1].Text != "第一段" || events[2].Text != "第二段" || events[3].State != TurnCompleted {
		t.Fatalf("错误的流事件：%+v", events)
	}
	if err := chat.Send(ctx, id, input, discardChatEvent); !errors.Is(err, ErrChatDuplicate) {
		t.Fatalf("重复请求未拒绝：%v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	_, library = openDB(t, root)
	page, err := library.Messages(ctx, id, older, 0)
	if err != nil || len(page.Messages) != 3 || page.Messages[2].State != TurnCompleted || page.Messages[2].Body != "第一段第二段" {
		t.Fatalf("重启后回复错误：%+v (%v)", page, err)
	}
	page, err = library.Messages(ctx, id, active, 0)
	if err != nil || len(page.Messages) != 1 || page.Messages[0].Body != "别的会话的历史" {
		t.Fatalf("其他会话被改写：%+v (%v)", page, err)
	}
}

// TestChatCancelKeepsPartial 验证并发占用、中断后的部分文本和拒绝未选成员的群聊请求。
func TestChatCancelKeepsPartial(t *testing.T) {
	_, library := openDB(t, t.TempDir())
	id := createChatBot(t, library, "测试助手", bot.KindAssistant)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ready := make(chan struct{})
	finished := make(chan error, 1)
	chat := newChatFixture(library, fakeChatModel{stream: func(ctx context.Context, _ []ai.Text, delta func(string) error) error {
		err := delta("已经返回的一段")
		close(ready)
		if err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	}})
	go func() {
		finished <- chat.Send(ctx, id, TurnInput{ID: uuid.New().String(), Text: "首次消息"}, discardChatEvent)
	}()
	select {
	case <-ready:
	case err := <-finished:
		t.Fatalf("请求未进入模型：%v", err)
	}
	if err := chat.Send(t.Context(), id, TurnInput{ID: uuid.New().String(), Text: "并发消息"}, discardChatEvent); !errors.Is(err, ErrChatBusy) {
		t.Fatalf("会话并发未阻止：%v", err)
	}
	cancel()
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Fatalf("意外的中断结果：%v", err)
	}
	page, err := library.Messages(t.Context(), id, id+":0", 0)
	if err != nil || len(page.Messages) != 2 || page.Messages[1].State != TurnInterrupted || page.Messages[1].Body != "已经返回的一段" {
		t.Fatalf("中断后部分回复错误：%+v (%v)", page, err)
	}
	other := createChatBot(t, library, "第二个助手", bot.KindAssistant)
	if err := chat.Send(t.Context(), other, TurnInput{ID: uuid.New().String(), ConversationID: id + ":0", Text: "错误归属"}, discardChatEvent); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("请求可跨 Bot 写消息：%v", err)
	}
	if err := library.Save(t.Context(), "", catalog.Form{Kind: bot.KindGroup, Name: "测试群", Avatar: bot.AvatarResearch, Provider: bot.ProviderCodex, Members: []string{id, other}}); err != nil {
		t.Fatal(err)
	}
	group, err := library.List(t.Context(), catalog.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if err := chat.Send(t.Context(), group.SelectedID, TurnInput{ID: uuid.New().String(), Text: "群消息"}, discardChatEvent); !errors.Is(err, bot.ErrInput) {
		t.Fatalf("未选择成员的群聊发送未拒绝：%v", err)
	}
}

// TestChatStopBeforeModelStarts 验证受理后可以立即停止，保存原始消息并跳过模型。
func TestChatStopBeforeModelStarts(t *testing.T) {
	ctx := t.Context()
	_, lib := openDB(t, t.TempDir())
	botID := createChatBot(t, lib, "测试助手", bot.KindAssistant)
	chat := newChatFixture(lib, fakeChatModel{stream: func(context.Context, []ai.Text, func(string) error) error {
		t.Fatal("停止后的回复不能调用模型")
		return nil
	}})
	input := TurnInput{ID: uuid.New().String(), Text: "立即停止"}
	var state TurnState
	err := chat.Send(ctx, botID, input, func(event TurnEvent) error {
		switch event.Kind {
		case ChatStarted:
			return chat.StopReply(botID, input.ID+":assistant")
		case ChatFinished:
			state = event.State
		}
		return nil
	})
	if err != nil || state != TurnInterrupted {
		t.Fatalf("单聊停止终态错误：%q (%v)", state, err)
	}
	page, err := lib.Messages(ctx, botID, botID+":0", 0)
	if err != nil || len(page.Messages) != 2 || page.Messages[0].Body != input.Text ||
		page.Messages[1].Body != "" || page.Messages[1].State != TurnInterrupted {
		t.Fatalf("SQLite 未保存单聊停止结果：%+v (%v)", page, err)
	}
}

// createChatBot 通过真实 Bot 写入口构造测试独立助手。
func createChatBot(t *testing.T, library *testLibrary, name string, kind bot.Kind) string {
	t.Helper()
	if err := library.Save(t.Context(), "", catalog.Form{Kind: kind, Name: name, Instructions: "保持简洁", Avatar: bot.AvatarResearch, Provider: bot.ProviderCodex}); err != nil {
		t.Fatal(err)
	}
	view, err := library.List(t.Context(), catalog.Query{})
	if err != nil || view.SelectedID == "" {
		t.Fatalf("读取新助手：%+v (%v)", view, err)
	}
	return view.SelectedID
}

// discardChatEvent 消费无需检查内容的测试事件，使请求正常推进。
func discardChatEvent(TurnEvent) error { return nil }

// newChatFixture 为使用 SQLite 的 Bot 测试装配正式的对话服务与仓库。
func newChatFixture(library *testLibrary, model ai.Model) *ChatService {
	return NewChatService(NewChatRepository(library.db), model, nil, conversation.NewBudget())
}

// botCatalog 为测试夹具保留可区分的目录服务嵌入名。
type botCatalog = catalog.Service

// testLibrary 集成测试共用同一临时库上的 Bot 目录和历史入口。
type testLibrary struct {
	*botCatalog
	*history.Service
	// db 用于装配和检查测试会话仓库。
	db *sql.DB
}

// openDB 打开测试临时库，并随测试结束释放连接。
func openDB(t *testing.T, root string) (*sql.DB, *testLibrary) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, &testLibrary{botCatalog: catalog.New(db), Service: history.New(db), db: db}
}
