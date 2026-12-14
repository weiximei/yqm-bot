package chat

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
)

// readOnlyWorkspace 表示适配器会执行会话配置的实际只读工具策略。
func (reply chatReply) readOnlyWorkspace() bool {
	return reply.fileAccess == chatsettings.FileAccessReadOnly && adapter.SupportsRestrictedTools(reply.model)
}

// applyTaskWorktree 解析显式任务或本次上下文的持久化绑定，并核验所有实际执行的成员。
func applyTaskWorktree(ctx context.Context, tx chatTransaction, snapshot *chatSnapshot, input TurnInput) error {
	id := input.WorktreeID
	var err error
	switch {
	case id != "":
		// 显式选择新工作区时仍沿用已校验的原消息和附件。
	case input.GroupSourceID != "":
		id, err = tx.reader.savedTaskWorktree(ctx, snapshot.conversation, "group_source_id", input.GroupSourceID)
	case input.RetryReplyID != "":
		id, err = tx.reader.savedTaskWorktree(ctx, snapshot.conversation, "assistant_id", input.RetryReplyID)
	default:
		id, err = tx.reader.savedTaskWorktree(ctx, snapshot.conversation, "", "")
	}
	if err != nil || id == "" {
		return err
	}
	if !conversation.ValidID(id) {
		return fmt.Errorf("%w: 工作区身份无效", bot.ErrInput)
	}
	entry, err := tx.reader.workspace(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && entry.Worktree == nil) {
		return fmt.Errorf("%w: 独立工作区已移动或不可用", bot.ErrInput)
	}
	if err != nil {
		return err
	}
	if err := workspace.ValidateTaskWorkspace(ctx, entry); err != nil {
		return fmt.Errorf("%w: 独立工作区已移动或不可用，请重新检查", bot.ErrInput)
	}
	for index := range snapshot.replies {
		item := &snapshot.replies[index]
		if !adapter.HasWorkspace(item.model) || item.fileAccess == chatsettings.FileAccessReadOnly {
			return fmt.Errorf("%w: %s 的当前连接或工具策略不支持独立工作区", bot.ErrInput, item.Speaker.Name)
		}
		item.directory, item.verifiedDirectory = entry.Root, entry.Root
	}
	snapshot.worktreeID = id
	return nil
}
