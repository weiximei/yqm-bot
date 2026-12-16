package memory

import (
	"context"
	"database/sql"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// sourceQuery 只读取本机供用户显式选择的已结算发言，不读取工具日志、终端和任务镜像。
const sourceQuery = `SELECT ref,substr(body,1,600) FROM (
SELECT 'bot:'||m.id ref,m.body body,m.create_time at_ms FROM bot_messages m
JOIN bot_conversations c ON c.id=m.conversation_id JOIN bots b ON c.bot_id=b.id
JOIN bot_chat_turns t ON t.id||':user'=m.id
WHERE t.state=? AND t.del_flag='0' AND m.del_flag='0' AND c.del_flag='0' AND b.del_flag='0'
UNION ALL SELECT 'agent:'||t.id,t.request,t.create_time FROM agent_turns t JOIN agent_sessions s ON s.id=t.session_id
WHERE s.kind=? AND s.archived_at=0 AND t.state=? AND t.del_flag='0' AND s.del_flag='0'
UNION ALL SELECT 'main:'||id,body,create_time FROM main_bot_turns WHERE del_flag='0' AND phase=?
) `

// sourceArgs 复用公开对话状态，拒绝终端转录。
func sourceArgs() []any {
	return []any{conversation.TurnCompleted, conversation.AgentSessionChat, conversation.TurnCompleted, task.Succeeded}
}

// sourceText 仅在本机用户主动查看时读取仍可见的原文。
func sourceText(ctx context.Context, q storage.RowQuerier, id string) (string, error) {
	var ref, text string
	err := q.QueryRowContext(ctx, sourceQuery+"WHERE ref=?", append(sourceArgs(), id)...).Scan(&ref, &text)
	return text, err
}

// Sources 只有用户主动选择从历史保存时才展示最近三十条，临时模式不读取。
func (s *Service) Sources(ctx context.Context) (out []Option, err error) {
	return s.repo.sources(ctx)
}

// sources 使用同一短事务，确保权限检查与结果读取一致。
func (r repository) sources(ctx context.Context) (out []Option, err error) {
	out = []Option{}
	err = storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		p, err := policy(ctx, tx)
		if err != nil {
			return err
		}
		if p.Temporary {
			return ErrTemporary
		}
		rows, err := tx.QueryContext(ctx, sourceQuery+"ORDER BY at_ms DESC LIMIT 30", sourceArgs()...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var o Option
			if err = rows.Scan(&o.ID, &o.Label); err != nil {
				return err
			}
			out = append(out, o)
		}
		return rows.Err()
	})
	return
}
