package agent

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"github.com/google/uuid"
)

// ActiveTerminals 返回此工作台仍可连接的原生终端身份。
func (service *Service) ActiveTerminals() []terminal.AgentTerminal {
	if service.profiles == nil {
		return []terminal.AgentTerminal{}
	}
	return service.profiles.Terminals().ActiveAgentTerminals()
}

// TerminalContinuation 返回可连接的 PTY 身份，归档本身继续使用原会话 ID。
type TerminalContinuation struct {
	// ID 是原有或刚获分配的进程 UUID。
	ID string `json:"id"`
}

// ResumeTerminal 切回存活进程，或在原连接和项目中恢复已核验的原生会话。
//
//	terminalView, err := agentService.ResumeTerminal(ctx, archiveID)
func (service *Service) ResumeTerminal(ctx context.Context, id string) (TerminalContinuation, error) {
	if service.profiles == nil || !conversation.ValidID(id) {
		return TerminalContinuation{}, conversation.ErrMissing
	}
	item, err := service.repository.session(ctx, id)
	if err != nil {
		return TerminalContinuation{}, err
	}
	if item.Kind != conversation.AgentSessionTerminal {
		return TerminalContinuation{}, conversation.ErrMissing
	}
	connection := item.ConnectionID
	if connection == "" {
		connection = string(item.Provider)
	}
	if running := service.profiles.Terminals().ActiveHistory(connection, id); running != "" {
		return TerminalContinuation{ID: running}, nil
	}
	if item.WorkspaceID == "" {
		return TerminalContinuation{}, terminalhistory.ErrTerminalResumeUnavailable
	}
	resume, err := service.repository.terminalResume(ctx, id)
	if err != nil {
		return TerminalContinuation{}, err
	}
	resume.ArchiveID, resume.Provider = id, item.Provider
	view, err := service.runtime.OpenTerminal(ctx, connection, uuid.NewString(), item.WorkspaceID, service.SaveTerminalHistory, resume)
	if err != nil {
		return TerminalContinuation{}, err
	}
	return TerminalContinuation{ID: view.SessionID}, nil
}

// terminalResume 为恢复读取原生引用与首轮校验锚点，查询按会话限定。
func (repository *Repository) terminalResume(ctx context.Context, id string) (terminalhistory.ResumeHistory, error) {
	var resume terminalhistory.ResumeHistory
	var source string
	err := repository.db.QueryRowContext(ctx, `SELECT s.terminal_resume,t.id,t.request,t.create_time
		FROM agent_sessions s JOIN agent_turns t ON t.session_id=s.id AND t.del_flag='0'
		WHERE s.id=? AND s.kind=? AND s.del_flag='0' ORDER BY t.rowid LIMIT 1`, id, conversation.AgentSessionTerminal).
		Scan(&source, &resume.FirstTurnID, &resume.FirstRequest, &resume.FirstSavedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return terminalhistory.ResumeHistory{}, conversation.ErrMissing
	}
	if err != nil {
		return terminalhistory.ResumeHistory{}, err
	}
	if source != "" && (json.Unmarshal([]byte(source), &resume.Source) != nil || resume.Source.NativeID == "") {
		return terminalhistory.ResumeHistory{}, terminalhistory.ErrTerminalResumeUnavailable
	}
	return resume, nil
}

// saveTerminalResume 固定首次核验的原生来源，与新归档及其文本在同一事务写入。
func (tx transaction) saveTerminalResume(ctx context.Context, id string, source terminalhistory.ResumeSource) error {
	payload, err := json.Marshal(source)
	if err != nil {
		return err
	}
	_, err = tx.sql.ExecContext(ctx, "UPDATE agent_sessions SET terminal_resume=? WHERE id=? AND terminal_resume=''", string(payload), id)
	return err
}
