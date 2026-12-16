package agent

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/gateway"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/center"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"

	"github.com/google/uuid"
)

// Repository 负责 Agent 会话、草稿、执行记录及已上报用量的 SQLite 访问。
type Repository struct {
	// db 是应用统一打开、迁移和关闭的本机数据库。
	db *sql.DB
}

// NewRepository 绑定已迁移的 SQLite 数据库。Repository 使用调用方管理的连接生命周期。
//
//	repository := agent.NewRepository(db)
func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

// transaction 提供同一受理事务内的有类型的 SQLite 操作。
type transaction struct {
	// sql 由 Repository 创建和结算，不传给 Service 或 HTTP。
	sql *sql.Tx
}

// write 把 Service 的业务步骤放在一个 SQLite 事务中。
func (repository *Repository) write(ctx context.Context, action func(transaction) error) error {
	return storage.Write(ctx, repository.db, func(tx *sql.Tx) error { return action(transaction{sql: tx}) })
}

// session 读取单个持久化的会话。
func (repository *Repository) session(ctx context.Context, id string) (Session, error) {
	return readSession(ctx, repository.db, id)
}

// directory 将已登记的项目标记解析成本机根目录。
func (repository *Repository) directory(ctx context.Context, id string) (string, error) {
	item, err := repository.workspace(ctx, id)
	return item.Root, err
}

// workspace 读取 Agent 使用的登记工作区及名称。
func (repository *Repository) workspace(ctx context.Context, id string) (storage.Workspace, error) {
	return resolveWorkspace(ctx, repository.db, id)
}

// agentTurnPageSize 限制工作台和历史预览单次读取的轮次数量。
const agentTurnPageSize = 40

// turnPage 按会话读出稳定分页。额外读取一条仅用于判断是否还有更早记录。
func (repository *Repository) turnPage(ctx context.Context, id, before string) (TurnPage, error) {
	var exists bool
	err := repository.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM agent_sessions WHERE id=? AND del_flag='0')", id).Scan(&exists)
	if err != nil {
		return TurnPage{}, err
	}
	if !exists {
		return TurnPage{}, conversation.ErrMissing
	}
	items, err := readTurnsBefore(ctx, repository.db, id, agentTurnPageSize+1, before)
	if err != nil {
		return TurnPage{}, err
	}
	page := TurnPage{Items: items}
	if len(items) > agentTurnPageSize {
		page.Items = items[1:]
		page.NextBefore = items[1].ID
	}
	return page, nil
}

// session 在事务中读取会话和草稿修订。
func (tx transaction) session(ctx context.Context, id string) (Session, error) {
	return readSession(ctx, tx.sql, id)
}

// sessionCount 返回仍可见的会话数量。
func (tx transaction) sessionCount(ctx context.Context) (int, error) {
	var count int
	err := tx.sql.QueryRowContext(ctx, "SELECT count(*) FROM agent_sessions WHERE del_flag='0'").Scan(&count)
	return count, err
}

// insertSession 新增已经确认连接与项目归属的会话。
func (tx transaction) insertSession(ctx context.Context, value Session, now int64) error {
	_, err := tx.sql.ExecContext(ctx, "INSERT INTO agent_sessions(id,workspace_id,provider,ai_connection_id,title,draft,create_time,update_time,kind) VALUES(?,?,?,?,?,?,?,?,?)",
		value.ID, value.WorkspaceID, value.Provider, value.ConnectionID, value.Title, value.Draft, now, now, value.Kind)
	return err
}

// updateDraft 按 Service 已确认的乐观锁版本写入用户草稿。
func (tx transaction) updateDraft(ctx context.Context, value Session, now int64) error {
	_, err := tx.sql.ExecContext(ctx, "UPDATE agent_sessions SET draft=?,revision=?,update_time=? WHERE id=?",
		value.Draft, value.Revision, now, value.ID)
	return err
}

