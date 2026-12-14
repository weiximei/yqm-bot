package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/internal/persistence"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// HistoryScope 指定历史抽屉的读取范围。
type HistoryScope string

const (
	// HistoryAll 查询本地所有 Bot 或群聊会话。
	HistoryAll HistoryScope = "all"
	// HistoryWindow 仅查客户端在本窗口明确访问的会话。
	HistoryWindow HistoryScope = "window"
	// HistoryProject 按当前 Bot 已保存的工作目录查询。
	HistoryProject HistoryScope = "project"
)

// HistoryOrder 指定按更新时间或窗口访问顺序的方向。
type HistoryOrder string

const (
	// HistoryRecent 从最近向最早读取。
	HistoryRecent HistoryOrder = "recent"
	// HistoryOldest 从最早向最近读取。
	HistoryOldest HistoryOrder = "oldest"
)

const (
	// historyBatchSize 限制单页返回的会话数。
	PageSize = 40
	// historyPreviewSize 限制预览的正文条数。
	historyPreviewSize = 40
	// historyVisitLimit 沿用 Desktop 当前窗口的访问条数上限。
	historyVisitLimit = 600
)

// HistoryCursor 表示当前搜索排序中的排他位置。
type HistoryCursor struct {
	// Rank 是更新时间的 Unix 毫秒，窗口范围为非正的访问位置。
	Rank int64 `json:"rank"`
	// ID 是同排序值下唯一的会话身份。
	ID string `json:"id"`
}

// HistoryQuery 是工作台历史抽屉的分页条件。
type HistoryQuery struct {
	// Query 搜索标题、归属、目录或保存的正文，最多 100 个 UTF-16 单元。
	Query string `json:"query"`
	// Scope 是 all、window 或 project。
	Scope HistoryScope `json:"scope"`
	// Order 是 recent 或 oldest。
	Order HistoryOrder `json:"order"`
	// Provider 按当前 Bot 记录的工具类型过滤，省略时查询全部。
	Provider bot.Provider `json:"provider"`
	// ProjectBotID 是当前工作台对应的可见 Bot，服务据此读取已保存的目录。
	ProjectBotID string `json:"projectBotId"`
	// ProjectWorkspaceID 从 Agent 按已登记空间查询绑定同一根目录的 Bot 对话。
	ProjectWorkspaceID string `json:"projectWorkspaceId"`
	// VisitedIDs 是当前窗口访问的会话地址，从最近到最早，最多 600 个。
	VisitedIDs []string `json:"visitedIds"`
	// After 是上页服务返回的分页位置，首批省略。
	After *HistoryCursor `json:"after"`
}

// HistoryEntry 是历史卡片所需的已保存会话信息。
type HistoryEntry struct {
	// ID 是同一 SQLite 中唯一的会话地址。
	ID string `json:"id"`
	// BotID 是拥有会话的 Bot 或群聊身份。
	BotID string `json:"botId"`
	// BotName 是保存的工作台名称。
	BotName string `json:"botName"`
	// Provider 是所属 Bot 的工具类型。
	Provider bot.Provider `json:"provider"`
	// Title 从首条保存的用户正文取得，空会话使用编号。
	Title string `json:"title"`
	// Summary 是最近保存的非空正文摘要，空会话时为空。
	Summary string `json:"summary"`
	// UpdatedAt 是最后活动的 Unix 毫秒。
	UpdatedAt int64 `json:"updatedAt"`
	// MessageCount 是已保存的消息数。
	MessageCount int64 `json:"messageCount"`
	// CanLocate 表示 Bot 仍可见，可尝试切回工作台。
	CanLocate bool `json:"canLocate"`
}

// HistoryList 是一次历史查询的结果。
type HistoryList struct {
	// Items 是本批会话，按所选顺序排列。
	Items []HistoryEntry `json:"items"`
	// Next 是继续查询的位置，到末尾时省略。
	Next *HistoryCursor `json:"next,omitempty"`
	// NoProject 表示当前 Bot 没有已保存的工作目录。
	NoProject bool `json:"noProject"`
}

