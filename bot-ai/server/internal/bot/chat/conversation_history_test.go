package chat

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
)

// TestConversationHistoryScopesAndDeletion 验证检索、跨 Bot 定位和软删除后的预览边界。
func TestConversationHistoryScopesAndDeletion(t *testing.T) {
	ctx := t.Context()
	db, lib := openDB(t, t.TempDir())
	first := createChatBot(t, lib, "资料机器人", bot.KindAssistant)
	second := createChatBot(t, lib, "另一助手", bot.KindAssistant)
	for _, id := range []string{first, second} {
		if _, err := db.ExecContext(ctx, "UPDATE bots SET directory=? WHERE id=?", "/tmp/样本 项目", id); err != nil {
			t.Fatal(err)
		}
	}
	older, err := lib.CreateConversation(ctx, first, uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	running, err := lib.CreateConversation(ctx, first, uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	other, err := lib.CreateConversation(ctx, second, uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Select(ctx, first); err != nil {
		t.Fatal(err)
	}
	chat := newChatFixture(lib, fakeChatModel{stream: func(ctx context.Context, _ []ai.Text, delta func(string) error) error {
		if location, err := lib.LocateHistory(ctx, other.ID); err != nil || location.BotID != second {
			t.Fatalf("从正在生成的 Bot 切到另一 Bot 失败：%+v (%v)", location, err)
		}
		if _, err := lib.LocateHistory(ctx, older.ID); !errors.Is(err, ErrChatBusy) {
			t.Fatalf("正在生成的 Bot 切到了自己的其他会话：%v", err)
		}
		return delta("已保存的助手正文")
	}})
	if err := chat.Send(ctx, first, TurnInput{ID: uuid.New().String(), ConversationID: running.ID, Text: "查找 Local History"}, discardChatEvent); err != nil {
		t.Fatal(err)
	}
	view, err := lib.List(ctx, catalog.Query{})
	if err != nil || view.SelectedID != second {
		t.Fatalf("原 Bot 生成结束后改写了选中项：%+v (%v)", view, err)
	}
	search, err := lib.ConversationHistory(ctx, history.HistoryQuery{Scope: history.HistoryAll, Order: history.HistoryRecent, Query: "local history"})
	if err != nil || len(search.Items) != 1 || search.Items[0].BotID != first || search.Items[0].MessageCount != 2 {
		t.Fatalf("搜索未准确返回原会话：%+v (%v)", search, err)
	}
	id := search.Items[0].ID
	project, err := lib.ConversationHistory(ctx, history.HistoryQuery{Scope: history.HistoryProject, Order: history.HistoryRecent, ProjectBotID: second})
	if err != nil || project.NoProject || len(project.Items) != 3 {
		t.Fatalf("当前项目未返回同路径的三个会话：%+v (%v)", project, err)
	}
	window, err := lib.ConversationHistory(ctx, history.HistoryQuery{Scope: history.HistoryWindow, Order: history.HistoryRecent, VisitedIDs: []string{id, other.ID}})
	if err != nil || len(window.Items) != 2 || window.Items[0].ID != id || window.Items[1].ID != other.ID {
		t.Fatalf("当前窗口次序异常：%+v (%v)", window, err)
	}
	if _, err := lib.LocateHistory(ctx, id); err != nil {
		t.Fatal(err)
	}
	view, err = lib.List(ctx, catalog.Query{})
	if err != nil || view.SelectedID != first {
		t.Fatalf("定位未保存原 Bot：%+v (%v)", view, err)
	}
	if err := lib.Remove(ctx, first, 1); err != nil {
		t.Fatal(err)
	}
	preview, err := lib.PreviewHistory(ctx, id)
	if err != nil || preview.Entry.CanLocate || len(preview.Messages) != 2 ||
		preview.Messages[0].Body != "查找 Local History" || preview.Messages[1].Body != "已保存的助手正文" {
		t.Fatalf("已删除 Bot 的原正文未提供只读预览：%+v (%v)", preview, err)
	}
	if _, err := lib.LocateHistory(ctx, id); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("已删除 Bot 可被恢复选中：%v", err)
	}
}

// TestConversationHistoryKeyset 验证时间相同的记录按稳定身份分页和倒序。
func TestConversationHistoryKeyset(t *testing.T) {
	ctx := t.Context()
	db, lib := openDB(t, t.TempDir())
	var ids []string
	for _, name := range []string{"助手 A", "助手 B", "助手 C"} {
		owner := createChatBot(t, lib, name, bot.KindAssistant)
		for range 15 {
			item, err := lib.CreateConversation(ctx, owner, uuid.New().String())
			if err != nil {
				t.Fatal(err)
			}
			ids = append(ids, item.ID)
		}
	}
	if _, err := db.ExecContext(ctx, "UPDATE bot_conversations SET update_time=1000"); err != nil {
		t.Fatal(err)
	}
	slices.Sort(ids)
	for _, order := range []history.HistoryOrder{history.HistoryOldest, history.HistoryRecent} {
		first, err := lib.ConversationHistory(ctx, history.HistoryQuery{Scope: history.HistoryAll, Order: order})
		if err != nil || first.Next == nil || len(first.Items) != history.PageSize {
			t.Fatalf("未返回分页首批：%+v (%v)", first, err)
		}
		next, err := lib.ConversationHistory(ctx, history.HistoryQuery{Scope: history.HistoryAll, Order: order, After: first.Next})
		if err != nil || next.Next != nil || len(next.Items) != 5 {
			t.Fatalf("未返回分页余下记录：%+v (%v)", next, err)
		}
		var got []string
		for _, entry := range append(first.Items, next.Items...) {
			got = append(got, entry.ID)
		}
		if !slices.Equal(got, ids) {
			t.Fatalf("分页次序或去重异常：%v", got)
		}
		slices.Reverse(ids)
	}
}

// TestConversationHistoryPreviewPages 验证消息游标只能用于同一会话，删除后仍可逐页预览。
func TestConversationHistoryPreviewPages(t *testing.T) {
	ctx := t.Context()
	db, lib := openDB(t, t.TempDir())
	botID := createChatBot(t, lib, "长历史 Bot", bot.KindAssistant)
	first, err := lib.CreateConversation(ctx, botID, uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	other, err := lib.CreateConversation(ctx, botID, uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	for index := 1; index <= 81; index++ {
		if _, err := db.ExecContext(ctx, `INSERT INTO bot_messages(id,conversation_id,sequence,role,body,create_time,update_time)
			VALUES(?,?,?,?,?,0,0)`, fmt.Sprintf("old-message-%d", index), first.ID, index, bot.MessageUser, fmt.Sprint(index)); err != nil {
			t.Fatal(err)
		}
	}
	page, err := lib.PreviewHistory(ctx, first.ID)
	if err != nil || len(page.Messages) != 40 || page.Messages[0].Body != "42" || page.NextBefore != "old-message-42" || !page.HasEarlier {
		t.Fatalf("首批历史不符合预期：%+v (%v)", page, err)
	}
	if _, err := lib.EarlierHistory(ctx, other.ID, page.NextBefore); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("跨会话游标应不可使用：%v", err)
	}
	if err := lib.Remove(ctx, botID, 1); err != nil {
		t.Fatal(err)
	}
	page, err = lib.EarlierHistory(ctx, first.ID, page.NextBefore)
	if err != nil || len(page.Messages) != 40 || page.Messages[0].Body != "2" || page.NextBefore != "old-message-2" || page.Entry.CanLocate {
		t.Fatalf("删除后仍应读到更早的 40 条：%+v (%v)", page, err)
	}
	page, err = lib.EarlierHistory(ctx, first.ID, page.NextBefore)
	if err != nil || len(page.Messages) != 1 || page.Messages[0].Body != "1" || page.NextBefore != "" || page.HasEarlier {
		t.Fatalf("末页边界不准确：%+v (%v)", page, err)
	}
}