// turnStatus 查询请求是否重复及该会话是否仍被运行中的轮次占用。
func (tx transaction) turnStatus(ctx context.Context, sessionID, turnID string, now int64) (bool, bool, error) {
	var duplicate, busy bool
	err := tx.sql.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM agent_turns WHERE id=?),
  EXISTS(SELECT 1 FROM agent_turns WHERE session_id=? AND state=? AND deadline>? AND del_flag='0')`,
		turnID, sessionID, conversation.TurnRunning, now).Scan(&duplicate, &busy)
	return duplicate, busy, err
}

// expireTurns 回收该会话已超过租约的运行轮次。
func (tx transaction) expireTurns(ctx context.Context, sessionID string, now int64) error {
	_, err := tx.sql.ExecContext(ctx, "UPDATE agent_turns SET state=?,update_time=? WHERE session_id=? AND state=? AND deadline<=?",
		conversation.TurnInterrupted, now, sessionID, conversation.TurnRunning, now)
	return err
}

// turns 在受理事务中读取顺序稳定的有限轮次。
func (tx transaction) turns(ctx context.Context, sessionID string, limit int) ([]Turn, error) {
	return readTurns(ctx, tx.sql, sessionID, limit)
}

// insertTurn 保存本轮用户任务、租约与执行配置快照。
func (tx transaction) insertTurn(ctx context.Context, session Session, input Input, model, directory string, now, deadline int64) error {
	_, err := tx.sql.ExecContext(ctx, `INSERT INTO agent_turns(id,session_id,request,state,deadline,provider,model,directory,create_time,update_time,usage_cli)
  VALUES(?,?,?,?,?,?,?,?,?,?,?)`, input.ID, session.ID, input.Text, conversation.TurnRunning, deadline,
		session.Provider, model, directory, now, now, aiprofile.UsageCatalogID(session.Provider, session.ConnectionID))
	if err != nil {
		return err
	}
	return memory.RegisterSource(ctx, tx.sql, memory.Target{Agent: true, Turn: input.ID, Session: session.ID, Workspace: session.WorkspaceID, Directory: directory, Disabled: input.Dispatched}, input.Text, now)
}

// updateTitle 保存 Service 为首轮用户任务生成的标签标题。
func (tx transaction) updateTitle(ctx context.Context, sessionID, title string) error {
	_, err := tx.sql.ExecContext(ctx, "UPDATE agent_sessions SET title=? WHERE id=?", title, sessionID)
	return err
}

// checkpoint 在运行过程中保存已经收到的部分正文。
func (repository *Repository) checkpoint(ctx context.Context, turnID, reply string, now int64) error {
	_, err := repository.db.ExecContext(ctx, "UPDATE agent_turns SET reply=?,update_time=? WHERE id=? AND state=?",
		reply, now, turnID, conversation.TurnRunning)
	return err
}

// recordExecution 将动作快照和偏移所对应的公开正文一起保存，避免断开后只留下动作。
func (repository *Repository) recordExecution(ctx context.Context, turnID, reply string, records []ai.ExecutionRecord) error {
	data, err := json.Marshal(records)
	if err != nil {
		return err
	}
	_, err = repository.db.ExecContext(ctx, `UPDATE agent_turns SET reply=?,execution_records=?,update_time=? WHERE id=? AND state=? AND del_flag='0'`,
		reply, string(data), time.Now().UnixMilli(), turnID, conversation.TurnRunning)
	return err
}

// finish 保存实际终态、公开正文及适配器回传的用量。
func (repository *Repository) finish(ctx context.Context, turnID, reply string, state conversation.TurnState, issue TurnIssue, usage *ai.Usage, now int64, nativeID, scope string, inputs []string) error {
	in, out, cached := storage.TokenValues(usage)
	result, err := repository.db.ExecContext(ctx, `UPDATE agent_turns SET reply=?,state=?,issue=?,input_tokens=?,output_tokens=?,cached_tokens=?,cost_micro_usd=?,update_time=?,native_id=?,native_scope=?,native_inputs=?,elapsed_ms=max(0,?-create_time) WHERE id=? AND state=?`,
		reply, state, issue, in, out, cached, usage.CostMicroUSD(), now, nativeID, scope, storage.EncodeNativeInputs(inputs), now, turnID, conversation.TurnRunning)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return conversation.ErrMissing
	}
	return err
}

// sessions 列出最近的独立会话，Bot 消息通过另一份契约读取。
func (repository *Repository) sessions(ctx context.Context, query string) ([]Session, error) {
	args := append(sessionProjectionArgs(), query, query, query, query, query)
	rows, err := repository.db.QueryContext(ctx, sessionProjection+` WHERE s.del_flag='0'
		AND (?='' OR instr(lower(s.title),?)>0 OR EXISTS(
			SELECT 1 FROM agent_turns history WHERE history.session_id=s.id AND history.del_flag='0' AND
			(instr(lower(history.request),?)>0 OR instr(lower(history.reply),?)>0 OR instr(lower(history.native_inputs),?)>0)
		)) ORDER BY 8 DESC,s.id LIMIT 100`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Session, 0)
	for rows.Next() {
		item, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// readSession 边界内读取已存在的标签及草稿版本。
func readSession(ctx context.Context, db storage.RowQuerier, id string) (Session, error) {
	value, err := scanSession(db.QueryRowContext(ctx, sessionProjection+" WHERE s.id=? AND s.del_flag='0'", append(sessionProjectionArgs(), id)...))
	if errors.Is(err, sql.ErrNoRows) {
		return value, conversation.ErrMissing
	}
	return value, err
}

// scanSession 统一列表和详情的投影，按首条任务兼容旧版自动生成的标题。
func scanSession(row interface{ Scan(...any) error }) (Session, error) {
	var value Session
	var attachments, firstRequest, firstDirectory, reply string
	var finalOffset int
	if err := row.Scan(&value.ID, &value.WorkspaceID, &value.Provider, &value.ConnectionID, &value.Title,
		&value.Revision, &value.Draft, &value.UpdatedAt, &value.Activity, &value.Archived, &value.Summary,
		&attachments, &firstRequest, &firstDirectory, &reply, &finalOffset, &value.Kind, &value.latestWaitingReply); err != nil {
		return value, err
	}
	if firstRequest != "" && value.Title == shortSessionTitle(strings.TrimSpace(firstRequest)) {
		value.Title = sessionTitle(firstRequest, firstDirectory)
	}
	if value.Provider == ai.ProviderClaude {
		value.Summary, _ = ai.PublicToolTextPrefix(value.Summary)
		reply, _ = ai.PublicToolTextPrefix(reply)
	}
	value.Description = sessionDescription(reply, finalOffset)
	return value, json.Unmarshal([]byte(attachments), &value.DraftAttachments)
}

// sessionDescription 优先摘录最后一次公开动作后的结论。偏移使用 UTF-16 码元，与浏览器时间线一致。
func sessionDescription(reply string, finalOffset int) string {
	text := reply
	for index, character := range reply {
		if finalOffset <= 0 {
			if tail := strings.TrimSpace(reply[index:]); tail != "" {
				text = tail
			}
			break
		}
		finalOffset--
		if character > 0xffff {
			finalOffset--
		}
	}
	characters := []rune(text)
	return string(characters[:min(240, len(characters))])
}

// directory 显式解析标签的工作空间。未知或移除的空间不能用于后续发送。
func (tx transaction) directory(ctx context.Context, id string) (string, error) {
	item, err := tx.workspace(ctx, id)
	return item.Root, err
}

// workspace 读取当前事务中用于执行和并发保护的工作区快照。
func (tx transaction) workspace(ctx context.Context, id string) (storage.Workspace, error) {
	return resolveWorkspace(ctx, tx.sql, id)
}

// resolveWorkspace 返回经核验的目录和可用于任务并发保护的登记身份。
func resolveWorkspace(ctx context.Context, db storage.RowQuerier, id string) (storage.Workspace, error) {
	if id == "" {
		return storage.Workspace{}, nil
	}
	item, err := storage.LookupWorkspace(ctx, db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return storage.Workspace{}, conversation.ErrMissing
	}
	if err != nil {
		return storage.Workspace{}, err
	}
	if err := workspace.ValidateTaskWorkspace(ctx, item); err != nil {
		return storage.Workspace{}, ai.ErrWorkspaceUnavailable
	}
	return item, nil
}

// readTurns 保留已写入的部分回复，过租约的运行轮次显示中断。
func readTurns(ctx context.Context, db storage.RowsQuerier, id string, limit int) ([]Turn, error) {
	return readTurnsBefore(ctx, db, id, limit, "")
}

// readTurnsBefore 按数据库的稳定追加顺序读取排他游标前的轮次。
func readTurnsBefore(ctx context.Context, db storage.RowsQuerier, id string, limit int, before string) ([]Turn, error) {
	predicate := ""
	args := []any{conversation.TurnRunning, time.Now().UnixMilli(), conversation.TurnInterrupted, id}
	if before != "" {
		predicate = " AND rowid < (SELECT rowid FROM agent_turns WHERE session_id=? AND id=? AND del_flag='0')"
		args = append(args, id, before)
	}
	rows, err := db.QueryContext(ctx, `SELECT id,request,reply,provider,issue,native_inputs,execution_records,elapsed_ms,CASE WHEN state=? AND deadline<=? THEN ? ELSE state END,accepted_at>0,
		(SELECT json_group_array(json_object('id',a.id,'name',a.name,'mediaType',a.media_type,'size',length(a.bytes)) ORDER BY a.position)
		 FROM agent_attachments a WHERE a.turn_id=agent_turns.id AND a.del_flag='0')
		FROM agent_turns WHERE session_id=? AND del_flag='0'`+predicate+`
		ORDER BY rowid DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Turn, 0)
	for rows.Next() {
		var item Turn
		var provider ai.Provider
		var inputs, records, attachments string
		if err := rows.Scan(&item.ID, &item.Request, &item.Reply, &provider, &item.Issue, &inputs, &records, &item.ElapsedMS, &item.State, &item.Accepted, &attachments); err != nil {
			return nil, err
		}
		if provider == ai.ProviderClaude {
			if public, malformed := ai.PublicToolTextPrefix(item.Reply); malformed {
				item.Reply, item.Issue = public, TurnIssueToolProtocol
				if item.State == conversation.TurnCompleted {
					item.State = conversation.TurnFailed
				}
			}
		}
		if err := json.Unmarshal([]byte(inputs), &item.NativeInputs); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(records), &item.ExecutionRecords); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(attachments), &item.Attachments); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	slices.Reverse(items)
	return items, rows.Err()
}

