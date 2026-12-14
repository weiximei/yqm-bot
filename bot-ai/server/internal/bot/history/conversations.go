package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/group"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/internal/persistence"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// historyPageSize 是一页消息的上限。
const historyPageSize = 20

// ErrConversationLimit 表示可见对话达到原工作台的每个 Bot 保存上限。
var ErrConversationLimit = fmt.Errorf("当前 Bot 最多保留 %d 个本地对话", bot.MaxConversations)

// Conversation 是可切换的历史会话摘要。
type Conversation struct {
	// ID 是原 Desktop 或 Web 创建的会话地址。
	ID string `json:"id"`
	// Ordinal 是从零开始的同一 Bot 会话序号。
	Ordinal int64 `json:"ordinal"`
	// UpdatedAt 是最近活动时刻，空会话使用创建时间，单位为 Unix 毫秒。
	UpdatedAt int64 `json:"updatedAt"`
	// Active 表示当前默认会话。首次迁入时沿用 Desktop，创建、切换或发送消息时更新。
	Active bool `json:"active"`
	// MessageCount 是已保存正文数量。
	MessageCount int64 `json:"messageCount"`
}

// MessageSource 是本次 Bot 处理所绑定的原始用户消息。
type MessageSource struct {
	// ID 用于跨分页精确定位。来源已不可读时为空。
	ID string `json:"id"`
	// Summary 是最多 240 个字符的公开正文，不携带附件或执行细节。
	Summary string `json:"summary"`
	// Sequence 用于读取包含原消息的历史页，来源不可读时为 0。
	Sequence int64 `json:"sequence"`
}

// MessageQuote 是用户新消息主动引用的旧消息，不改变新任务的来源。
type MessageQuote struct {
	// MessageSource 提供旧消息定位用的标识、摘要和顺序。
	MessageSource
	// Author 是旧消息原发言人的显示名，引用不可读时为空。
	Author string `json:"author"`
}

// Message 是可安全显示的只读消息。
type Message struct {
	// WorktreeID 是本条回复关联的任务目录。
	WorktreeID string `json:"worktreeId,omitempty"`
	// ID 是稳定记录 ID，用于列表键。
	ID string `json:"id"`
	// Sequence 是当前会话中的正序位置，用于从引用定位到对应页面。
	Sequence int64 `json:"sequence"`
	// Role 表示用户、助手或工具。
	Role bot.MessageRole `json:"role"`
	// Speaker 是历史显示名，无记录时为空。
	Speaker string `json:"speaker"`
	// SpeakerID 是 Go 接续的新回复者身份。旧记录无法确认时省略。
	SpeakerID string `json:"speakerId,omitempty"`
	// SpeakerAvatar 是历史角色头像身份，缺失或失效时为空。
	SpeakerAvatar bot.Avatar `json:"speakerAvatar"`
	// Provider 是实际回复使用的工具品牌，导入的旧消息可以为空。
	Provider bot.Provider `json:"provider,omitempty"`
	// Body 保存原始正文。
	Body string `json:"body"`
	// NativeInputs 记录该回复确认的运行中追加，答案不在这里保存。
	NativeInputs []string `json:"nativeInputs,omitempty"`
	// ExecutionRecords 是此回复的公开工具记录和授权处理结果。
	ExecutionRecords []ai.ExecutionRecord `json:"executionRecords,omitempty"`
	// ElapsedMS 只为记录了开始时间且已经结算的回复提供耗时，单位毫秒。
	ElapsedMS *int64 `json:"elapsedMs,omitempty"`
	// Images 描述用户这次实际发送的图片，旧正文或引用摘要不复制附件。
	Images []bot.ChatImage `json:"images,omitempty"`
	// SentAt 是原始 Unix 毫秒时间，未存储时为 null。
	SentAt *int64 `json:"sentAt"`
	// State 是 Go 生成的回复状态；从 Desktop 导入的消息和用户消息留空。
	State conversation.TurnState `json:"state,omitempty"`
	// RetryOf 是重试关联的首条回复，普通回复省略。
	RetryOf string `json:"retryOf,omitempty"`
	// Source 是触发本次处理的用户消息。无法确定归属的迁入记录省略。
	Source *MessageSource `json:"source,omitempty"`
	// Quote 是用户发送时主动附带的引用，普通消息省略。
	Quote *MessageQuote `json:"quote,omitempty"`
	// Dispatch 用于重启后读回群负责人的分工和接力结果。
	Dispatch *conversation.GroupDispatch `json:"dispatch,omitempty"`
	// Retryable 标记当前独立会话最近且已确认终态的失败回复。开始重试时还需验证连接和配置。
	Retryable bool `json:"retryable,omitempty"`
	// CanPrepareFollowup 标记已确认终态的单聊失败或中断回复。超时推测的状态不开放草稿准备。
	CanPrepareFollowup bool `json:"canPrepareFollowup,omitempty"`
	// Result 是显式请求确认的成功回复状态，其他消息留空。
	Result bot.ResultState `json:"result,omitempty"`
}

