package chat

import (
	"context"
	"encoding/json"
	"fmt"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/internal/persistence"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// nativeReplyEvent 在浏览器收到工具进度或授权结果前将其绑定到这次回复。
func (chat *ChatService) nativeReplyEvent(ctx context.Context, replyID string, event ai.NativeEvent, emit func(TurnEvent) error) error {
	if event.Kind == ai.NativeExecution && event.Execution != nil {
		save, cancel := context.WithTimeout(context.WithoutCancel(ctx), turnSettlement)
		defer cancel()
		if err := chat.repository.recordExecution(save, replyID, *event.Execution); err != nil {
			return fmt.Errorf("保存本次执行记录: %w", err)
		}
	}
	return emit(TurnEvent{Kind: conversation.ChatNative, ReplyID: replyID, Native: &event})
}

// recordExecution 对同一动作原子替换其进度，限制单条回复归档历史的体量。
func (repository ChatRepository) recordExecution(ctx context.Context, replyID string, record ai.ExecutionRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	result, err := repository.db.ExecContext(ctx, `WITH item AS (
		SELECT '$[' || e.key || ']' AS path FROM bot_chat_replies r,json_each(r.execution_records) e
		WHERE r.id=? AND json_extract(e.value,'$.id')=? LIMIT 1
	) UPDATE bot_chat_replies SET execution_records=CASE
		WHEN EXISTS(SELECT 1 FROM item) THEN json_set(execution_records,(SELECT path FROM item),json(?))
		WHEN json_array_length(execution_records)<? THEN json_insert(execution_records,'$[#]',json(?))
		ELSE execution_records END WHERE id=? AND del_flag='0'`, replyID, record.ID, string(data), conversation.MaxExecutionRecords, string(data), replyID)
	return persistence.RequireChanged(result, err)
}
