package usage

import (
	"context"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/feedback"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// usageReceipt 为一次模型运行及会话归属，不包含正文或连接配置。
type usageReceipt struct {
	// purpose 仅额外表达调用使用，原生轮次留空。
	purpose feedback.Purpose
	// source 为所属工作台。
	source UsageSource
	// sessionID 为稳定会话身份。
	sessionID string
	// title 为 Bot 或 Agent 会话显示名。
	title string
	// cli 为工具品牌或目录身份。
	cli ai.CatalogID
	// at 为归属统计日的 Unix 毫秒。
	at int64
	// input、output、cached 为相应 Token 量，空指针表示未上报。
	input, output, cached *int64
	// cost 为已上报费用，单位为百万分之一美元，未知时为空。
	cost *int64
}

// readUsageReceipts 按同一 SQLite 快照遍历日期范围内的实际运行。
func (repo repository) readUsageReceipts(ctx context.Context, from, through int64, source UsageSource, consume func(usageReceipt)) error {
	// 旧 Bot 回复可能没有开始时间，只有可确认已执行的终态或计量才纳入。
	// Agent 没有排队阶段，使用受理时间。软删除记录不进入统计。
	const query = `WITH receipts AS (
		SELECT ? AS source, c.id AS session_id,
			b.name || CASE WHEN c.ordinal>1 THEN ' · 会话 ' || c.ordinal ELSE '' END AS title,
			r.provider, r.usage_cli, '' AS legacy_connection, coalesce(nullif(r.started_at,0),r.create_time) AS at,
			r.input_tokens, r.output_tokens, r.cached_tokens, r.cost_micro_usd, r.id,'' AS purpose
		FROM bot_chat_replies r JOIN bot_chat_turns t ON t.id=r.turn_id
		JOIN bot_conversations c ON c.id=t.conversation_id JOIN bots b ON b.id=c.bot_id
		WHERE ? IN ('',?) AND r.del_flag='0' AND t.del_flag='0' AND c.del_flag='0' AND b.del_flag='0'
			AND (r.started_at>0 OR r.state IN (?,?) OR r.input_tokens IS NOT NULL)
		UNION ALL
		SELECT ?, s.id,
			s.title || coalesce(' · ' || json_extract(w.value,'$.name'),''),
			t.provider,t.usage_cli,s.ai_connection_id,t.create_time,
			t.input_tokens,t.output_tokens,t.cached_tokens,t.cost_micro_usd,t.id,''
		FROM agent_turns t JOIN agent_sessions s ON s.id=t.session_id
		LEFT JOIN workbench_settings w ON w.id=s.workspace_id AND w.kind=? AND w.del_flag='0' AND json_valid(w.value)
		WHERE ? IN ('',?) AND t.del_flag='0' AND s.del_flag='0' AND s.kind=?
 UNION ALL
 SELECT CASE WHEN f.agent=1 THEN 'agent' ELSE 'bot' END,f.session_id,
 CASE WHEN f.agent=1 THEN a.title WHEN f.session_id='main-bot' THEN '主 Bot' ELSE b.name END,
 f.provider,'','',f.started_at,f.input_tokens,f.output_tokens,f.cached_tokens,f.cost_micro_usd,f.id,f.purpose
 FROM feedback_model_calls f
 LEFT JOIN agent_sessions a ON f.agent=1 AND a.id=f.session_id AND a.del_flag='0'
 LEFT JOIN bot_conversations c ON f.agent=0 AND c.id=f.session_id AND c.del_flag='0'
 LEFT JOIN bots b ON b.id=c.bot_id AND b.del_flag='0'
 WHERE f.del_flag='0' AND (?='' OR ?=CASE WHEN f.agent=1 THEN 'agent' ELSE 'bot' END)
 AND (a.id IS NOT NULL OR b.id IS NOT NULL OR f.session_id='main-bot')
	)
	SELECT source,session_id,title,provider,usage_cli,legacy_connection,at,input_tokens,output_tokens,cached_tokens,cost_micro_usd,purpose
	FROM receipts WHERE at BETWEEN ? AND ? ORDER BY at DESC, source, id`
	rows, err := repo.db.QueryContext(ctx, query, UsageBot, source, UsageBot, conversation.TurnCompleted, conversation.TurnFailed,
		UsageAgent, storage.WorkspaceSettingKind, source, UsageAgent, conversation.AgentSessionChat, source, source, from, through)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var item usageReceipt
		var provider ai.Provider
		var legacyConnection string
		if err := rows.Scan(&item.source, &item.sessionID, &item.title, &provider, &item.cli, &legacyConnection, &item.at,
			&item.input, &item.output, &item.cached, &item.cost, &item.purpose); err != nil {
			return err
		}
		if item.cli == "" {
			item.cli = aiprofile.UsageCatalogID(provider, legacyConnection)
		}
		if !validUsageCLI(item.cli) {
			item.cli = ai.CatalogID(provider)
		}
		if !validUsageCLI(item.cli) {
			item.cli = ai.CatalogID(ai.ProviderExternal)
		}
		consume(item)
	}
	return rows.Err()
}
