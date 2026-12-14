package comments

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// repository 持有批注域的 SQLite 访问，连接由服务入口关闭。
type repository struct {
	// db 是服务共用的本机 SQLite 连接池。
	db *sql.DB
}

// write 在同一事务内读取并保存批注。任何一步失败时回滚。
func (repo repository) write(ctx context.Context, action func(commentTransaction) error) error {
	return storage.Write(ctx, repo.db, func(tx *sql.Tx) error { return action(commentTransaction{sql: tx}) })
}

// commentTransaction 提供同一份写快照中的批注读写。
type commentTransaction struct {
	// sql 是单次批注变更的 SQLite 写事务。
	sql *sql.Tx
}

// findComment 在同一写事务内重读批注及其回执。
func (tx commentTransaction) findComment(ctx context.Context, pair Pair, id string) (Comment, error) {
	return findComment(ctx, tx.sql, pair, id)
}

// findComment 读取当前持久化的批注及其回执。
func (repo repository) findComment(ctx context.Context, pair Pair, id string) (Comment, error) {
	return findComment(ctx, repo.db, pair, id)
}

// pageSize 限制单次读取历史时返回的批注数量。
const pageSize = 50

// findComment 只读取同一工作区配对下未删除的真实批注。
func findComment(ctx context.Context, db storage.RowQuerier, pair Pair, id string) (Comment, error) {
	var item Comment
	var revision int64
	var body string
	err := db.QueryRowContext(ctx, `SELECT revision,body FROM worktree_review_comments
		WHERE workspace_id=? AND target_id=? AND id=? AND del_flag='0'`, pair.SourceID, pair.TargetID, id).Scan(&revision, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return item, conversation.ErrMissing
	}
	if err != nil {
		return item, err
	}
	if err := json.Unmarshal([]byte(body), &item); err != nil {
		return item, err
	}
	item.Revision = revision
	item.Receipt, err = commentReceipt(ctx, db, pair, id)
	return item, err
}

