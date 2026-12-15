package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/group"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/internal/persistence"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// chatExecutor 允许同一进度写入在普通或终态事务内复用。
type chatExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// groupSource 是重新分配时继续使用的原用户消息及最近未完成分工。
type groupSource struct {
	// id 是同会话下原始用户消息。
	id string
	// sequence 提供原发送的历史截止点。
	sequence int64
	// text 是首次发送的公开正文。
	text string
	// quoteID 是首次发送主动提供的引用，未引用时为空。
	quoteID string
	// remaining 是尚未交付的分工。
	remaining string
	// retryOf 标记独立重新处理对应的首次回复。
	retryOf string
	// retryBefore 是首次回复序号，上游结果只能取它之前的同源交付。
	retryBefore int64
	// retryMember 是重新处理时由历史确认的成员。
	retryMember string
}

// groupSource 核对原请求归属及可重新分配的状态，恢复已保存的用户输入。
func (reader chatReader) groupSource(ctx context.Context, ownerID, conversationID, sourceID, retryReplyID string) (groupSource, error) {
	source := groupSource{id: sourceID}
	var payload string
	var deadline int64
	err := reader.db.QueryRowContext(ctx, `SELECT m.sequence,m.body,coalesce(m.quoted_message_id,''),m.group_dispatch_json,t.deadline
		FROM bot_messages m JOIN bot_conversations c ON c.id=m.conversation_id AND c.del_flag='0'
		JOIN bot_chat_turns t ON t.id=(SELECT previous.id FROM bot_chat_turns previous WHERE previous.group_source_id=m.id AND previous.retry_of IS NULL AND previous.del_flag='0' ORDER BY rowid DESC LIMIT 1)
		WHERE m.id=? AND m.conversation_id=? AND c.bot_id=? AND m.role=? AND m.del_flag='0' AND m.group_dispatch_json IS NOT NULL`,
		sourceID, conversationID, ownerID, bot.MessageUser).Scan(&source.sequence, &source.text, &source.quoteID, &payload, &deadline)
	if errors.Is(err, sql.ErrNoRows) {
		return groupSource{}, bot.ErrMissing
	}
	if err != nil {
		return groupSource{}, err
	}
	var latest conversation.GroupDispatch
	if err := json.Unmarshal([]byte(payload), &latest); err != nil {
		return groupSource{}, err
	}
	switch latest.Phase {
	case conversation.GroupNeedsMember, conversation.GroupUnavailable, conversation.GroupIncomplete, conversation.GroupCancelled:
	case conversation.GroupRouting, conversation.GroupAssigned, conversation.GroupReviewing:
		if deadline > time.Now().UnixMilli() {
			return groupSource{}, ErrChatBusy
		}
	case conversation.GroupComplete:
		if retryReplyID == "" {
			return groupSource{}, fmt.Errorf("%w: 本轮已完成", bot.ErrInput)
		}
	default:
		return groupSource{}, bot.ErrInput
	}
	if retryReplyID != "" {
		return reader.groupRetrySource(ctx, conversationID, source, retryReplyID)
	}
	var pending []string
	for _, step := range latest.Steps {
		if step.State != conversation.GroupStepComplete {
			pending = append(pending, step.Task)
		}
	}
	source.remaining = strings.Join(pending, "；")
	return source, nil
}

// groupRetrySource 读取已实际开始且已结算的目标及其首次分工，限制重处理的结果输入范围。
func (reader chatReader) groupRetrySource(ctx context.Context, conversationID string, source groupSource, replyID string) (groupSource, error) {
	var payload string
	var state TurnState
	err := reader.db.QueryRowContext(ctx, `SELECT r.responder_id,coalesce(t.retry_of,m.id),coalesce(original.sequence,m.sequence),t.group_dispatch_json,r.state
		FROM bot_chat_replies r JOIN bot_messages m ON m.id=r.id AND m.del_flag='0' AND m.sent_at IS NOT NULL
		JOIN bot_chat_turns t ON t.id=r.turn_id AND t.del_flag='0' AND t.state<>?
		LEFT JOIN bot_messages original ON original.id=t.retry_of AND original.conversation_id=t.conversation_id
		WHERE m.id=? AND t.conversation_id=? AND t.group_source_id=? AND r.del_flag='0'`,
		TurnRunning, replyID, conversationID, source.id).Scan(&source.retryMember, &source.retryOf, &source.retryBefore, &payload, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return groupSource{}, bot.ErrMissing
	}
	if err != nil {
		return groupSource{}, err
	}
	if state != TurnCompleted && state != TurnFailed && state != TurnInterrupted {
		return groupSource{}, ErrChatRetry
	}
	var dispatch conversation.GroupDispatch
	if err := json.Unmarshal([]byte(payload), &dispatch); err != nil {
		return groupSource{}, err
	}
	for _, step := range dispatch.Steps {
		if step.ReplyID == replyID && step.Speaker.ID == source.retryMember {
			source.remaining = step.Task
			return source, nil
		}
	}
	return groupSource{}, ErrChatRetry
}

