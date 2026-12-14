package usage

import (
	"context"
	"database/sql"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// repository 使用服务入口提供的 SQLite，关闭连接由服务入口负责。
type repository struct {
	// db 是已完成初始化的 SQLite 连接。
	db *sql.DB
}

// usage 查询自指定毫秒时间开始的模型运行汇总和最近明细。
func (repo repository) usage(ctx context.Context, cutoff int64) (UsageView, error) {
	view := UsageView{Entries: []UsageEntry{}}
	// 群聊排队或在发送前取消的条目没有开始调用，不纳入计数。
	const common = `WITH entries AS (
		SELECT 'bot' source,b.name title,r.provider,r.state,r.create_time at,r.input_tokens,r.output_tokens,r.cached_tokens
		FROM bot_chat_replies r JOIN bot_chat_turns t ON t.id=r.turn_id
		JOIN bot_conversations c ON c.id=t.conversation_id JOIN bots b ON b.id=c.bot_id
		WHERE r.del_flag='0' AND r.create_time>=? AND r.state<>? AND (r.state<>? OR r.update_time>r.create_time)
		UNION ALL
		SELECT 'agent',s.title,t.provider,t.state,t.create_time,t.input_tokens,t.output_tokens,t.cached_tokens
		FROM agent_turns t JOIN agent_sessions s ON s.id=t.session_id WHERE t.del_flag='0' AND t.create_time>=? AND s.kind=?
	)`
	args := []any{cutoff, conversation.TurnQueued, conversation.TurnInterrupted, cutoff, conversation.AgentSessionChat}
	err := repo.db.QueryRowContext(ctx, common+` SELECT count(*),count(input_tokens),sum(input_tokens),sum(output_tokens),sum(cached_tokens) FROM entries`, args...).
		Scan(&view.Runs, &view.Reported, &view.InputTokens, &view.OutputTokens, &view.CachedTokens)
	if err != nil {
		return view, err
	}
	rows, err := repo.db.QueryContext(ctx, common+` SELECT source,title,provider,state,at,input_tokens,output_tokens,cached_tokens FROM entries ORDER BY at DESC LIMIT 100`, args...)
	if err != nil {
		return view, err
	}
	defer rows.Close()
	for rows.Next() {
		var item UsageEntry
		if err := rows.Scan(&item.Source, &item.Title, &item.Provider, &item.State, &item.At, &item.InputTokens, &item.OutputTokens, &item.CachedTokens); err != nil {
			return view, err
		}
		view.Entries = append(view.Entries, item)
	}
	return view, rows.Err()
}
