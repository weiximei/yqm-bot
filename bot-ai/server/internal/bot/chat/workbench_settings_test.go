package chat

import (
	"context"
	"errors"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"github.com/google/uuid"
)

// settingsTestModel 记录每轮正在使用的模型，模拟保存后仍在执行的已受理轮次。
type settingsTestModel struct {
	// name 是当前策略快照的模型。
	name string
	// stream 在测试中释放前保持首轮执行。
	stream func(context.Context, string, func(string) error) error
}

// TestAIConnectionPolicyControlsFutureTurns 验证启停和默认选择受版本保护，停用请求不写入历史。
func TestAIConnectionPolicyControlsFutureTurns(t *testing.T) {
	ctx := t.Context()
	db, lib := openDB(t, t.TempDir())
	botID := createChatBot(t, lib, "连接启停助手", bot.KindAssistant)
	model := settingsTestModel{name: "test", stream: func(_ context.Context, _ string, emit func(string) error) error {
		return emit("已启用")
	}}
	chat := NewChatService(NewChatRepository(db), model, map[bot.Provider]ai.Model{bot.ProviderClaude: model}, conversation.NewBudget())
	view, err := chat.SaveAIConnection(ctx, AIConnectionUpdate{Provider: bot.ProviderClaude, MakeDefault: true})
	if err != nil || view.DefaultProvider != bot.ProviderClaude || view.Version != 1 {
		t.Fatalf("默认连接未保存：%+v (%v)", view, err)
	}
	enabled := false
	if _, err := chat.SaveAIConnection(ctx, AIConnectionUpdate{Provider: bot.ProviderCodex, Enabled: &enabled}); !errors.Is(err, ErrWorkbenchSettingsConflict) {
		t.Fatalf("旧版本未返回冲突：%v", err)
	}
	if _, err := chat.SaveAIConnection(ctx, AIConnectionUpdate{Provider: bot.ProviderCodex, Version: 1, Enabled: &enabled}); err != nil {
		t.Fatal(err)
	}
	if err := chat.Send(ctx, botID, TurnInput{ID: uuid.NewString(), Text: "被拒绝的消息"}, discardChatEvent); !errors.Is(err, ai.ErrUnavailable) {
		t.Fatalf("停用连接后仍受理 Bot 消息：%v", err)
	}
	var turns int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM bot_chat_turns").Scan(&turns); err != nil || turns != 0 {
		t.Fatalf("停用连接后出现持久化轮次：%d (%v)", turns, err)
	}
	enabled = true
	if _, err := chat.SaveAIConnection(ctx, AIConnectionUpdate{Provider: bot.ProviderCodex, Version: 2, Enabled: &enabled}); err != nil {
		t.Fatal(err)
	}
	if err := chat.Send(ctx, botID, TurnInput{ID: uuid.NewString(), Text: "重新启用后的消息"}, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	if !ai.ValidModelID(ai.ModeACP, "custom-model[1m]") || ai.ValidModelID(ai.ModeACP, "bad\nmodel") || ai.ValidModelID(ai.ModeHTTP, "custom-model[1m]") {
		t.Fatal("模型 ID 校验未区分 ACP 目录与兼容 HTTP")
	}
}

// Mode 使用兼容 HTTP 测试分支，等级保持默认。
func (settingsTestModel) Mode() ai.Mode { return ai.ModeHTTP }

// Name 返回当前策略的模型。
func (model settingsTestModel) Name() string { return model.name }

// Stream 传递当前不可变模型快照。
func (model settingsTestModel) Stream(ctx context.Context, _ []ai.Text, emit func(string) error) error {
	return model.stream(ctx, model.name, emit)
}

// WithPreferences 返回新的策略快照，未设置时使用原有默认。
func (model settingsTestModel) WithPreferences(preferences ai.Preferences) ai.Model {
	if preferences.Model != "" {
		model.name = preferences.Model
	}
	return model
}

// TestWorkbenchSettingsModelSnapshot 验证全局改动可与运行并发，受理后继续使用各自的模型和版本。
func TestWorkbenchSettingsModelSnapshot(t *testing.T) {
	ctx := t.Context()
	db, lib := openDB(t, t.TempDir())
	botID := createChatBot(t, lib, "全局设置助手", bot.KindAssistant)
	first := TurnInput{ID: uuid.NewString(), Text: "受理时的模型"}
	second := TurnInput{ID: uuid.NewString(), Text: "后续使用模型"}
	started := make(chan string, 2)
	resume := make(chan struct{})
	chat := newChatFixture(lib, settingsTestModel{name: "base", stream: func(ctx context.Context, model string, emit func(string) error) error {
		started <- model
		select {
		case <-resume:
			return emit(model)
		case <-ctx.Done():
			return ctx.Err()
		}
	}})
	finished := make(chan error, 1)
	go func() { finished <- chat.Send(ctx, botID, first, discardChatEvent) }()
	select {
	case model := <-started:
		if model != "base" {
			t.Fatalf("首轮使用了错误的默认模型 %q", model)
		}
	case err := <-finished:
		t.Fatalf("首轮未进入模型 %v", err)
	}
	saved, err := chat.SaveAIPreferences(ctx, ai.ModeHTTP, 0, ai.Preferences{Model: "fixture/updated"})
	if err != nil || saved.Version != 1 {
		t.Fatalf("无法保存模型 %+v, %v", saved, err)
	}
	if _, err := chat.SaveAIPreferences(ctx, ai.ModeHTTP, 0, ai.Preferences{Model: "stale"}); !errors.Is(err, ErrWorkbenchSettingsConflict) {
		t.Fatalf("过期设置应返回冲突：%v", err)
	}
	close(resume)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	if err := chat.Send(ctx, botID, second, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	if model := <-started; model != saved.Preferences.Model {
		t.Fatalf("后续轮次未使用最新模型 %q", model)
	}
	for revision, id := range []string{first.ID, second.ID} {
		var stored int
		if err := db.QueryRowContext(ctx, "SELECT ai_settings_revision FROM bot_chat_turns WHERE id=?", id).Scan(&stored); err != nil || stored != revision {
			t.Fatalf("轮次设置修订错误 %d，预期 %d：%v", stored, revision, err)
		}
	}
}