// insertComment 为一次显式新增分配唯一持久身份，重复请求可读取同一条记录。
func (tx commentTransaction) insertComment(ctx context.Context, pair Pair, item Comment) error {
	body, err := json.Marshal(item)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	result, err := tx.sql.ExecContext(ctx, `INSERT INTO worktree_review_comments(id,workspace_id,target_id,body,create_time,update_time)
		VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, item.ID, pair.SourceID, pair.TargetID, string(body), now, now)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 1 {
		return err
	}
	old, err := tx.findComment(ctx, pair, item.ID)
	if err != nil {
		return err
	}
	if old.Receipt != nil || old != item {
		return conversation.ErrSettingsConflict
	}
	return nil
}

// updateComment 按前一修订写入，逻辑删除仍保留审查证据。
func (tx commentTransaction) updateComment(ctx context.Context, pair Pair, item Comment, remove bool) error {
	item.Receipt = nil // 回执取自实际受理轮次，不冗余写到批注。
	body, err := json.Marshal(item)
	if err != nil {
		return err
	}
	flag := "0"
	if remove {
		flag = "1"
	}
	result, err := tx.sql.ExecContext(ctx, `UPDATE worktree_review_comments SET body=?,revision=?,update_time=?,del_flag=?
		WHERE id=? AND workspace_id=? AND target_id=? AND revision=? AND del_flag='0'`,
		string(body), item.Revision, time.Now().UnixMilli(), flag, item.ID, pair.SourceID, pair.TargetID, item.Revision-1)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		err = conversation.ErrSettingsConflict
	}
	return err
}

// batchBody 保存对外预览及不接受客户端赋值的群成员身份。
type batchBody struct {
	Batch
	// Member 是发送时必须仍然匹配的原回复人。
	Member string `json:"member,omitempty"`
}

// insertBatch 保存不可变文本及来源，使请求重试使用同一批次身份。
func (repo repository) insertBatch(ctx context.Context, pair Pair, batch Batch) error {
	body, err := json.Marshal(batchBody{Batch: batch, Member: batch.MemberID})
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	owner := batch.Recipient.ID
	if batch.Recipient.Kind == Bot {
		owner = batch.Recipient.ConversationID
	}
	result, err := repo.db.ExecContext(ctx, `INSERT INTO worktree_review_batches(id,workspace_id,target_id,kind,owner_id,body,create_time,update_time)
		SELECT ?,?,?,?,?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM agent_turns WHERE id=?) AND NOT EXISTS(SELECT 1 FROM bot_chat_turns WHERE id=?)
		ON CONFLICT(id) DO NOTHING`, batch.ID, pair.SourceID, pair.TargetID, batch.Recipient.Kind, owner, string(body), now, now, batch.ID, batch.ID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		err = conversation.ErrSettingsConflict
	}
	return err
}

// findBatch 只在原配对中恢复既有交接，禁止更换收件身份或内容。
func (repo repository) findBatch(ctx context.Context, pair Pair, id string) (Batch, error) {
	var record batchBody
	var body string
	err := repo.db.QueryRowContext(ctx, `SELECT body FROM worktree_review_batches
		WHERE id=? AND workspace_id=? AND target_id=? AND del_flag='0'`, id, pair.SourceID, pair.TargetID).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return Batch{}, conversation.ErrMissing
	}
	if err != nil {
		return Batch{}, err
	}
	if err := json.Unmarshal([]byte(body), &record); err != nil {
		return Batch{}, err
	}
	record.Batch.MemberID = record.Member
	return record.Batch, nil
}

// acceptedTurn 只接受同一轮次、接收身份、原文字和任务。回执和原会话轮次共享持久化事实。
const acceptedTurn = `((b.kind=? AND EXISTS(SELECT 1 FROM agent_turns a WHERE a.id=b.id AND a.session_id=b.owner_id AND a.request=json_extract(b.body,'$.text')))
	OR (b.kind=? AND EXISTS(SELECT 1 FROM bot_chat_turns t JOIN bot_messages m ON m.id=t.id||':user' AND m.conversation_id=t.conversation_id
		JOIN bot_messages reply ON reply.id=t.assistant_id AND reply.conversation_id=t.conversation_id
		WHERE t.id=b.id AND t.conversation_id=b.owner_id AND t.worktree_id=b.workspace_id
		AND m.body=(CASE WHEN json_type(b.body,'$.member') IS NOT NULL THEN '@'||reply.speaker||' ' ELSE '' END)||json_extract(b.body,'$.text')
		AND t.responder_id=coalesce(json_extract(b.body,'$.member'),json_extract(b.body,'$.recipient.id')))))`

// accepted 查询原会话是否已经持久化了该批次。
func (repo repository) accepted(ctx context.Context, batch Batch) (bool, error) {
	var exists bool
	err := repo.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM worktree_review_batches b WHERE b.id=? AND `+acceptedTurn+`)`, batch.ID, Agent, Bot).Scan(&exists)
	return exists, err
}

// commentReceipt 从实际新轮次派生回执，失败、复制及未发送的预览不参与。
func commentReceipt(ctx context.Context, db storage.RowQuerier, pair Pair, id string) (*Receipt, error) {
	var receipt Receipt
	var recipient string
	err := db.QueryRowContext(ctx, `SELECT b.id,json_extract(b.body,'$.recipient'),
		coalesce((SELECT n.id FROM agent_turns a JOIN agent_turns n ON n.session_id=a.session_id AND n.rowid>a.rowid
			WHERE a.id=b.id AND n.del_flag='0' ORDER BY n.rowid LIMIT 1),''),
		coalesce((SELECT m.sequence FROM bot_messages m WHERE m.id=b.id||':user' AND m.conversation_id=b.owner_id AND m.del_flag='0'),0)
		FROM worktree_review_batches b
		WHERE b.workspace_id=? AND b.target_id=? AND b.del_flag='0' AND `+acceptedTurn+`
		AND EXISTS(SELECT 1 FROM json_each(b.body,'$.entries') AS selection WHERE json_extract(selection.value,'$.id')=?)
		ORDER BY b.rowid DESC LIMIT 1`, pair.SourceID, pair.TargetID, Agent, Bot, id).Scan(&receipt.BatchID, &recipient, &receipt.Before, &receipt.Sequence)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(recipient), &receipt.Recipient); err != nil {
		return nil, err
	}
	return &receipt, nil
}

