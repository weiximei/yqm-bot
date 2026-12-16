package chat

import (
	"context"
	"database/sql"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// SkillContext 用已登记资源的身份确定 Skill 查找目录，不接受浏览器传入目录路径。
type SkillContext struct {
	// WorkspaceID 是 Agent 项目或 Bot 独立工作区，空值查找 Bot 默认目录。
	WorkspaceID string `json:"workspaceId"`
	// BotID 是单聊或群聊的具体回复者，Agent 无该字段。
	BotID string `json:"botId"`
	// OwnerID 是 Bot 历史会话的归属，默认等于回复者。
	OwnerID string `json:"ownerId"`
	// ConversationID 是 Bot 的当前历史会话，首轮为空。
	ConversationID string `json:"conversationId"`
}

// AISkills 读取选定连接和工作目录的 Skill，和其他目录检查共享有界探测额度。
//
//	catalog, err := chat.AISkills(ctx, bot.ProviderCodex, "", "", SkillContext{WorkspaceID: projectID})
func (chat *ChatService) AISkills(ctx context.Context, provider bot.Provider, connectionID, model string, scope SkillContext) (ai.SkillCatalog, error) {
	dir, err := chat.repository.read().skillDirectory(ctx, scope)
	if err != nil {
		return ai.SkillCatalog{}, err
	}
	configured, release, err := chat.connectionForInspection(ctx, provider, connectionID, model)
	if err != nil {
		return ai.SkillCatalog{}, err
	}
	defer release()
	catalog, err := adapter.InspectSkills(ctx, configured, dir, model)
	if err != nil && (chat.resources == nil || ctx.Err() != nil) {
		return catalog, err
	}
	workspace := scope.WorkspaceID
	if chat.resources != nil && workspace == "" && dir != "" {
		workspace, err = resourceWorkspace(ctx, chat.repository.read().db, dir)
		if err != nil {
			return catalog, err
		}
	}
	if dir != "" && workspace == "" {
		workspace = policy.Unregistered
	}
	if connectionID == "" {
		connectionID = string(provider)
	}
	t := contract.Target{Owner: scope.BotID, Connection: connectionID, Workspace: workspace, Conversation: scope.ConversationID, Agent: scope.BotID == ""}
	if scope.OwnerID != "" && scope.OwnerID != scope.BotID {
		t.Owner, t.Member = scope.OwnerID, scope.BotID
	}
	return chat.resources.AddSuggestions(ctx, catalog, t)
}

// resourceWorkspace 将已有登记的实际目录映射到 MCP 设置使用的工作空间身份。
func resourceWorkspace(ctx context.Context, db storage.RowsQuerier, directory string) (string, error) {
	workspaces, err := storage.ReadWorkspaces(ctx, db)
	if err != nil {
		return "", err
	}
	for _, entry := range workspaces {
		if entry.Root == directory {
			return entry.ID, nil
		}
	}
	return "", nil
}

// skillDirectory 复用已有工作区、Bot 配置和会话偏好的存储查询。
func (reader chatReader) skillDirectory(ctx context.Context, scope SkillContext) (string, error) {
	for _, id := range []string{scope.WorkspaceID, scope.BotID, scope.OwnerID} {
		if id != "" && !conversation.ValidID(id) {
			return "", bot.ErrInput
		}
	}
	// Bot 首个历史会话可以使用带序号的旧标识，读取时由存储层核验归属。
	if len(scope.ConversationID) > 128 {
		return "", bot.ErrInput
	}
	if scope.WorkspaceID != "" {
		entry, err := storage.LookupWorkspace(ctx, reader.db, scope.WorkspaceID)
		if errors.Is(err, sql.ErrNoRows) {
			return "", ai.ErrWorkspaceUnavailable
		}
		return entry.Root, err
	}
	if scope.BotID == "" {
		return "", nil
	}
	if scope.OwnerID == "" {
		scope.OwnerID = scope.BotID
	}
	settings, err := reader.settings(ctx, scope.OwnerID, scope.ConversationID)
	if err != nil {
		return "", err
	}
	if settings.Directory != "" {
		dir, err := ai.WorkspacePath(settings.Directory)
		if err != nil || (settings.VerifiedDirectory != "" && settings.VerifiedDirectory != dir) {
			return "", ai.ErrWorkspaceUnavailable
		}
		return dir, nil
	}
	actor, err := reader.profile(ctx, scope.BotID)
	return actor.directory, err
}
