package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/filereference"
)

// FileWorkspace 优先解析本轮独立检出，其次使用单聊绑定或全群共同工作区。
// 只接受会话和已登记任务的身份，文件系统路径来自本机持久数据。
//
//	root, err := chat.FileWorkspace(ctx, botID, conversationID, "")
func (chat *ChatService) FileWorkspace(ctx context.Context, botID, conversationID, worktreeID string) (filereference.Workspace, error) {
	reader := chat.repository.read()
	owner, err := reader.profile(ctx, botID)
	if err != nil {
		return filereference.Workspace{}, err
	}
	settings, err := reader.settings(ctx, botID, conversationID)
	if err != nil {
		return filereference.Workspace{}, err
	}
	if worktreeID == "" && conversationID != "" {
		worktreeID, err = reader.savedTaskWorktree(ctx, conversationID, "", "")
		if err != nil {
			return filereference.Workspace{}, err
		}
	}
	if worktreeID != "" {
		return taskFileWorkspace(ctx, reader, worktreeID)
	}

	directory := owner.directory
	if owner.kind == bot.KindGroup {
		directory, err = reader.groupFileDirectory(ctx, owner)
		if err != nil {
			return filereference.Workspace{}, err
		}
	} else if settings.Directory != "" {
		directory = settings.VerifiedDirectory
	}
	if directory == "" {
		return filereference.Workspace{}, nil
	}
	root, err := ai.WorkspacePath(directory)
	if err != nil || root != directory {
		return filereference.Workspace{}, ai.ErrWorkspaceUnavailable
	}
	choices, err := reader.workspaceChoices(ctx)
	if err != nil {
		return filereference.Workspace{}, err
	}
	for _, option := range choices {
		if option.Path == root {
			return filereference.Workspace{Root: root, Name: option.Name}, nil
		}
	}
	if settings.Directory != "" {
		return filereference.Workspace{}, ai.ErrWorkspaceUnavailable
	}
	return filereference.Workspace{Root: root, Name: filepath.Base(root)}, nil
}

// taskFileWorkspace 核验选择的独立工作区仍是有效任务检出。
func taskFileWorkspace(ctx context.Context, reader chatReader, id string) (filereference.Workspace, error) {
	if !conversation.ValidID(id) {
		return filereference.Workspace{}, bot.ErrInput
	}
	item, err := reader.workspace(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && item.Worktree == nil) {
		return filereference.Workspace{}, ai.ErrWorkspaceUnavailable
	}
	if err != nil {
		return filereference.Workspace{}, err
	}
	if err := workspace.ValidateTaskWorkspace(ctx, item); err != nil {
		return filereference.Workspace{}, ai.ErrWorkspaceUnavailable
	}
	return filereference.Workspace{Root: item.Root, Name: item.Name, Key: item.ID}, nil
}

// groupFileDirectory 只有所有当前成员都绑定相同目录时才提供群聊工作区。
func (reader chatReader) groupFileDirectory(ctx context.Context, owner chatProfile) (string, error) {
	var ids []string
	if err := json.Unmarshal([]byte(owner.members), &ids); err != nil {
		return "", err
	}
	directory := ""
	for _, id := range ids {
		member, err := reader.profile(ctx, id)
		if errors.Is(err, bot.ErrMissing) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if member.kind != bot.KindAssistant || member.directory == "" || (directory != "" && directory != member.directory) {
			return "", nil
		}
		directory = member.directory
	}
	return directory, nil
}
