package agent

import (
	"context"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/taskstatus"
)

// DesktopTasks 返回未归档会话的最新轮次和当前活动，只读且不读取对话正文。
//
//	tasks, err := service.DesktopTasks(ctx)
func (service *Service) DesktopTasks(ctx context.Context) ([]taskstatus.Task, error) {
	now := time.Now().UnixMilli()
	records, err := service.repository.desktopTasks(ctx, now)
	if err != nil {
		return nil, err
	}
	tasks := make([]taskstatus.Task, 0, len(records))
	for _, record := range records {
		item, session, state := record.item, record.session, record.state
		item.ID = session.ID
		session.latestWaitingReply = state == conversation.TurnWaitingReply
		service.projectTerminalActivity(&session)
		purpose, pending := service.active.PendingQuestion(session.ID, item.Key)
		switch {
		case session.Activity == ActivityWaitingPermission || pending && purpose.RequiresAuthorization():
			item.State = taskstatus.Permission
		case pending || session.Activity == ActivityWaitingAnswer || session.Activity == ActivityWaitingInput:
			item.State = taskstatus.Input
		case session.Activity == ActivityRunning || state == conversation.TurnRunning:
			item.State = taskstatus.Running
		case state == conversation.TurnCompleted:
			item.State = taskstatus.Done
		case state == conversation.TurnFailed:
			item.State = taskstatus.Failed
		case state == conversation.TurnInterrupted:
			item.State = taskstatus.Stopped
		default:
			continue
		}
		tasks = append(tasks, item)
	}
	return tasks, nil
}

// desktopTaskRecord 携带最新持久轮次与原生终端状态投影所需的最少会话字段。
type desktopTaskRecord struct {
	item    taskstatus.Task
	session Session
	state   conversation.TurnState
}

// desktopTasks 在有界范围内读取最新轮次并忽略超过租约的 ACP 记录。
func (repo *Repository) desktopTasks(ctx context.Context, now int64) ([]desktopTaskRecord, error) {
	rows, err := repo.db.QueryContext(ctx, `SELECT s.id,t.id,substr(s.title,1,96),s.provider,s.kind,
		t.state,t.update_time,coalesce(substr(json_extract(w.value,'$.name'),1,80),'')
		FROM agent_sessions s JOIN agent_turns t ON t.rowid=(
			SELECT rowid FROM agent_turns WHERE session_id=s.id AND del_flag='0' ORDER BY rowid DESC LIMIT 1
		)
		LEFT JOIN workbench_settings w ON w.id=s.workspace_id AND w.kind=? AND w.del_flag='0'
		WHERE s.del_flag='0' AND s.archived_at=0 AND (t.state<>? OR t.deadline>?)
		ORDER BY (t.state IN (?,?) OR s.kind=?) DESC,t.update_time DESC,t.id LIMIT ?`,
		storage.WorkspaceSettingKind, conversation.TurnRunning, now, conversation.TurnRunning, conversation.TurnWaitingReply,
		conversation.AgentSessionTerminal, taskstatus.SourceLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []desktopTaskRecord
	for rows.Next() {
		record := desktopTaskRecord{item: taskstatus.Task{Source: taskstatus.Agent}}
		item, session := &record.item, &record.session
		if err := rows.Scan(&session.ID, &item.Key, &item.Title, &item.Brand, &session.Kind, &record.state, &item.Updated, &item.Detail); err != nil {
			return nil, err
		}
		tasks = append(tasks, record)
	}
	return tasks, rows.Err()
}
