package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/gateway"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"slices"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/compaction"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/group"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/internal/persistence"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/center"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// ChatRepository 是 Bot 对话的 SQLite Repository，管理查询、行转换与持久化。
type ChatRepository struct {
	// db 是与 Bot 目录和历史共享的本机数据库。
	db *sql.DB
}

// NewChatRepository 绑定应用统一管理的 SQLite 连接，为 Bot 对话提供持久化操作。
//
//	repository := chat.NewChatRepository(db)
func NewChatRepository(db *sql.DB) *ChatRepository { return &ChatRepository{db: db} }

// chatTransaction 隔离受理事务中的 SQLite 句柄，Service 只通过业务查询和写入方法访问。
type chatTransaction struct {
	// reader 提供与同一事务绑定的只读查询。
	reader chatReader
	// sql 仅由 Repository 使用，回调返回后失效。
	sql *sql.Tx
}

// write 在单个 SQLite 事务执行 Service 选择的受理步骤。
func (repository ChatRepository) write(ctx context.Context, action func(chatTransaction) error) error {
	return storage.Write(ctx, repository.db, func(tx *sql.Tx) error { return action(chatTransaction{sql: tx, reader: chatReader{db: tx}}) })
}

// settingsReader 提供设置展示需要的单条和列表读取。
type settingsReader interface {
	storage.RowsQuerier
	storage.RowQuerier
}

// chatReader 提供 DB 或事务上的只读查询，隐藏 SQLite 句柄。
type chatReader struct {
	// db 保存打开的连接或当前事务。
	db settingsReader
}

// read 创建面向已提交数据的只读查询。
func (repository ChatRepository) read() chatReader { return chatReader{db: repository.db} }

// profile 查找当前可见的机器人配置。
func (reader chatReader) profile(ctx context.Context, id string) (chatProfile, error) {
	return loadChatProfile(ctx, reader.db, id)
}

// conversation 校验或创建当前 Bot 的目标会话。
func (tx chatTransaction) conversation(ctx context.Context, botID, selected string, revision, now int64) (string, error) {
	return chatConversation(ctx, tx.sql, botID, selected, revision, now)
}

// settings 读取已经保存的会话偏好。
func (reader chatReader) settings(ctx context.Context, botID, conversationID string) (chatsettings.Record, error) {
	return chatsettings.Read(ctx, reader.db, botID, conversationID)
}

// workspaceChoices 读取当前可选的工作空间及登记目录。
func (reader chatReader) workspaceChoices(ctx context.Context) ([]chatsettings.WorkspaceChoice, error) {
	return chatsettings.Workspaces(ctx, reader.db)
}

// workspace 按身份读取当前已登记的工作区，用于核验独立任务目录。
func (reader chatReader) workspace(ctx context.Context, id string) (storage.Workspace, error) {
	return storage.LookupWorkspace(ctx, reader.db, id)
}

// savedTaskWorktree 从同一会话读取最近任务，或取对应重试目标的执行目录。
func (reader chatReader) savedTaskWorktree(ctx context.Context, conversationID, field, value string) (string, error) {
	query := "SELECT worktree_id FROM bot_chat_turns WHERE conversation_id=? AND del_flag='0'"
	args := []any{conversationID}
	switch field {
	case "group_source_id":
		query += " AND group_source_id=?"
		args = append(args, value)
	case "assistant_id":
		query += " AND assistant_id=?"
		args = append(args, value)
	default:
		query += " AND retry_of IS NULL"
	}
	query += " ORDER BY rowid DESC LIMIT 1"
	var id string
	err := reader.db.QueryRowContext(ctx, query, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// preferences 读取指定品牌与连接方式的模型偏好。
func (reader chatReader) preferences(ctx context.Context, provider bot.Provider, mode ai.Mode) (ai.Preferences, int64, error) {
	return storage.ReadModelPreferences(ctx, reader.db, provider, mode)
}

// hasConversation 判断指定 Bot 是否已创建可见会话。
func (tx chatTransaction) hasConversation(ctx context.Context, botID string) (bool, error) {
	var exists bool
	err := tx.sql.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM bot_conversations WHERE bot_id=? AND del_flag='0')", botID).Scan(&exists)
	return exists, err
}

// savePreferences 保存本机模型偏好及已确认的修订。
func (tx chatTransaction) savePreferences(ctx context.Context, provider bot.Provider, mode ai.Mode, version int64, value ai.Preferences) error {
	return storage.SaveWorkbenchSetting(ctx, tx.sql, storage.ModelPreferenceKey(provider, mode), storage.ModelSettingKind, version, value)
}

// hasTurn 判断已经持久化的幂等轮次。
func (reader chatReader) hasTurn(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := reader.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM bot_chat_turns WHERE id=?)", id).Scan(&exists)
	return exists, err
}