// writeGroupDispatch 更新原用户消息附属的协调记录，适用于执行进度和终态事务。
func writeGroupDispatch(ctx context.Context, db chatExecutor, turnID string, dispatch *conversation.GroupDispatch) error {
	data, err := json.Marshal(dispatch)
	if err != nil {
		return err
	}
	result, err := db.ExecContext(ctx, `UPDATE bot_chat_turns SET group_dispatch_json=? WHERE id=? AND group_source_id IS NOT NULL`, string(data), turnID)
	if err := persistence.RequireChanged(result, err); err != nil {
		return err
	}
	// 独立重处理拥有自己的快照，原消息保留原先分工与交付结论。
	_, err = db.ExecContext(ctx, `UPDATE bot_messages SET group_dispatch_json=?
		WHERE id=(SELECT group_source_id FROM bot_chat_turns WHERE id=? AND retry_of IS NULL) AND group_dispatch_json IS NOT NULL AND del_flag='0'`, string(data), turnID)
	return err
}

// clearLocalGroupDispatch 清除工作台接管轮次的分工及未发言占位，保留原用户消息和轮次身份。
func clearLocalGroupDispatch(ctx context.Context, tx *sql.Tx, turnID string, now int64) error {
	if _, err := tx.ExecContext(ctx, `UPDATE bot_messages SET group_dispatch_json=NULL,update_time=?
		WHERE id=(SELECT group_source_id FROM bot_chat_turns WHERE id=? AND retry_of IS NULL) AND del_flag='0'`, now, turnID); err != nil {
		return err
	}
	removed, err := tx.ExecContext(ctx, `UPDATE bot_messages SET del_flag='1',update_time=?
		WHERE id IN (SELECT id FROM bot_chat_replies WHERE turn_id=?) AND sent_at IS NULL AND del_flag='0'`, now, turnID)
	if err != nil {
		return err
	}
	count, err := removed.RowsAffected()
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE bot_chat_turns SET group_dispatch_json=NULL WHERE id=?`, turnID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE bot_conversations SET message_count=message_count-?
		WHERE id=(SELECT conversation_id FROM bot_chat_turns WHERE id=?)`, count, turnID)
	return err
}

// updateGroupDispatch 保存仍在跟踪的调度进度。
func (repository ChatRepository) updateGroupDispatch(ctx context.Context, turnID string, dispatch *conversation.GroupDispatch) error {
	return repository.write(ctx, func(tx chatTransaction) error { return writeGroupDispatch(ctx, tx.sql, turnID, dispatch) })
}

// completedGroupHistory 加载当前原消息此前已交付的有界步骤，重新分配时继续使用其结果。
func (repository ChatRepository) completedGroupHistory(ctx context.Context, conversationID string, source groupSource) ([]group.Result, error) {
	rows, err := repository.db.QueryContext(ctx, `SELECT m.speaker,substr(m.body,1,6000) FROM bot_chat_turns t
		JOIN bot_chat_replies r ON r.turn_id=t.id AND r.state=? AND r.del_flag='0'
		JOIN bot_messages m ON m.id=r.id AND m.del_flag='0' AND m.body<>'' AND m.conversation_id=t.conversation_id
		WHERE t.group_source_id=? AND t.conversation_id=? AND t.del_flag='0'
		AND (?=0 OR (m.sequence<? AND r.responder_id<>?)) ORDER BY m.sequence DESC LIMIT 4`,
		TurnCompleted, source.id, conversationID, source.retryBefore, source.retryBefore, source.retryMember)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []group.Result
	for rows.Next() {
		var item group.Result
		if err := rows.Scan(&item.Member, &item.Result); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	slices.Reverse(items)
	return items, rows.Err()
}

// checkGroupMember 在实际领取任务前核对成员仍可见且仍属于该群。
func (repository ChatRepository) checkGroupMember(ctx context.Context, botID, memberID string) error {
	var exists bool
	err := repository.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM bots g
		JOIN json_each(g.members) enrolled JOIN bots b ON b.id=enrolled.value AND b.del_flag='0' AND b.kind=?
		WHERE g.id=? AND g.kind=? AND g.del_flag='0' AND b.id=?)`, bot.KindAssistant, botID, bot.KindGroup, memberID).Scan(&exists)
	if err == nil && !exists {
		return bot.ErrMissing
	}
	return err
}

// completedGroupResult 依次核对会话、轮次和回复身份，只返回已完成的有界公开正文。
func (repository ChatRepository) completedGroupResult(ctx context.Context, conversationID, turnID, replyID string) (string, error) {
	var body string
	err := repository.db.QueryRowContext(ctx, `SELECT substr(m.body,1,6000) FROM bot_messages m
		JOIN bot_chat_replies r ON r.id=m.id AND r.del_flag='0' AND r.state=?
		WHERE m.id=? AND r.turn_id=? AND m.conversation_id=? AND m.del_flag='0' AND m.body<>''`,
		TurnCompleted, replyID, turnID, conversationID).Scan(&body)
	return body, err
}
