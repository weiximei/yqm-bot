package history

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf16"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// ErrFollowupUnavailable 表示原回复未确认结束，暂时不能准备后续任务。
var ErrFollowupUnavailable = errors.New("请等待回复确认结束后再准备后续任务")

// FollowupDraft 是从已结算的单聊回复生成、可继续编辑的草稿。
type FollowupDraft struct {
	// Text 仅包含已保存的原任务和公开输出，最多 20,000 个 UTF-16 单元。
	Text string `json:"text"`
}

// PrepareFollowup 只读取已结算的失败或中断回复，核对三层归属后生成草稿。
// 不写入消息、修改默认会话或调用模型。
//
//	draft, err := historyService.PrepareFollowup(ctx, botID, conversationID, replyID)
func (service *Service) PrepareFollowup(ctx context.Context, botID, conversationID, replyID string) (FollowupDraft, error) {
	input, output, state, replyState, err := service.repository.followupSource(ctx, botID, conversationID, replyID)
	if err != nil {
		return FollowupDraft{}, err
	}
	if state != replyState || (state != conversation.TurnFailed && state != conversation.TurnInterrupted) {
		return FollowupDraft{}, ErrFollowupUnavailable
	}
	result := "上次没有保存助手结果。"
	if output != "" {
		result = "已保存的公开结果：" + trimFollowupUTF16(output, 10_000, true)
	}
	return FollowupDraft{Text: strings.Join([]string{
		"请在核对当前项目后继续处理以下任务。",
		"原任务：" + trimFollowupUTF16(input, 8_000, false),
		result,
	}, "\n\n")}, nil
}

// followupSource 在同一次查询中核对所有者归属，并读取原任务、结算和结果。
func (repo repository) followupSource(ctx context.Context, botID, conversationID, replyID string) (string, string, conversation.TurnState, conversation.TurnState, error) {
	var input, output string
	var state, replyState conversation.TurnState
	err := repo.db.QueryRowContext(ctx, `SELECT substr(prompt.body,1,8000),substr(reply.body,-10000),
		attempt.state,coalesce(r.state,attempt.state)
		FROM bot_messages reply
		JOIN bot_conversations c ON c.id=reply.conversation_id AND c.del_flag='0'
		JOIN bots b ON b.id=c.bot_id AND b.del_flag='0' AND b.kind=?
		JOIN bot_chat_turns attempt ON attempt.assistant_id=reply.id AND attempt.conversation_id=c.id
			AND attempt.del_flag='0'
		LEFT JOIN bot_chat_replies r ON r.id=reply.id AND r.turn_id=attempt.id AND r.del_flag='0'
		JOIN bot_chat_turns original ON original.assistant_id=coalesce(attempt.retry_of,attempt.assistant_id)
			AND original.conversation_id=c.id AND original.retry_of IS NULL AND original.del_flag='0'
		JOIN bot_messages prompt ON prompt.id=original.id||':user' AND prompt.conversation_id=c.id
			AND prompt.role=? AND prompt.del_flag='0'
		WHERE b.id=? AND c.id=? AND reply.id=? AND reply.role=? AND reply.del_flag='0'`,
		bot.KindAssistant, bot.MessageUser, botID, conversationID, replyID, bot.MessageAssistant).
		Scan(&input, &output, &state, &replyState)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", "", bot.ErrMissing
	}
	if err != nil {
		return "", "", "", "", err
	}
	return input, output, state, replyState, nil
}

// trimFollowupUTF16 对齐 Desktop 的草稿片段长度，截断时保留完整字符。
func trimFollowupUTF16(text string, limit int, tail bool) string {
	units := utf16.Encode([]rune(text))
	if len(units) <= limit {
		return text
	}
	if tail {
		start := len(units) - limit
		if units[start] >= 0xdc00 && units[start] <= 0xdfff {
			start++
		}
		units = units[start:]
	} else {
		if units[limit-1] >= 0xd800 && units[limit-1] <= 0xdbff {
			limit--
		}
		units = units[:limit]
	}
	return string(utf16.Decode(units))
}