// list 扫描指定工作区配对的批注并补齐已受理轮次的回执。
func (repo repository) list(ctx context.Context, pair Pair, before int64) (Page, error) {
	page := Page{Items: make([]Comment, 0, pageSize)}
	rows, err := repo.db.QueryContext(ctx, `SELECT rowid,revision,body FROM worktree_review_comments
		WHERE workspace_id=? AND target_id=? AND del_flag='0' AND (?=0 OR rowid<?)
		ORDER BY rowid DESC LIMIT ?`, pair.SourceID, pair.TargetID, before, before, pageSize+1)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	var cursor int64
	for rows.Next() {
		if len(page.Items) == pageSize {
			page.Before = cursor
			break
		}
		var revision int64
		var body string
		var item Comment
		if err := rows.Scan(&cursor, &revision, &body); err != nil {
			return page, err
		}
		if err := json.Unmarshal([]byte(body), &item); err != nil {
			return page, err
		}
		item.Revision = revision
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	if err := rows.Close(); err != nil {
		return page, err
	}
	for i := range page.Items {
		page.Items[i].Receipt, err = commentReceipt(ctx, repo.db, pair, page.Items[i].ID)
		if err != nil {
			return page, err
		}
	}
	return page, nil
}

// historyTargets 返回仍有可见批注的全部关联目标身份。
func (repo repository) historyTargets(ctx context.Context, sourceID string) ([]string, error) {
	rows, err := repo.db.QueryContext(ctx, `SELECT DISTINCT target_id FROM worktree_review_comments
		WHERE workspace_id=? AND del_flag='0' ORDER BY target_id`, sourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]string, 0)
	for rows.Next() {
		var target string
		if err := rows.Scan(&target); err != nil {
			return nil, err
		}
		result = append(result, target)
	}
	return result, rows.Err()
}

// botReplyRecipient 是已保存 Bot 回复的归属和可见名称。
type botReplyRecipient struct {
	// owner 是原会话所属的 Bot 类型。
	owner bot.Kind
	// name 是原 Bot 的显示名称。
	name string
	// member 是原回复者的 Bot ID。
	member string
	// memberName 是仍可见的回复者名称，空值表示不可用。
	memberName string
}

// agentRecipient 查找同一目录中未归档的 Agent 对话。
func (repo repository) agentRecipient(ctx context.Context, workspaceID, id string) (string, error) {
	var name string
	err := repo.db.QueryRowContext(ctx, `SELECT title FROM agent_sessions WHERE id=? AND workspace_id=? AND kind=? AND archived_at=0 AND del_flag='0'`,
		id, workspaceID, conversation.AgentSessionChat).Scan(&name)
	return name, mapRecipientError(err)
}

// botRecipient 读取同一工作树中原回复的归属，不读取历史正文。
func (repo repository) botRecipient(ctx context.Context, workspaceID string, target Recipient) (botReplyRecipient, error) {
	var reply botReplyRecipient
	err := repo.db.QueryRowContext(ctx, `SELECT b.kind,b.name,r.responder_id,coalesce(m.name,'')
        FROM bot_chat_replies r JOIN bot_chat_turns t ON t.id=r.turn_id
        JOIN bot_conversations c ON c.id=t.conversation_id JOIN bots b ON b.id=c.bot_id
        LEFT JOIN bots m ON m.id=r.responder_id AND m.del_flag='0'
        WHERE r.id=? AND t.worktree_id=? AND c.id=? AND b.id=?
        AND r.del_flag='0' AND t.del_flag='0' AND c.del_flag='0' AND b.del_flag='0'`,
		target.ReplyID, workspaceID, target.ConversationID, target.ID).Scan(&reply.owner, &reply.name, &reply.member, &reply.memberName)
	return reply, mapRecipientError(err)
}

// groupHasMember 查询原回复者当前是否还在该群聊中。
func (repo repository) groupHasMember(ctx context.Context, id, member string) (bool, error) {
	var allowed bool
	err := repo.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM bots b,json_each(b.members) j WHERE b.id=? AND j.value=?)`, id, member).Scan(&allowed)
	return allowed, err
}

// terminalRecipient 读取与本工作区及连接匹配的终端归档。
func (repo repository) terminalRecipient(ctx context.Context, workspaceID string, target Recipient) (string, error) {
	var name string
	err := repo.db.QueryRowContext(ctx, `SELECT title FROM agent_sessions WHERE id=? AND workspace_id=? AND kind=?
        AND del_flag='0' AND coalesce(nullif(ai_connection_id,''),provider)=?`,
		target.ArchiveID, workspaceID, conversation.AgentSessionTerminal, target.Connection).Scan(&name)
	return name, mapRecipientError(err)
}

// mapRecipientError 将查无记录转换为业务错误，保留真实存储失败。
func mapRecipientError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return errRecipientUnavailable
	}
	return err
}
