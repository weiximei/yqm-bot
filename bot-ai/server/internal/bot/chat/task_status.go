package chat

import (
	"context"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/taskstatus"
)

// DesktopTasks 返回可见 Bot 会话中的活动任务和最近结果。群聊任务只展示一条。
//
//	tasks, err := chat.DesktopTasks(ctx)
func (chat *ChatService) DesktopTasks(ctx context.Context) ([]taskstatus.Task, error) {
	records, err := chat.repository.desktopTasks(ctx, time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	tasks := make([]taskstatus.Task, 0, taskstatus.SourceLimit)
	positions := make(map[string]int, taskstatus.SourceLimit)
	for _, record := range records {
		item := record.item
		switch record.state {
		case TurnRunning:
			item.State = taskstatus.Running
			if purpose, pending := chat.activeReplies.PendingQuestion(item.Owner, record.reply); pending {
				item.State = taskstatus.Input
				if purpose.RequiresAuthorization() {
					item.State = taskstatus.Permission
				}
			}
		case TurnCompleted:
			item.State = taskstatus.Done
		case TurnFailed:
			item.State = taskstatus.Failed
		case TurnInterrupted:
			item.State = taskstatus.Stopped
		default:
			continue
		}
		if index, exists := positions[item.Key]; exists {
			if item.State == taskstatus.Permission || item.State == taskstatus.Input && tasks[index].State == taskstatus.Running {
				tasks[index].State = item.State
			}
			continue
		}
		positions[item.Key] = len(tasks)
		tasks = append(tasks, item)
	}
	return tasks, nil
}

// desktopTaskRecord 是一个持久轮次及其成员回复。Service 用 reply 查询即时等待状态。
type desktopTaskRecord struct {
	item  taskstatus.Task
	state conversation.TurnState
	reply string
}

// desktopTasks 读取可见轮次的有限标题及其候选回复，不载入对话正文或执行回执。
func (repo *ChatRepository) desktopTasks(ctx context.Context, now int64) ([]desktopTaskRecord, error) {
	rows, err := repo.db.QueryContext(ctx, `WITH candidates AS (
		SELECT t.* FROM bot_chat_turns t
		JOIN bot_conversations c ON c.id=t.conversation_id AND c.del_flag='0'
		JOIN bots b ON b.id=c.bot_id AND b.del_flag='0'
		WHERE t.del_flag='0' AND (t.state<>? OR t.deadline>?)
		ORDER BY (t.state=?) DESC,t.update_time DESC,t.id LIMIT ?
	)
	SELECT t.id,c.id,b.id,coalesce(substr(u.body,1,96),''),b.name,
		coalesce(nullif(b.avatar,''),r.provider,''),t.state,t.update_time,coalesce(r.id,'')
	FROM candidates t
	JOIN bot_conversations c ON c.id=t.conversation_id
	JOIN bots b ON b.id=c.bot_id
	LEFT JOIN bot_messages u ON u.id=coalesce(t.group_source_id,
		(SELECT coalesce(group_source_id,id||':user') FROM bot_chat_turns WHERE assistant_id=t.retry_of),t.id||':user') AND u.del_flag='0'
	LEFT JOIN bot_chat_replies r ON r.turn_id=t.id AND r.del_flag='0' AND (t.state=? OR r.id=t.assistant_id)`,
		TurnRunning, now, TurnRunning, taskstatus.SourceLimit, TurnRunning)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []desktopTaskRecord
	for rows.Next() {
		record := desktopTaskRecord{item: taskstatus.Task{Source: taskstatus.Bot}}
		item := &record.item
		if err := rows.Scan(&item.Key, &item.ID, &item.Owner, &item.Title, &item.Detail, &item.Brand, &record.state, &item.Updated, &record.reply); err != nil {
			return nil, err
		}
		tasks = append(tasks, record)
	}
	return tasks, rows.Err()
}
