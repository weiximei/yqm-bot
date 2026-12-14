// Package persistence 提供 Bot 目录和会话共用的事务内读写操作。
package persistence

import (
	"context"
	"database/sql"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// SelectBot 在调用方的事务内保存当前选择并标已读，不更改最近活动时间。
//
//	err := persistence.SelectBot(ctx, tx, botID)
func SelectBot(ctx context.Context, tx *sql.Tx, id string) error {
	now := time.Now().UnixMilli()
	if _, err := tx.ExecContext(ctx, "UPDATE bots SET selected=0,update_time=? WHERE selected=1 AND id<>?", now, id); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE bots SET selected=1,unread=0,
		update_time=CASE WHEN selected=0 OR unread=1 THEN ? ELSE update_time END
		WHERE id=? AND del_flag='0'`, now, id)
	return RequireChanged(result, err)
}

// RequireChanged 对需要存在的写入统一反馈无可见记录。
func RequireChanged(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return conversation.ErrMissing
	}
	return err
}

// ActivateConversation 将已确认归属的会话设置为当前 Bot 唯一可见的默认会话。
func ActivateConversation(ctx context.Context, tx *sql.Tx, botID, conversationID string) error {
	_, err := tx.ExecContext(ctx, "UPDATE bot_conversations SET active=(id=?) WHERE bot_id=? AND del_flag='0'", conversationID, botID)
	return err
}

// HasActiveTurn 检查该 Bot 的会话是否仍有未超过结算期限的运行轮次。
func HasActiveTurn(ctx context.Context, tx *sql.Tx, botID string, now int64) (bool, error) {
	var running bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM bot_chat_turns t
		JOIN bot_conversations c ON c.id=t.conversation_id WHERE c.bot_id=? AND t.state=? AND t.deadline>?)`,
		botID, conversation.TurnRunning, now).Scan(&running)
	return running, err
}