// HistoryPreviewMessage 是预览中的有界公开文本。
type HistoryPreviewMessage struct {
	// ID 是稳定消息地址。
	ID string `json:"id"`
	// Role 是用户、助手或工具。
	Role bot.MessageRole `json:"role"`
	// Speaker 是已保存的发言者，缺少时由界面显示角色。
	Speaker string `json:"speaker"`
	// Body 是保存正文的前 20,000 个字符。
	Body string `json:"body"`
	// Truncated 表示预览之外还有正文。
	Truncated bool `json:"truncated"`
	// Attachments 仅列出随消息发送且仍可定位的图片原件。
	Attachments []bot.ChatImage `json:"attachments,omitempty"`
}

// HistoryPreview 是一个归档会话的只读预览。
type HistoryPreview struct {
	// Entry 记录该会话的来源和当前定位能力。
	Entry HistoryEntry `json:"entry"`
	// Messages 是当前页最多 40 条，按原发言顺序。
	Messages []HistoryPreviewMessage `json:"messages"`
	// HasEarlier 表示还有超过本次预览范围的消息。
	HasEarlier bool `json:"hasEarlier"`
	// NextBefore 是当前页最早消息的 ID。末页省略，续读时使用同一会话。
	NextBefore string `json:"nextBefore,omitempty"`
}

// HistoryLocation 是 Go 确认激活的 Bot 和会话。
type HistoryLocation struct {
	// BotID 是现在选中的 Bot 或群聊。
	BotID string `json:"botId"`
	// ConversationID 是保存后的默认会话地址。
	ConversationID string `json:"conversationId"`
}

// historyEntryColumns 是索引与预览共用的来源投影，只读取公开消息摘要。
const historyEntryColumns = `c.id,b.id,b.name,b.provider,c.ordinal,c.update_time,c.message_count,b.del_flag='0',
	coalesce((SELECT substr(u.body,1,120) FROM bot_messages u WHERE u.conversation_id=c.id
		AND u.del_flag='0' AND u.role='user' AND u.body<>'' ORDER BY u.sequence LIMIT 1),''),
	coalesce((SELECT substr(m.body,1,240) FROM bot_messages m WHERE m.conversation_id=c.id
		AND m.del_flag='0' AND m.body<>'' ORDER BY m.sequence DESC LIMIT 1),'')`

// scanHistoryEntry 读取共享投影，并为没有用户正文的已保存会话提供稳定标题。
func scanHistoryEntry(scan func(...any) error, extra ...any) (HistoryEntry, error) {
	var row HistoryEntry
	var ordinal int64
	err := scan(append([]any{&row.ID, &row.BotID, &row.BotName, &row.Provider, &ordinal, &row.UpdatedAt,
		&row.MessageCount, &row.CanLocate, &row.Title, &row.Summary}, extra...)...)
	row.Title = strings.Join(strings.Fields(row.Title), " ")
	if row.Title == "" {
		row.Title = fmt.Sprintf("对话 %d", ordinal+1)
	}
	return row, err
}

// ConversationHistory 按已有 SQLite 会话查询有界历史，包含已删除 Bot 的只读对话。
//
//	list, err := historyService.ConversationHistory(ctx, history.HistoryQuery{Scope: history.HistoryAll, Order: history.HistoryRecent})
func (service *Service) ConversationHistory(ctx context.Context, q HistoryQuery) (HistoryList, error) {
	result := HistoryList{Items: make([]HistoryEntry, 0, PageSize)}
	if displaytext.Length(q.Query) > 100 || (q.Provider != "" && !bot.ValidProvider(q.Provider)) ||
		(q.Order != HistoryRecent && q.Order != HistoryOldest) || len(q.VisitedIDs) > historyVisitLimit {
		return result, fmt.Errorf("%w: 历史筛选无效", bot.ErrInput)
	}
	if q.After != nil && (q.After.ID == "" || len(q.After.ID) > 128) {
		return result, fmt.Errorf("%w: 历史分页无效", bot.ErrInput)
	}
	return service.repository.conversationHistory(ctx, q, result)
}

