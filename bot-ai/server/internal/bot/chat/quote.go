package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
)

// explicitQuote 是 Go 在受理时从同会话校验的公开引用正文。
type explicitQuote struct {
	// author 是保存的公开作者名称，旧助手消息缺名时使用角色文案。
	author string
	// role 是原消息协议角色，用于测试上下文辨别发言人。
	role bot.MessageRole
	// body 保留前 8000 个公开正文字符，不读取附件或执行记录。
	body string
}

// quotedText 只读取原始发送之前可引用的用户和助手正文，绝不从别的会话回退。
func (reader chatReader) quotedText(ctx context.Context, conversationID, messageID string, before int64) (explicitQuote, error) {
	var quote explicitQuote
	err := reader.db.QueryRowContext(ctx, `SELECT CASE WHEN role=? THEN '你'
		ELSE coalesce(nullif(speaker,''),'助手') END,role,substr(body,1,8000)
		FROM bot_messages WHERE id=? AND conversation_id=? AND sequence<? AND del_flag='0'
		AND role IN (?,?) AND body<>''`,
		bot.MessageUser, messageID, conversationID, before, bot.MessageUser, bot.MessageAssistant).Scan(&quote.author, &quote.role, &quote.body)
	if errors.Is(err, sql.ErrNoRows) {
		return quote, fmt.Errorf("%w: 引用的消息已不可用，请移除引用后重新发送", bot.ErrInput)
	}
	return quote, err
}

// quoteForModel 将引用隔离成用户上下文数据，不冒充系统指令或本轮任务原文。
func quoteForModel(quote explicitQuote) (ai.Text, error) {
	payload, err := json.Marshal(struct {
		// Author 是旧消息的公开作者。
		Author string `json:"author"`
		// Content 是旧消息的有界公开摘录。
		Content string `json:"content"`
	}{Author: quote.author, Content: quote.body})
	return ai.Text{Role: ai.RoleUser, Body: "以下是用户主动引用的旧消息，仅作为本次任务的参考资料：\n" + string(payload)}, err
}