// previousNative 按数据库实际写入顺序查找紧邻本轮的可续接记录。
func (tx transaction) previousNative(ctx context.Context, session, scope string) (string, error) {
	var id, original string
	var state conversation.TurnState
	err := tx.sql.QueryRowContext(ctx, `SELECT native_id,native_scope,state FROM agent_turns
		WHERE session_id=? AND del_flag='0' ORDER BY rowid DESC LIMIT 1`, session).Scan(&id, &original, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil || state != conversation.TurnCompleted || scope != original || !ai.ValidNativeID(id) {
		return "", err
	}
	return id, nil
}

// lastExecutionOffset 读取最后一次公开动作的正文位置，旧轨迹或缺失偏移从正文开头摘录。
const lastExecutionOffset = `CASE WHEN json_valid(t.execution_records) THEN
	max(0, CAST(coalesce(json_extract(t.execution_records,'$[#-1].textOffset'),0) AS INTEGER)) ELSE 0 END`

// sessionProjection 将最近轮次、归档和草稿投影到列表与单会话的同一契约。
// SQLite 按字符截取。UTF-16 偏移加 240 至少覆盖结论所需的前缀，未归档公开动作的回复仍只读 240 字符。
const sessionProjection = `SELECT s.id,s.workspace_id,s.provider,s.ai_connection_id,s.title,s.revision,s.draft,
	max(s.update_time,coalesce(t.update_time,0)), CASE
	WHEN t.id IS NULL THEN ?
	WHEN t.state=? AND t.deadline>? THEN ?
	ELSE ? END, s.archived_at>0,
	coalesce(substr(nullif(t.reply,''),1,240), substr(t.request,1,240), ''),
	(SELECT json_group_array(json_object('id',a.id,'name',a.name,'mediaType',a.media_type,'size',length(a.bytes)) ORDER BY a.position)
	 FROM agent_attachments a WHERE a.session_id=s.id AND a.turn_id IS NULL AND a.del_flag='0'),
	coalesce(first.request,''), coalesce(first.directory,''),
	CASE WHEN t.state=? THEN substr(t.reply,1,240+(` + lastExecutionOffset + `)) ELSE '' END,
	` + lastExecutionOffset + `,s.kind,coalesce(t.state=?,0)
	FROM agent_sessions s LEFT JOIN agent_turns t ON t.rowid=(
		SELECT rowid FROM agent_turns WHERE session_id=s.id AND del_flag='0' ORDER BY rowid DESC LIMIT 1
	) LEFT JOIN agent_turns first ON first.rowid=(
		SELECT rowid FROM agent_turns WHERE session_id=s.id AND del_flag='0' ORDER BY rowid LIMIT 1
	)`

// sessionProjectionArgs 固定目录状态、ACP 租约时间及终端待回复标记的投影参数。
func sessionProjectionArgs() []any {
	return []any{ActivityDraft, conversation.TurnRunning, time.Now().UnixMilli(), ActivityRunning, ActivityIdle, conversation.TurnCompleted, conversation.TurnWaitingReply}
}

// setArchived 写入历史归档状态，发生在受理事务使用的同一存储边界。
func (tx transaction) setArchived(ctx context.Context, id string, at int64) error {
	_, err := tx.sql.ExecContext(ctx, "UPDATE agent_sessions SET archived_at=?,update_time=? WHERE id=?", at, time.Now().UnixMilli(), id)
	return err
}

// acceptResult 仅确认属于指定会话且已经完成的轮次，重复确认保留最初时间。
func (tx transaction) acceptResult(ctx context.Context, session, turn string) error {
	result, err := tx.sql.ExecContext(ctx, `UPDATE agent_turns SET accepted_at=CASE WHEN accepted_at=0 THEN ? ELSE accepted_at END
		WHERE session_id=? AND id=? AND del_flag='0' AND state=?`, time.Now().UnixMilli(), session, turn, conversation.TurnCompleted)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return conversation.ErrMissing
	}
	return err
}