// conversationHistory 按有界条件、排序和游标查询历史。
func (repo repository) conversationHistory(ctx context.Context, q HistoryQuery, result HistoryList) (HistoryList, error) {
	var project string
	visits := "[]"
	switch q.Scope {
	case HistoryAll:
	case HistoryProject:
		var err error
		if q.ProjectWorkspaceID != "" {
			projects, readErr := storage.ReadWorkspaces(ctx, repo.db)
			err = readErr
			for _, candidate := range projects {
				if candidate.ID == q.ProjectWorkspaceID {
					project = candidate.Root
					break
				}
			}
		} else {
			err = repo.db.QueryRowContext(ctx, "SELECT trim(directory) FROM bots WHERE id=? AND del_flag='0'", q.ProjectBotID).Scan(&project)
		}
		if errors.Is(err, sql.ErrNoRows) || (err == nil && project == "") {
			result.NoProject = true
			return result, nil
		}
		if err != nil {
			return result, err
		}
	case HistoryWindow:
		unique := make(map[string]bool, len(q.VisitedIDs))
		for _, id := range q.VisitedIDs {
			if id == "" || len(id) > 128 || unique[id] {
				return result, fmt.Errorf("%w: 窗口会话列表无效", bot.ErrInput)
			}
			unique[id] = true
		}
		if len(q.VisitedIDs) == 0 {
			return result, nil
		}
		data, err := json.Marshal(q.VisitedIDs)
		if err != nil {
			return result, err
		}
		visits = string(data)
	default:
		return result, fmt.Errorf("%w: 历史范围无效", bot.ErrInput)
	}
	matcher := strings.ToLower(strings.TrimSpace(q.Query))
	var after HistoryCursor
	if q.After != nil {
		after = *q.After
	}
	comparison, direction := "<", "DESC"
	if q.Order == HistoryOldest {
		comparison, direction = ">", "ASC"
	}
	// 排序和比较仅从具名枚举选取 SQL 固定片段，其余值始终绑定。
	statement := `WITH visits AS (SELECT value id,-CAST(key AS INTEGER) rank FROM json_each(?)),
		matches AS (SELECT c.id,coalesce(v.rank,c.update_time) rank
			FROM bot_conversations c JOIN bots b ON b.id=c.bot_id LEFT JOIN visits v ON v.id=c.id
			WHERE c.del_flag='0' AND (?=0 OR v.id IS NOT NULL) AND (?='' OR trim(b.directory)=?)
			AND (?='' OR b.provider=?)
			AND (?='' OR instr(lower(b.name),?)>0 OR instr(b.name_key,?)>0 OR instr(lower(b.directory),?)>0
				OR EXISTS(SELECT 1 FROM bot_messages m WHERE m.conversation_id=c.id AND m.del_flag='0'
					AND instr(lower(m.body),?)>0)))
		SELECT ` + historyEntryColumns + `,x.rank FROM matches x
			JOIN bot_conversations c ON c.id=x.id JOIN bots b ON b.id=c.bot_id
			WHERE (?='' OR (x.rank,x.id)` + comparison + `(?,?))
			ORDER BY x.rank ` + direction + `,x.id ` + direction + ` LIMIT ?`
	rows, err := repo.db.QueryContext(ctx, statement, visits, q.Scope == HistoryWindow, project, project,
		q.Provider, q.Provider, matcher, matcher, displaytext.Fold(matcher), matcher, matcher, after.ID, after.Rank, after.ID, PageSize+1)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	var last HistoryCursor
	for rows.Next() {
		if len(result.Items) == PageSize {
			result.Next = &last
			break
		}
		var rank int64
		row, err := scanHistoryEntry(rows.Scan, &rank)
		if err != nil {
			return result, err
		}
		last = HistoryCursor{ID: row.ID, Rank: rank}
		result.Items = append(result.Items, row)
	}
	return result, rows.Err()
}

// PreviewHistory 从精确地址读取会话的公开文本，已删除的 Bot 仍可预览。
//
//	preview, err := historyService.PreviewHistory(ctx, conversationID)
func (service *Service) PreviewHistory(ctx context.Context, conversationID string) (HistoryPreview, error) {
	return service.repository.previewHistory(ctx, conversationID, "")
}