// expireTurns 回收超过租约的回复与轮次，两次写入位于同一事务。
func (tx chatTransaction) expireTurns(ctx context.Context, conversation string, now int64) error {
	if _, err := tx.sql.ExecContext(ctx, `UPDATE bot_chat_replies SET state=?,update_time=? WHERE state IN (?,?) AND turn_id IN (
 SELECT id FROM bot_chat_turns WHERE conversation_id=? AND state=? AND deadline<=?)`,
		TurnInterrupted, now, TurnQueued, TurnRunning, conversation, TurnRunning, now); err != nil {
		return err
	}
	_, err := tx.sql.ExecContext(ctx, `UPDATE bot_chat_turns SET state=?,update_time=? WHERE conversation_id=? AND state=? AND deadline<=?`,
		TurnInterrupted, now, conversation, TurnRunning, now)
	return err
}

// hasRunningTurn 判断当前会话是否还有占用中的轮次。
func (tx chatTransaction) hasRunningTurn(ctx context.Context, conversation string) (bool, error) {
	var running bool
	err := tx.sql.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM bot_chat_turns WHERE conversation_id=? AND state=?)", conversation, TurnRunning).Scan(&running)
	return running, err
}

// checkRunningCapacity 限制群聊受理数量，独立助手仍只允许一个在途轮次。
func (tx chatTransaction) checkRunningCapacity(ctx context.Context, conversation string, isGroup bool) error {
	var running int
	if err := tx.sql.QueryRowContext(ctx, "SELECT count(*) FROM bot_chat_turns WHERE conversation_id=? AND state=?", conversation, TurnRunning).Scan(&running); err != nil {
		return err
	}
	if (!isGroup && running != 0) || running >= group.QueueDepth {
		return ErrChatBusy
	}
	return nil
}

// beginReply 从排队状态领取一个已受理的回复并记录实际开始时间。
func (repository ChatRepository) beginReply(ctx context.Context, id string) error {
	now := time.Now().UnixMilli()
	result, err := repository.db.ExecContext(ctx, `UPDATE bot_chat_replies SET state=?,update_time=?,started_at=? WHERE id=? AND state=?`,
		TurnRunning, now, now, id, TurnQueued)
	return persistence.RequireChanged(result, err)
}

// loadChatProfile 只读取尚可见的 Bot 配置。
func loadChatProfile(ctx context.Context, db storage.RowQuerier, id string) (chatProfile, error) {
	profile := chatProfile{speaker: ReplySpeaker{ID: id}}
	err := db.QueryRowContext(ctx, `SELECT kind,provider,ai_connection_id,name,avatar,instructions,revision,members,directory,purpose FROM bots WHERE id=? AND del_flag='0'`, id).
		Scan(&profile.kind, &profile.provider, &profile.connectionID, &profile.speaker.Name, &profile.speaker.Avatar, &profile.instructions, &profile.revision, &profile.members, &profile.directory, &profile.purpose)
	if errors.Is(err, sql.ErrNoRows) {
		return chatProfile{}, bot.ErrMissing
	}
	return profile, err
}

// chatConversation 校验选择的会话归属；首次发送时为无会话的 Bot 创建起始会话。
func chatConversation(ctx context.Context, tx *sql.Tx, botID, selected string, revision, now int64) (string, error) {
	id, err := findChatConversation(ctx, tx, botID, selected)
	if err != nil || id != "" {
		return id, err
	}
	id = botID + ":0"
	_, err = tx.ExecContext(ctx, `INSERT INTO bot_conversations(id,bot_id,ordinal,configuration_version,active,create_time,update_time)
		VALUES(?,?,0,?,1,?,?)`, id, botID, revision, now, now)
	return id, err
}

