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
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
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
		id, err = tx.savedTaskWorktree(ctx, snapshot.conversation, "group_source_id", input.GroupSourceID)
	case input.RetryReplyID != "":
		id, err = tx.savedTaskWorktree(ctx, snapshot.conversation, "assistant_id", input.RetryReplyID)
	default:
		id, err = tx.savedTaskWorktree(ctx, snapshot.conversation, "", "")
	}
	if err != nil || id == "" {
		return err
	}
	if !conversation.ValidID(id) {
		return fmt.Errorf("%w: 工作区身份无效", bot.ErrInput)
	}
	entry, err := storage.LookupWorkspace(ctx, tx.sql, id)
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

// savedTaskWorktree 从同一会话读取最近任务，或取对应重试目标的执行目录。
func (tx chatTransaction) savedTaskWorktree(ctx context.Context, conversationID, field, value string) (string, error) {
	query := "SELECT worktree_id FROM bot_chat_turns WHERE conversation_id=? AND del_flag='0'"
	args := []any{conversationID}
	switch field {
	case "group_source_id":
		query += " AND group_source_id=?"
		args = append(args, value)
	case "assistant_id":
		query += " AND assistant_id=?"
		args = append(args, value)
	default:
		query += " AND retry_of IS NULL"
	}
	query += " ORDER BY rowid DESC LIMIT 1"
	var id string
	err := tx.sql.QueryRowContext(ctx, query, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}