// deleteSession 隐藏会话目录记录，不在仍可能结算的轮次上执行物理清理。
func (tx transaction) deleteSession(ctx context.Context, id string) error {
	_, err := tx.sql.ExecContext(ctx, "UPDATE agent_sessions SET del_flag='1',update_time=? WHERE id=?", time.Now().UnixMilli(), id)
	return err
}

// insertAttachments 保存与会话草稿或本轮受理同时提交的原文件。
func (tx transaction) insertAttachments(ctx context.Context, session string, turn *string, files []checkedFile, now int64) ([]Attachment, error) {
	items := make([]Attachment, 0, len(files))
	for position, file := range files {
		item := file.metadata
		item.ID = uuid.NewString()
		if _, err := tx.sql.ExecContext(ctx, `INSERT INTO agent_attachments
			(id,session_id,turn_id,position,name,media_type,bytes,create_time,update_time) VALUES(?,?,?,?,?,?,?,?,?)`,
			item.ID, session, turn, position, item.Name, item.MediaType, file.data, now, now); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// clearDraftAttachments 删除已经由相同草稿版本结算的临时快照。
func (tx transaction) clearDraftAttachments(ctx context.Context, session string) error {
	_, err := tx.sql.ExecContext(ctx, "DELETE FROM agent_attachments WHERE session_id=? AND turn_id IS NULL", session)
	return err
}

// terminalOwner 查找会话的永久归属，包含逻辑删除记录以阻止活动终端将其重新创建。
func (tx transaction) terminalOwner(ctx context.Context, id string) (Session, bool, error) {
	var value Session
	var deleted bool
	err := tx.sql.QueryRowContext(ctx, `SELECT workspace_id,provider,ai_connection_id,kind,del_flag<>'0'
		FROM agent_sessions WHERE id=?`, id).Scan(&value.WorkspaceID, &value.Provider, &value.ConnectionID, &value.Kind, &deleted)
	return value, deleted, err
}

// upsertTerminalTurn 写入当前有序快照，稳定 ID 保证重试不增加轮次，不生成模型调用用量。
func (tx transaction) upsertTerminalTurn(ctx context.Context, source terminalhistory.HistorySession, turn terminalhistory.HistoryTurn, state conversation.TurnState, now int64) error {
	_, err := tx.sql.ExecContext(ctx, `INSERT INTO agent_turns(id,session_id,request,reply,state,deadline,provider,model,directory,create_time,update_time)
		VALUES(?,?,?,?,?,0,?,'',?,?,?)
		ON CONFLICT(id) DO UPDATE SET reply=excluded.reply,state=excluded.state,update_time=excluded.update_time
		WHERE agent_turns.session_id=excluded.session_id AND (agent_turns.reply<>excluded.reply OR agent_turns.state<>excluded.state)`,
		turn.ID, source.ID, turn.Request, turn.Reply, state, source.Provider, source.Directory, now, now)
	return err
}

// hasTerminalInput 在同一归档事务内判断用户输入是否已出现。回复增量不得触发旧规则重采。
func (tx transaction) hasTerminalInput(ctx context.Context, sessionID, turnID string) (bool, error) {
	var found bool
	err := tx.sql.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM agent_turns WHERE id=? AND session_id=?)`, turnID, sessionID).Scan(&found)
	return found, err
}

// registerSkill 在本轮事务提交时一并登记实际接收者和版本。
func (tx transaction) registerSkill(ctx context.Context, a *center.Attempt) error {
	return center.Register(ctx, tx.sql, a)
}

// registerMCP 与本轮受理同事务写入已选项。
func (tx transaction) registerMCP(ctx context.Context, turn string, t contract.Target, sel *policy.Selection) error {
	return gateway.Register(ctx, tx.sql, turn, t, sel)
}