// MessagePage 按消息顺序返回一页或空列表，并提供读取更早正文的游标。
type MessagePage struct {
	// Messages 按原顺序升序排列。
	Messages []Message `json:"messages"`
	// Before 为更早一页的排他序号，0 表示已到最早一页。
	Before int64 `json:"before"`
	// WorktreeID 是会话新消息使用的任务身份，与分页游标无关。
	WorktreeID string `json:"worktreeId"`
}

// Conversations 返回可见 Bot 的历史会话，由最近会话排到最早会话。
func (service *Service) Conversations(ctx context.Context, botID string) ([]Conversation, error) {
	return service.repository.conversations(ctx, botID)
}

// conversations 核对可见目录归属并读取有界会话列表。
func (repo repository) conversations(ctx context.Context, botID string) ([]Conversation, error) {
	var exists bool
	if err := repo.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM bots WHERE id=? AND del_flag='0')", botID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, bot.ErrMissing
	}
	rows, err := repo.db.QueryContext(ctx, `SELECT c.id,c.ordinal,c.update_time,c.active,c.message_count
		FROM bot_conversations c JOIN bots b ON b.id=c.bot_id AND b.del_flag='0'
		WHERE c.bot_id=? AND c.del_flag='0' ORDER BY c.ordinal DESC LIMIT ?`, botID, bot.MaxConversations)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Conversation, 0)
	for rows.Next() {
		var item Conversation
		if err := rows.Scan(&item.ID, &item.Ordinal, &item.UpdatedAt, &item.Active, &item.MessageCount); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// CreateConversation 为可见 Bot 建立空会话并设置默认会话。相同 requestID 返回原结果，
// 不会重建会话或再次切换默认会话。模型仍由后续消息请求启动。
//
//	requestID := uuid.New().String()
//	conversation, err := historyService.CreateConversation(ctx, botID, requestID)
func (service *Service) CreateConversation(ctx context.Context, botID, requestID string) (Conversation, error) {
	if !conversation.ValidID(requestID) {
		return Conversation{}, fmt.Errorf("%w: 新建对话需提供 UUID v4", bot.ErrInput)
	}
	// 独立命名空间可以幂等重试，同时保留 Desktop 的 Bot ID:序号地址。
	item := Conversation{ID: botID + ":web:" + strings.ToLower(requestID)}
	return service.repository.createConversation(ctx, botID, item)
}

// createConversation 原子验证并创建空会话，重复请求返回已有记录。
func (repo repository) createConversation(ctx context.Context, botID string, item Conversation) (Conversation, error) {
	err := repo.write(ctx, func(tx *sql.Tx) error {
		var revision int64
		err := tx.QueryRowContext(ctx, "SELECT revision FROM bots WHERE id=? AND del_flag='0'", botID).Scan(&revision)
		if errors.Is(err, sql.ErrNoRows) {
			return bot.ErrMissing
		}
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `SELECT ordinal,update_time,active,message_count
			FROM bot_conversations WHERE id=? AND bot_id=? AND del_flag='0'`, item.ID, botID).
			Scan(&item.Ordinal, &item.UpdatedAt, &item.Active, &item.MessageCount)
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		now := time.Now().UnixMilli()
		busy, err := persistence.HasActiveTurn(ctx, tx, botID, now)
		if err != nil {
			return err
		}
		if busy {
			return conversation.ErrBusy
		}
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT count(CASE WHEN del_flag='0' THEN 1 END),coalesce(max(ordinal),-1)
			FROM bot_conversations WHERE bot_id=?`, botID).Scan(&count, &item.Ordinal); err != nil {
			return err
		}
		if count >= bot.MaxConversations {
			return ErrConversationLimit
		}
		item.Ordinal++
		item.UpdatedAt, item.Active = now, true
		if _, err := tx.ExecContext(ctx, `INSERT INTO bot_conversations(id,bot_id,ordinal,configuration_version,create_time,update_time)
			VALUES(?,?,?,?,?,?)`, item.ID, botID, item.Ordinal, revision, now, now); err != nil {
			return err
		}
		return persistence.ActivateConversation(ctx, tx, botID, item.ID)
	})
	return item, err
}

// SelectConversation 保存选定的可见对话，重新选择当前对话不会打断正在处理的回复。
//
//	err := historyService.SelectConversation(ctx, botID, conversationID)
func (service *Service) SelectConversation(ctx context.Context, botID, conversationID string) error {
	return service.repository.selectConversation(ctx, botID, conversationID)
}

// selectConversation 在写事务中提交通过占用校验的会话选择。
func (repo repository) selectConversation(ctx context.Context, botID, conversationID string) error {
	return repo.write(ctx, func(tx *sql.Tx) error {
		return selectConversation(ctx, tx, botID, conversationID)
	})
}

// selectConversation 在调用者的写事务中校验归属与活动轮次，然后保存选择。
func selectConversation(ctx context.Context, tx *sql.Tx, botID, conversationID string) error {
	var active bool
	err := tx.QueryRowContext(ctx, `SELECT c.active FROM bot_conversations c
		JOIN bots b ON b.id=c.bot_id AND b.del_flag='0'
		WHERE c.bot_id=? AND c.id=? AND c.del_flag='0'`, botID, conversationID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		return bot.ErrMissing
	}
	if err != nil || active {
		return err
	}
	running, err := persistence.HasActiveTurn(ctx, tx, botID, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	if running {
		return conversation.ErrBusy
	}
	return persistence.ActivateConversation(ctx, tx, botID, conversationID)
}

// Messages 读取指定可见 Bot 的一页会话正文。before 为 0 时读取最新一页。
func (service *Service) Messages(ctx context.Context, botID, conversationID string, before int64) (MessagePage, error) {
	if before < 0 {
		return MessagePage{}, fmt.Errorf("%w: 消息游标无效", bot.ErrInput)
	}
	return service.repository.messages(ctx, botID, conversationID, before)
}

// messages 查询可见会话正文与关联的结果和附件。
func (repo repository) messages(ctx context.Context, botID, conversationID string, before int64) (MessagePage, error) {
	page := MessagePage{Messages: make([]Message, 0, historyPageSize)}
	err := repo.db.QueryRowContext(ctx, `SELECT coalesce((SELECT t.worktree_id FROM bot_chat_turns t
		WHERE t.conversation_id=c.id AND t.del_flag='0' AND t.retry_of IS NULL ORDER BY t.rowid DESC LIMIT 1),'')
		FROM bot_conversations c JOIN bots b ON b.id=c.bot_id AND b.del_flag='0'
		WHERE c.bot_id=? AND c.id=? AND c.del_flag='0'`, botID, conversationID).Scan(&page.WorktreeID)
	if errors.Is(err, sql.ErrNoRows) {
		return page, bot.ErrMissing
	}
	if err != nil {
		return page, err
	}
	if before == 0 {
		before = math.MaxInt64
	}
	rows, err := repo.db.QueryContext(ctx, `SELECT m.id,m.role,m.speaker,m.speaker_avatar,m.body,m.sent_at,m.sequence,coalesce(r.responder_id,legacy.responder_id,''),coalesce(r.provider,''),
		CASE WHEN coalesce(r.state,legacy.state) IN (?,?) AND coalesce(t.deadline,legacy.deadline)<=?
		THEN ? ELSE coalesce(r.state,legacy.state,'') END,
		coalesce(t.retry_of,legacy.retry_of,''),coalesce(r.native_inputs,'[]'),coalesce(r.execution_records,'[]'),
		CASE WHEN r.started_at>0 AND r.state NOT IN (?,?) THEN max(0,r.update_time-r.started_at) END,
		(SELECT json_group_array(json_object('id',a.id,'name',a.name,'mediaType',a.media_type,'size',a.size))
			FROM (SELECT id,name,media_type,length(bytes) AS size FROM bot_images
				WHERE message_id=m.id AND bot_id=b.id AND del_flag='0' ORDER BY position) a),
		coalesce(t.id,legacy.id,'')<>'',coalesce(source.id,''),coalesce(substr(source.body,1,240),''),coalesce(source.sequence,0),
		m.quoted_message_id IS NOT NULL,coalesce(quoted.id,''),coalesce(substr(quoted.body,1,240),''),coalesce(quoted.sequence,0),
		CASE WHEN quoted.role=? THEN '你' WHEN quoted.role=? THEN coalesce(nullif(quoted.speaker,''),'助手') ELSE '' END,
		coalesce(m.group_dispatch_json,t.group_dispatch_json,''),coalesce(t.deadline,group_turn.deadline,0),
		CASE WHEN b.kind=? AND m.role=? AND coalesce(t.state,legacy.state) IN (?,?)
			AND coalesce(t.state,legacy.state)=coalesce(r.state,legacy.state)
			AND coalesce(t.runtime_override,legacy.runtime_override,0)=0 AND coalesce(t.result_requested,legacy.result_requested,0)=0
   AND coalesce(t.configuration_version,legacy.configuration_version)=cast(b.revision AS INTEGER)
			AND coalesce(t.settings_revision,legacy.settings_revision)=cast(coalesce(c.revision,'0') AS INTEGER)
			AND (coalesce(t.mode,legacy.mode)<>'cli' OR coalesce(t.protocol,legacy.protocol,'') IN (?,?,?))
			AND coalesce(t.ai_settings_revision,legacy.ai_settings_revision)=coalesce((
				SELECT cast(s.revision AS INTEGER) FROM workbench_settings s
				WHERE s.kind='ai' AND s.del_flag='0' AND s.id=CASE WHEN b.ai_connection_id<>'' THEN ? WHEN r.provider IS NOT NULL AND r.provider<>'codex' THEN r.provider||':'||coalesce(nullif(t.protocol,''),t.mode) ELSE coalesce(nullif(t.protocol,''),nullif(legacy.protocol,''),t.mode,legacy.mode) END
			),0)
			AND m.sequence=(SELECT max(sequence) FROM bot_messages WHERE conversation_id=c.id AND del_flag='0')
		THEN 1 ELSE 0 END,
		CASE WHEN b.kind=? AND m.role=? AND coalesce(t.state,legacy.state) IN (?,?)
			AND coalesce(t.state,legacy.state)=coalesce(r.state,legacy.state)
		THEN 1 ELSE 0 END,
  CASE WHEN t.result_requested=1 AND r.state=? AND m.body<>'' THEN
   CASE WHEN r.result_accepted_at IS NOT NULL THEN ? ELSE ? END ELSE '' END,coalesce(t.worktree_id,legacy.worktree_id,group_turn.worktree_id,'')
  FROM bot_messages m JOIN bot_conversations c ON c.id=m.conversation_id AND c.del_flag='0'
		JOIN bots b ON b.id=c.bot_id AND b.del_flag='0'
		LEFT JOIN bot_chat_replies r ON r.id=m.id
		LEFT JOIN bot_chat_turns t ON t.id=r.turn_id
		LEFT JOIN bot_chat_turns legacy ON r.id IS NULL AND legacy.assistant_id=m.id
		LEFT JOIN bot_chat_turns original ON original.assistant_id=coalesce(t.retry_of,legacy.retry_of)
			AND original.conversation_id=c.id AND original.del_flag='0'
		LEFT JOIN bot_messages source ON source.id=coalesce(t.group_source_id,(CASE WHEN coalesce(t.retry_of,legacy.retry_of,'')<>''
			THEN original.id ELSE coalesce(t.id,legacy.id) END)||':user')
			AND source.conversation_id=c.id AND source.role=? AND source.del_flag='0'
		LEFT JOIN bot_messages quoted ON quoted.id=m.quoted_message_id AND quoted.conversation_id=c.id
			AND quoted.del_flag='0' AND quoted.sequence<m.sequence
		LEFT JOIN bot_chat_turns group_turn ON m.group_dispatch_json IS NOT NULL AND group_turn.id=(SELECT previous.id FROM bot_chat_turns previous WHERE previous.group_source_id=m.id AND previous.retry_of IS NULL AND previous.del_flag='0' ORDER BY rowid DESC LIMIT 1)
		WHERE c.bot_id=? AND c.id=? AND m.del_flag='0' AND m.sequence<? ORDER BY m.sequence DESC LIMIT ?`,
		conversation.TurnQueued, conversation.TurnRunning, time.Now().UnixMilli(), conversation.TurnInterrupted,
		conversation.TurnQueued, conversation.TurnRunning,
		bot.MessageUser, bot.MessageAssistant,
		bot.KindAssistant, bot.MessageAssistant, conversation.TurnFailed, conversation.TurnInterrupted, ai.ModeACP, ai.ModeAppServer, ai.ModeSDK, aiprofile.SettingID,
		bot.KindAssistant, bot.MessageAssistant, conversation.TurnFailed, conversation.TurnInterrupted, conversation.TurnCompleted, bot.ResultAccepted, bot.ResultReady, bot.MessageUser, botID, conversationID, before, historyPageSize+1)
	if err != nil {
		return MessagePage{}, err
	}
	defer rows.Close()
	var sequence int64
	for rows.Next() {
		if len(page.Messages) == historyPageSize {
			page.Before = sequence
			break
		}
		var msg Message
		var source MessageSource
		var quote MessageQuote
		var bound, quoted bool
		var inputs string
		var executions string
		var images string
		var groupJSON string
		var deadline int64
		if err := rows.Scan(&msg.ID, &msg.Role, &msg.Speaker, &msg.SpeakerAvatar, &msg.Body, &msg.SentAt, &msg.Sequence,
			&msg.SpeakerID, &msg.Provider, &msg.State, &msg.RetryOf, &inputs, &executions, &msg.ElapsedMS, &images, &bound, &source.ID, &source.Summary, &source.Sequence,
			&quoted, &quote.ID, &quote.Summary, &quote.Sequence, &quote.Author,
			&groupJSON, &deadline,
			&msg.Retryable, &msg.CanPrepareFollowup, &msg.Result, &msg.WorktreeID); err != nil {
			return MessagePage{}, err
		}
		if err := json.Unmarshal([]byte(inputs), &msg.NativeInputs); err != nil {
			return MessagePage{}, err
		}
		if err := json.Unmarshal([]byte(executions), &msg.ExecutionRecords); err != nil {
			return MessagePage{}, err
		}
		if err := json.Unmarshal([]byte(images), &msg.Images); err != nil {
			return MessagePage{}, err
		}
		if !bot.ValidMessageRole(msg.Role) {
			return MessagePage{}, fmt.Errorf("历史消息角色未知")
		}
		if !bot.ValidProvider(msg.Provider) {
			msg.Provider = ""
		}
		if bound && msg.Role == bot.MessageAssistant {
			msg.Source = &source
		}
		if quoted && msg.Role == bot.MessageUser {
			msg.Quote = &quote
		}
		if groupJSON != "" {
			var dispatch conversation.GroupDispatch
			if err := json.Unmarshal([]byte(groupJSON), &dispatch); err != nil {
				return MessagePage{}, err
			}
			if deadline > 0 && deadline <= time.Now().UnixMilli() {
				switch dispatch.Phase {
				case conversation.GroupRouting, conversation.GroupAssigned, conversation.GroupReviewing:
					group.Finish(&dispatch, conversation.TurnInterrupted)
				}
			}
			msg.Dispatch = &dispatch
		}
		sequence = msg.Sequence
		page.Messages = append(page.Messages, msg)
	}
	slices.Reverse(page.Messages)
	return page, rows.Err()
}