// findChatConversation 只读取已存在的目标会话，空 ID 表示首次发送还没有会话。
func findChatConversation(ctx context.Context, db storage.RowQuerier, botID, selected string) (string, error) {
	var id string
	if selected != "" {
		err := db.QueryRowContext(ctx, "SELECT id FROM bot_conversations WHERE id=? AND bot_id=? AND del_flag='0'", selected, botID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return "", bot.ErrMissing
		}
		return id, err
	}
	err := db.QueryRowContext(ctx, "SELECT id FROM bot_conversations WHERE bot_id=? AND del_flag='0' ORDER BY active DESC, ordinal DESC LIMIT 1", botID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// priorMessage 是历史记录中的公开正文及显示名称。
type priorMessage struct {
	// Text 保留原发言角色和存储中的正文。
	ai.Text
	// speaker 是用于群聊上下文的已保存显示名称。
	speaker string
}

// priorMessages 读取摘要覆盖位置之后、本次输入之前最多 20 条公开消息。
// 主动引用由调用方单独带入。
func (reader chatReader) priorMessages(ctx context.Context, conversationID string, after, before int64, quotedMessageID string) ([]priorMessage, error) {
	rows, err := reader.db.QueryContext(ctx, `SELECT m.role,substr(m.body,1,8000),m.speaker,coalesce(r.native_inputs,'[]'),
		CASE WHEN json_valid(m.group_dispatch_json) THEN CASE WHEN json_extract(m.group_dispatch_json,'$.phase') IN (?,?)
		THEN coalesce(substr(json_extract(m.group_dispatch_json,'$.reason'),1,8000),'') ELSE '' END ELSE '' END `+persistence.PublicContextHistory+`
		AND m.sequence>? AND m.sequence<? AND m.id<>? ORDER BY m.sequence DESC LIMIT ?`,
		conversation.GroupAnswered, conversation.GroupNeedsGoal, conversationID, bot.MessageUser, bot.MessageAssistant, TurnCompleted, TurnCompleted, after, before, quotedMessageID, compaction.HistoryLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]priorMessage, 0, compaction.HistoryLimit)
	for rows.Next() {
		var item priorMessage
		var inputs, coordinator string
		if err := rows.Scan(&item.Role, &item.Body, &item.speaker, &inputs, &coordinator); err != nil {
			return nil, err
		}
		if coordinator != "" {
			items = append(items, priorMessage{Text: ai.Text{Role: ai.RoleAssistant, Body: coordinator}, speaker: "群负责人"})
		}
		items = append(items, item)
		var steer []string
		if err := json.Unmarshal([]byte(inputs), &steer); err != nil {
			return nil, err
		}
		for _, text := range slices.Backward(steer) {
			items = append(items, priorMessage{Text: ai.Text{Role: ai.RoleUser, Body: text}})
		}
	}
	return items, rows.Err()
}

// persistChatStart 在同一事务内绑定轮次、消息与当前会话。
func (transaction chatTransaction) persistChatStart(ctx context.Context, botID, turnID string, snapshot *chatSnapshot, now, deadline int64) error {
	tx := transaction.sql
	var sequence int64
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(sequence),0) FROM bot_messages WHERE conversation_id=?", snapshot.conversation).Scan(&sequence); err != nil {
		return err
	}
	snapshot.firstSequence = sequence + 1
	var retryOf sql.NullString
	messageCount := len(snapshot.replies)
	var groupSourceID, dispatch *string
	if snapshot.dispatch != nil {
		payload, err := json.Marshal(snapshot.dispatch)
		if err != nil {
			return err
		}
		encoded := string(payload)
		dispatch = &encoded
		id := turnID + ":user"
		if snapshot.source.id != "" {
			id = snapshot.source.id
		}
		groupSourceID = &id
	}
	if snapshot.retryOf == "" && snapshot.source.id == "" {
		sequence++
		if _, err := tx.ExecContext(ctx, `INSERT INTO bot_messages (id,conversation_id,sequence,role,body,sent_at,create_time,update_time,speaker,speaker_avatar,quoted_message_id,group_dispatch_json)
			VALUES(?,?,?,?,?,?,?,?,?,'',nullif(?,''),?)`, turnID+":user", snapshot.conversation, sequence, bot.MessageUser, snapshot.userText, now, now, now, "", snapshot.quotedMessageID, dispatch); err != nil {
			return err
		}
		for index, id := range snapshot.imageIDs {
			result, err := tx.ExecContext(ctx, `UPDATE bot_images SET message_id=?,position=?,update_time=? WHERE id=? AND bot_id=? AND message_id IS NULL AND del_flag='0'`,
				turnID+":user", index, now, id, botID)
			if err := persistence.RequireChanged(result, err); err != nil {
				return err
			}
		}
		messageCount++
	} else if snapshot.retryOf != "" {
		retryOf = sql.NullString{String: snapshot.retryOf, Valid: true}
	}
	first := chatReply{TurnReply: TurnReply{ID: turnID + ":dispatch"}}
	protocol, modelName := ai.ModeACP, ""
	if len(snapshot.replies) != 0 {
		first = snapshot.replies[0]
		if snapshot.model != nil {
			protocol, modelName = snapshot.model.Mode(), snapshot.model.Name()
		}
	}
	mode := protocol
	if mode != ai.ModeHTTP {
		// 旧列 mode 继续区分本机和 HTTP，protocol 保存实际协议。
		mode = ai.ModeCLI
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO bot_chat_turns(id,conversation_id,assistant_id,state,deadline,mode,model,configuration_version,create_time,update_time,responder_id,retry_of,settings_revision,ai_settings_revision,protocol,result_requested,runtime_override,group_source_id,group_dispatch_json,parallel_group,worktree_id)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, turnID, snapshot.conversation, first.ID, TurnRunning, deadline,
		mode, modelName, first.revision, now, now, first.Speaker.ID, retryOf, snapshot.settingsRevision, snapshot.aiSettingsRevision, protocol, snapshot.resultRequested, snapshot.runtimeOverride, groupSourceID, dispatch, snapshot.parallelGroup, snapshot.worktreeID); err != nil {
		return err
	}
	if snapshot.retryOf == "" && snapshot.source.id == "" && len(snapshot.replies) > 0 {
		target := snapshot.replies[0].memoryTarget
		target.Turn = turnID
		if err := memory.RegisterSource(ctx, tx, target, snapshot.userText, now); err != nil {
			return err
		}
	}
	if snapshot.source.id != "" {
		if err := writeGroupDispatch(ctx, tx, turnID, snapshot.dispatch); err != nil {
			return err
		}
	}
	for index, reply := range snapshot.replies {
		var modelName string
		if reply.model != nil {
			modelName = reply.model.Name()
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO bot_messages(id,conversation_id,sequence,role,body,create_time,update_time,speaker,speaker_avatar)
			VALUES(?,?,?,?,?,?,?,?,?)`, reply.ID, snapshot.conversation, sequence+1+int64(index), bot.MessageAssistant, "", now, now, reply.Speaker.Name, reply.Speaker.Avatar); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO bot_chat_replies(id,turn_id,responder_id,state,configuration_version,create_time,update_time,provider,model,usage_cli)
			VALUES(?,?,?,?,?,?,?,?,?,?)`, reply.ID, turnID, reply.Speaker.ID, TurnQueued, reply.revision, now, now, reply.provider, modelName, reply.usageCLI); err != nil {
			return err
		}
	}
	if err := persistence.ActivateConversation(ctx, tx, botID, snapshot.conversation); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE bot_conversations SET message_count=message_count+?,update_time=? WHERE id=?", messageCount, now, snapshot.conversation); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE bots SET activity=?,update_time=? WHERE id=?", now, now, botID)
	return err
}

