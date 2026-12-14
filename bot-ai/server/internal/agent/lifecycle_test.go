package agent_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"github.com/google/uuid"
)

// artifactModel 提供支持项目的确定性回复，所有测试均在隔离目录内运行。
type artifactModel struct{}

// Name 提供固定的测试身份。
func (artifactModel) Name() string { return "agent-artifact-fixture" }

// Mode 沿用测试 ACP 接入方式。
func (artifactModel) Mode() ai.Mode { return ai.ModeACP }

// Stream 返回一条项目产物引用，不生成或修改任何真实文件。
func (artifactModel) Stream(_ context.Context, _ []ai.Text, emit func(string) error) error {
	return emit("已整理 [接口参考](report.md)")
}

// StreamInWorkspace 使用测试专用的静态文本回复。
func (m artifactModel) StreamInWorkspace(ctx context.Context, _, _ string, messages []ai.Text, emit func(string) error) error {
	return m.Stream(ctx, messages, emit)
}

// TestAgentProjectTitleProjection 验证受理、详情和列表均可读到简短任务标题，旧库无需改写。
func TestAgentProjectTitleProjection(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	project, err := workspace.New(db).CreateWorkspace(ctx, workspace.Workspace{
		ID: uuid.NewString(), Name: "项目 甲", Root: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	agents := agent.NewService(agent.NewRepository(db), map[ai.Provider]ai.Model{ai.ProviderCodex: artifactModel{}}, conversation.NewBudget())
	chat, err := agents.CreateSession(ctx, uuid.NewString(), project.ID, ai.ProviderCodex)
	if err != nil {
		t.Fatal(err)
	}
	const title = "梳理项目结构"
	request := "`" + project.Root + "`\n" + title + "\n也说明如何运行。"
	var started conversation.TurnEvent
	if err := agents.Send(ctx, chat.ID, agent.Input{ID: uuid.NewString(), Text: request}, func(event conversation.TurnEvent) error {
		if event.Kind == conversation.ChatStarted {
			started = event
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if started.ConversationTitle != title || started.UserText != request {
		t.Fatalf("受理应同时返回任务标题和完整正文：%+v", started)
	}
	legacy := []rune(request)
	legacyTitle := string(legacy[:min(40, len(legacy))])
	if _, err := db.ExecContext(ctx, "UPDATE agent_sessions SET title=? WHERE id=?", legacyTitle, chat.ID); err != nil {
		t.Fatal(err)
	}
	items, err := agents.Sessions(ctx)
	if err != nil || len(items) != 1 || items[0].Title != title ||
		items[0].Description != "已整理 [接口参考](report.md)" || items[0].Activity != agent.ActivityIdle {
		t.Fatalf("旧会话没有正确投影：%+v (%v)", items, err)
	}
	if current, err := agents.Session(ctx, chat.ID); err != nil || current.Title != title || current.Description != items[0].Description {
		t.Fatalf("列表和详情不一致：%+v (%v)", current, err)
	}
	var storedTitle string
	if err := db.QueryRowContext(ctx, "SELECT title FROM agent_sessions WHERE id=?", chat.ID).Scan(&storedTitle); err != nil || storedTitle != legacyTitle {
		t.Fatalf("旧标题被改写：%q (%v)", storedTitle, err)
	}
}

// TestAgentLifecycleReviewsArchivesAndRestrictsArtifact 验证真实结果按所属会话确认，文件不会通过相对或符号链接越界。
func TestAgentLifecycleReviewsArchivesAndRestrictsArtifact(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	workspaceService := workspace.New(db)
	registration := workspace.Workspace{ID: uuid.NewString(), Name: "项目 甲", Root: dir}
	project, err := workspaceService.CreateWorkspace(ctx, registration)
	if err != nil {
		t.Fatal(err)
	}
	if repeated, err := workspaceService.CreateWorkspace(ctx, registration); err != nil || project != repeated {
		t.Fatalf("创建重试返回 %+v, %v", repeated, err)
	}
	agents := agent.NewService(agent.NewRepository(db), map[ai.Provider]ai.Model{ai.ProviderCodex: artifactModel{}}, conversation.NewBudget())
	first, err := agents.CreateSessionWithDraft(ctx, uuid.NewString(), project.ID, ai.ProviderCodex, "", "已保存草稿")
	if err != nil {
		t.Fatal(err)
	}
	other, err := agents.CreateSession(ctx, uuid.NewString(), project.ID, ai.ProviderCodex)
	if err != nil {
		t.Fatal(err)
	}
	turn := uuid.NewString()
	input := agent.Input{ID: turn, Text: first.Draft, ClearDraftRevision: first.Revision}
	if err := agents.Send(ctx, first.ID, input, func(conversation.TurnEvent) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if current, err := agents.Session(ctx, first.ID); err != nil || current.Draft != "" ||
		current.Revision != first.Revision+1 || current.Activity != agent.ActivityIdle {
		t.Fatalf("草稿与结果状态未正确结算：%+v (%v)", current, err)
	}
	if err := agents.AcceptResult(ctx, other.ID, turn); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("其他会话收到了确认：%v", err)
	}
	for range 2 {
		if err := agents.AcceptResult(ctx, first.ID, turn); err != nil {
			t.Fatal(err)
		}
	}
	items, err := agents.Turns(ctx, first.ID)
	if err != nil || len(items) != 1 || !items[0].Accepted {
		t.Fatalf("已确认结果无法重读：%+v (%v)", items, err)
	}
	if archived, err := agents.Archive(ctx, first.ID, true); err != nil || !archived.Archived {
		t.Fatalf("无法归档：%+v (%v)", archived, err)
	}
	if err := agents.Send(ctx, first.ID, agent.Input{ID: uuid.NewString(), Text: "已归档会话"}, func(conversation.TurnEvent) error { return nil }); !errors.Is(err, conversation.ErrSettingsConflict) {
		t.Fatalf("已归档会话仍能发起任务：%v", err)
	}
	if restored, err := agents.Archive(ctx, first.ID, false); err != nil || restored.Archived {
		t.Fatalf("无法恢复：%+v (%v)", restored, err)
	}

	if err := os.WriteFile(filepath.Join(project.Root, "report.md"), []byte("# 接口参考\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if artifact, err := agents.ReadArtifact(ctx, first.ID, "report.md"); err != nil || !strings.Contains(artifact.Text, "接口参考") {
		t.Fatalf("项目预览无效：%+v (%v)", artifact, err)
	}
	if _, err := agents.ReadArtifact(ctx, first.ID, "../outside.md"); err == nil {
		t.Fatal("应拒绝父目录路径")
	}
	t.Run("目录外符号链接", func(t *testing.T) {
		outside := filepath.Join(t.TempDir(), "outside.md")
		if err := os.WriteFile(outside, []byte("目录外测试文本"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(project.Root, "linked.md")); err != nil {
			t.Skipf("平台当前不可创建符号链接：%v", err)
		}
		if _, err := agents.ReadArtifact(ctx, first.ID, "linked.md"); err == nil {
			t.Fatal("应拒绝指向目录外的文件")
		}
	})
	if err := agents.DeleteSession(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := agents.Session(ctx, first.ID); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("已删除会话仍可读取：%v", err)
	}
}

// TestAgentSearchAndPageAcrossOlderTurns 验证早期正文可搜索，轮次游标保持顺序和会话隔离。
func TestAgentSearchAndPageAcrossOlderTurns(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	agents := agent.NewService(agent.NewRepository(db), map[ai.Provider]ai.Model{ai.ProviderCodex: artifactModel{}}, conversation.NewBudget())
	first, err := agents.CreateSession(ctx, uuid.NewString(), "", ai.ProviderCodex)
	if err != nil {
		t.Fatal(err)
	}
	other, err := agents.CreateSession(ctx, uuid.NewString(), "", ai.ProviderCodex)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 42)
	for index := range ids {
		ids[index] = uuid.NewString()
		content := "后续验收"
		if index == 1 {
			content = "较早记录中的唯一正文 needle-AGENT"
		}
		err = agents.Send(ctx, first.ID, agent.Input{ID: ids[index], Text: content}, func(conversation.TurnEvent) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	recent, err := agents.Turns(ctx, first.ID)
	if err != nil || len(recent) != 40 || recent[0].ID != ids[2] || recent[39].ID != ids[41] {
		t.Fatalf("最近 40 轮不连续：轮数 %d，错误 %v", len(recent), err)
	}
	earlier, err := agents.EarlierTurns(ctx, first.ID, recent[0].ID)
	if err != nil || len(earlier) != 2 || earlier[0].ID != ids[0] || earlier[1].ID != ids[1] {
		t.Fatalf("无法继续读取旧轮次：%+v (%v)", earlier, err)
	}
	page, err := agents.TurnPage(ctx, first.ID, "")
	if err != nil || len(page.Items) != 40 || page.NextBefore != ids[2] {
		t.Fatalf("最近一页应提供首轮游标：%+v (%v)", page, err)
	}
	page, err = agents.TurnPage(ctx, first.ID, page.NextBefore)
	if err != nil || len(page.Items) != 2 || page.NextBefore != "" {
		t.Fatalf("最早一页应省略游标：%+v (%v)", page, err)
	}
	exact, err := agents.TurnPage(ctx, first.ID, ids[40])
	if err != nil || len(exact.Items) != 40 || exact.NextBefore != "" {
		t.Fatalf("刚好 40 轮无需再翻一页：%+v (%v)", exact, err)
	}
	matches, err := agents.SearchHistory(ctx, "  NEEDLE-agent  ")
	if err != nil || len(matches) != 1 || matches[0].ID != first.ID {
		t.Fatalf("无法根据早期正文读取真实会话：%+v (%v)", matches, err)
	}
	foreign, err := agents.EarlierTurns(ctx, other.ID, ids[2])
	if err != nil || len(foreign) != 0 {
		t.Fatalf("其他会话可使用本会话的游标：%+v (%v)", foreign, err)
	}
}