// EarlierHistory 按同一会话中可见消息的排他位置读取更早预览，保留删除后只读能力。
//
//	page, err := historyService.EarlierHistory(ctx, conversationID, preview.NextBefore)
func (service *Service) EarlierHistory(ctx context.Context, conversationID, before string) (HistoryPreview, error) {
	if before == "" || len(before) > 128 {
		return HistoryPreview{}, bot.ErrInput
	}
	return service.repository.previewHistory(ctx, conversationID, before)
}

// previewHistory 根据会话和已验证的序号读取有界正文。
func (repo repository) previewHistory(ctx context.Context, conversationID, before string) (HistoryPreview, error) {
	row := repo.db.QueryRowContext(ctx, `SELECT `+historyEntryColumns+`
		FROM bot_conversations c JOIN bots b ON b.id=c.bot_id WHERE c.id=? AND c.del_flag='0'`, conversationID)
	entry, err := scanHistoryEntry(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return HistoryPreview{}, bot.ErrMissing
	}
	if err != nil {
		return HistoryPreview{}, err
	}
	// 先校验同一会话的游标，再以固定的序号范围使用消息索引。
	var bound int64
	if before != "" {
		err := repo.db.QueryRowContext(ctx, `SELECT sequence FROM bot_messages
			WHERE conversation_id=? AND id=? AND del_flag='0' AND body<>''`, entry.ID, before).Scan(&bound)
		if errors.Is(err, sql.ErrNoRows) {
			return HistoryPreview{}, bot.ErrMissing
		}
		if err != nil {
			return HistoryPreview{}, err
		}
	}
	result := HistoryPreview{Entry: entry, Messages: make([]HistoryPreviewMessage, 0, historyPreviewSize)}
	botID := ""
	if entry.CanLocate {
		botID = entry.BotID
	}
	predicate, args := "", []any{botID, entry.ID}
	if before != "" {
		predicate = " AND sequence<?"
		args = append(args, bound)
	}
	args = append(args, historyPreviewSize+1)
	rows, err := repo.db.QueryContext(ctx, `SELECT id,role,speaker,substr(body,1,20000),length(body)>20000,
		(SELECT json_group_array(json_object('id',a.id,'name',a.name,'mediaType',a.media_type,'size',length(a.bytes)) ORDER BY a.position)
		 FROM bot_images a WHERE a.message_id=bot_messages.id AND a.bot_id=? AND a.del_flag='0')
		FROM bot_messages WHERE conversation_id=? AND del_flag='0' AND body<>''`+predicate+`
		ORDER BY sequence DESC LIMIT ?`, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(result.Messages) == historyPreviewSize {
			result.HasEarlier = true
			result.NextBefore = result.Messages[len(result.Messages)-1].ID
			break
		}
		var message HistoryPreviewMessage
		var attachments string
		if err := rows.Scan(&message.ID, &message.Role, &message.Speaker, &message.Body, &message.Truncated, &attachments); err != nil {
			return result, err
		}
		if err := json.Unmarshal([]byte(attachments), &message.Attachments); err != nil {
			return result, err
		}
		result.Messages = append(result.Messages, message)
	}
	slices.Reverse(result.Messages)
	return result, rows.Err()
}

// LocateHistory 在同一 SQLite 事务内选择目标 Bot 和会话。原 Bot 的流式请求可继续运行。
//
//	address, err := historyService.LocateHistory(ctx, conversationID)
func (service *Service) LocateHistory(ctx context.Context, conversationID string) (HistoryLocation, error) {
	return service.repository.locateHistory(ctx, conversationID)
}

// locateHistory 在同一事务提交 Bot 和会话的选择，并保留目标 Bot 的会话占用校验。
func (repo repository) locateHistory(ctx context.Context, conversationID string) (HistoryLocation, error) {
	address := HistoryLocation{ConversationID: conversationID}
	err := repo.write(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT c.bot_id FROM bot_conversations c
			JOIN bots b ON b.id=c.bot_id AND b.del_flag='0' WHERE c.id=? AND c.del_flag='0'`, conversationID).Scan(&address.BotID)
		if errors.Is(err, sql.ErrNoRows) {
			return bot.ErrMissing
		}
		if err != nil {
			return err
		}
		if err := selectConversation(ctx, tx, address.BotID, conversationID); err != nil {
			return err
		}
		return persistence.SelectBot(ctx, tx, address.BotID)
	})
	return address, err
}