// checkpointReply 原子保存回复正文、成员状态及结算时的用量，不改写已终止回复。
func (repository ChatRepository) checkpointReply(ctx context.Context, id, body string, state TurnState, nativeID, scope string, inputs []string, usage *ai.Usage) error {
	return storage.Write(ctx, repository.db, func(tx *sql.Tx) error {
		now := time.Now().UnixMilli()
		in, out, cached := storage.TokenValues(usage)
		changed, err := tx.ExecContext(ctx, `UPDATE bot_chat_replies SET state=?,update_time=?,native_id=?,native_scope=?,native_inputs=?,
			input_tokens=?,output_tokens=?,cached_tokens=?,cost_micro_usd=? WHERE id=? AND state=?
			AND EXISTS(SELECT 1 FROM bot_chat_turns WHERE id=bot_chat_replies.turn_id AND state=?)`, state, now, nativeID, scope, storage.EncodeNativeInputs(inputs), in, out, cached, usage.CostMicroUSD(), id, TurnRunning, TurnRunning)
		if err := persistence.RequireChanged(changed, err); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE bot_messages SET body=?,sent_at=coalesce(sent_at,?),update_time=? WHERE id=?", body, now, now, id)
		return err
	})
}

// finishTurn 按事务处理未运行完的回复，再释放父轮次的会话占用。
// 群聊传入 nil 调度记录时表示由工作台接管，撤销未开始的成员占位。
func (repository ChatRepository) finishTurn(ctx context.Context, id string, state TurnState, dispatch ...*conversation.GroupDispatch) error {
	return storage.Write(ctx, repository.db, func(tx *sql.Tx) error {
		now := time.Now().UnixMilli()
		if _, err := tx.ExecContext(ctx, "UPDATE bot_chat_replies SET state=?,update_time=? WHERE turn_id=? AND state IN (?,?)",
			TurnInterrupted, now, id, TurnQueued, TurnRunning); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, "UPDATE bot_chat_turns SET state=?,update_time=? WHERE id=? AND state=?", state, now, id, TurnRunning)
		if err := persistence.RequireChanged(result, err); err != nil {
			return err
		}
		if len(dispatch) > 0 {
			if dispatch[0] == nil {
				return clearLocalGroupDispatch(ctx, tx, id, now)
			}
			return writeGroupDispatch(ctx, tx, id, dispatch[0])
		}
		return nil
	})
}

