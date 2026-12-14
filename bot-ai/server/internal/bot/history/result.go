package history

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// AcceptResult 检查 Bot、会话和已完成的正文，幂等保存第一次接受时间。
//
//	err := historyService.AcceptResult(ctx, botID, conversationID, replyID)
func (service *Service) AcceptResult(ctx context.Context, botID, conversationID, replyID string) error {
	return service.repository.acceptResult(ctx, botID, conversationID, replyID)
}

// acceptResult 原子记录已结算且归属正确的首次接受时间。
func (repo repository) acceptResult(ctx context.Context, botID, conversationID, replyID string) error {
	return repo.write(ctx, func(tx *sql.Tx) error {
		updated, err := tx.ExecContext(ctx, `UPDATE bot_chat_replies
			SET result_accepted_at=coalesce(result_accepted_at,?)
			WHERE id=? AND state=? AND EXISTS (
				SELECT 1 FROM bot_chat_turns t
				JOIN bot_conversations c ON c.id=t.conversation_id AND c.del_flag='0'
				JOIN bots b ON b.id=c.bot_id AND b.del_flag='0'
				JOIN bot_messages m ON m.id=bot_chat_replies.id AND m.conversation_id=c.id AND m.del_flag='0'
				WHERE t.id=bot_chat_replies.turn_id AND t.result_requested=1
				AND b.id=? AND b.kind=? AND c.id=? AND m.body<>''
			)`, time.Now().UnixMilli(), replyID, conversation.TurnCompleted, botID, bot.KindAssistant, conversationID)
		if err != nil {
			return err
		}
		count, err := updated.RowsAffected()
		if err == nil && count == 0 {
			return fmt.Errorf("%w: 当前回复没有可接受的结果", bot.ErrMissing)
		}
		return err
	})
}
