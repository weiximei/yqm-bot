package compaction

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/internal/persistence"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// repository 在 SQLite 中读取公开历史，用于生成摘要。
type repository struct {
	// db 属于启动该服务的本地工作台。
	db *sql.DB
}

// ReadSnapshot 读取截止位置之前最新的同会话摘要，缺失时返回空快照。
func ReadSnapshot(ctx context.Context, db storage.RowQuerier, conversationID string, before int64) (Snapshot, error) {
	var snapshot Snapshot
	var payload string
	err := db.QueryRowContext(ctx, `SELECT through_sequence,substr(excerpts,1,?) FROM bot_context_snapshots
		WHERE conversation_id=? AND through_sequence<? AND del_flag='0' ORDER BY through_sequence DESC LIMIT 1`,
		contextSnapshotMaxJSON+1, conversationID, before).Scan(&snapshot.Through, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, nil
	}
	if err != nil {
		return Snapshot{}, err
	}
	if len(payload) > contextSnapshotMaxJSON || json.Unmarshal([]byte(payload), &snapshot.Excerpts) != nil || len(snapshot.Excerpts) > contextExcerptLimit {
		return Snapshot{}, ErrInvalidSnapshot
	}
	var last int64
	for _, item := range snapshot.Excerpts {
		if item.ID == "" || item.Sequence <= last || item.Sequence > snapshot.Through || item.Body == "" ||
			len(item.Body) > contextExcerptBytes || (item.Role != bot.MessageUser && item.Role != bot.MessageAssistant) {
			return Snapshot{}, ErrInvalidSnapshot
		}
		last = item.Sequence
	}
	return snapshot, nil
}

// contextWindow 读取该已结算轮次以前有限条公开消息的实际正文体量，供服务判断何时压缩。
func (repo repository) contextWindow(ctx context.Context, job contextJob, after int64) ([]contextPosition, error) {
	rows, err := repo.db.QueryContext(ctx, `SELECT m.sequence,length(CAST(substr(m.body,1,8000) AS BLOB))
		+length(CAST(coalesce(r.native_inputs,'[]') AS BLOB))-2 `+persistence.PublicContextHistory+`
		AND m.sequence>? AND m.sequence<=(SELECT max(reply.sequence) FROM bot_chat_replies r
		JOIN bot_messages reply ON reply.id=r.id AND reply.conversation_id=? WHERE r.turn_id=?)
		AND NOT EXISTS(SELECT 1 FROM bot_chat_turns t WHERE t.conversation_id=m.conversation_id AND t.state=?)
		ORDER BY m.sequence DESC LIMIT ?`, job.conversation, bot.MessageUser, bot.MessageAssistant, conversation.TurnCompleted, conversation.TurnCompleted,
		after, job.conversation, job.turn, conversation.TurnRunning, HistoryLimit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	positions := make([]contextPosition, 0, HistoryLimit+1)
	for rows.Next() {
		var item contextPosition
		if err := rows.Scan(&item.sequence, &item.bytes); err != nil {
			return nil, err
		}
		positions = append(positions, item)
	}
	return positions, rows.Err()
}

// contextCandidates 按顺序读取单批可处理的旧正文，文本范围与普通历史一致。
func (repo repository) contextCandidates(ctx context.Context, conversationID string, after, through int64) ([]Excerpt, error) {
	rows, err := repo.db.QueryContext(ctx, `SELECT m.id,m.sequence,m.role,substr(m.speaker,1,80),substr(m.body,1,8000) `+persistence.PublicContextHistory+`
		AND m.sequence>? AND m.sequence<=? ORDER BY m.sequence LIMIT ?`, conversationID,
		bot.MessageUser, bot.MessageAssistant, conversation.TurnCompleted, conversation.TurnCompleted, after, through, contextBatchLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Excerpt, 0, contextBatchLimit)
	for rows.Next() {
		var item Excerpt
		if err := rows.Scan(&item.ID, &item.Sequence, &item.Role, &item.Speaker, &item.Body); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// SaveSnapshot 原子保存一个覆盖位置，并修剪该会话更早的可再生摘要。
func SaveSnapshot(ctx context.Context, db *sql.DB, conversationID string, snapshot Snapshot) error {
	payload, err := json.Marshal(snapshot.Excerpts)
	if err != nil {
		return fmt.Errorf("编码 Bot 上下文摘要: %w", err)
	}
	id := conversationID + ":context:" + strconv.FormatInt(snapshot.Through, 10)
	now := time.Now().UnixMilli()
	return storage.Write(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO bot_context_snapshots(id,conversation_id,through_sequence,excerpts,create_time,update_time)
			SELECT ?,?,?,?,?,? FROM bot_conversations c JOIN bots b ON b.id=c.bot_id AND b.del_flag='0'
			WHERE c.id=? AND c.del_flag='0' ON CONFLICT(conversation_id,through_sequence)
			DO UPDATE SET excerpts=excluded.excerpts,update_time=excluded.update_time`,
			id, conversationID, snapshot.Through, string(payload), now, now, conversationID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM bot_context_snapshots WHERE conversation_id=? AND through_sequence<(
			SELECT through_sequence FROM bot_context_snapshots WHERE conversation_id=? ORDER BY through_sequence DESC LIMIT 1 OFFSET ?)`,
			conversationID, conversationID, contextSnapshotLimit-1)
		return err
	})
}