// retryRecord 包含一次重试校验所需的已落库快照。
type retryRecord struct {
	// prompt 指向原始用户消息。
	prompt retryPrompt
	// state 和 replyState 是父轮次和回复实际保存的状态。
	state, replyState TurnState
	// botVersion、settingsVersion、aiVersion 是首次发送时的配置版本。
	botVersion, settingsVersion, aiVersion int64
	// mode 和 model 是首次运行的协议和模型标识。
	mode  ai.Mode
	model string
	// latest 表示待重试回复仍是会话最后一条可见消息。
	latest bool
}

// retryRecord 查询已落库的原始输入与用于重试校验的元数据。
func (tx chatTransaction) retryRecord(ctx context.Context, conversation, replyID string) (retryRecord, error) {
	var record retryRecord
	err := tx.sql.QueryRowContext(ctx, `SELECT original.assistant_id, prompt.body, prompt.sequence,coalesce(prompt.quoted_message_id,''),
		attempt.state, coalesce(r.state,attempt.state), original.configuration_version, original.settings_revision, original.ai_settings_revision, coalesce(nullif(original.protocol,''), original.mode), original.model,
		reply.sequence=(SELECT max(sequence) FROM bot_messages WHERE conversation_id=reply.conversation_id AND del_flag='0')
		FROM bot_messages reply
		JOIN bot_chat_turns attempt ON attempt.assistant_id=reply.id AND attempt.conversation_id=reply.conversation_id
		LEFT JOIN bot_chat_replies r ON r.id=reply.id AND r.turn_id=attempt.id
		JOIN bot_chat_turns original ON original.assistant_id=coalesce(attempt.retry_of,attempt.assistant_id)
			AND original.conversation_id=reply.conversation_id AND original.retry_of IS NULL
		JOIN bot_messages prompt ON prompt.id=original.id||':user' AND prompt.conversation_id=reply.conversation_id
			AND prompt.role=? AND prompt.del_flag='0' AND prompt.body<>''
		WHERE reply.id=? AND reply.conversation_id=? AND reply.role=? AND reply.del_flag='0'
			AND attempt.del_flag='0' AND original.del_flag='0' AND original.runtime_override=0 AND original.result_requested=0`,
		bot.MessageUser, replyID, conversation, bot.MessageAssistant).
		Scan(&record.prompt.original, &record.prompt.text, &record.prompt.sequence, &record.prompt.quotedMessageID, &record.state, &record.replyState, &record.botVersion, &record.settingsVersion, &record.aiVersion, &record.mode, &record.model, &record.latest)
	if errors.Is(err, sql.ErrNoRows) {
		return retryRecord{}, bot.ErrMissing
	}
	if err != nil {
		return retryRecord{}, err
	}
	return record, nil
}

// previousNative 查找最近轮次中同一回复者确认的原生地址及其配置范围。
func (tx chatTransaction) previousNative(ctx context.Context, conversation, responder, scope string) (string, error) {
	var id, original string
	var state TurnState
	err := tx.sql.QueryRowContext(ctx, `SELECT r.native_id,r.native_scope,r.state
		FROM bot_chat_replies r JOIN bot_chat_turns t ON t.id=r.turn_id
		WHERE r.responder_id=? AND r.del_flag='0' AND t.id=(
			SELECT id FROM bot_chat_turns WHERE conversation_id=? AND del_flag='0' ORDER BY rowid DESC LIMIT 1
		)`, responder, conversation).Scan(&id, &original, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil || state != TurnCompleted || original != scope || !ai.ValidNativeID(id) {
		return "", err
	}
	return id, nil
}

// registerSkill 在本轮事务提交时一并登记实际接收者和版本。
func (tx chatTransaction) registerSkill(ctx context.Context, a *center.Attempt) error {
	return center.Register(ctx, tx.sql, a)
}

// registerMCP 与本轮受理同事务写入已选项。
func (tx chatTransaction) registerMCP(ctx context.Context, turn string, t contract.Target, sel *policy.Selection) error {
	return gateway.Register(ctx, tx.sql, turn, t, sel)
}
