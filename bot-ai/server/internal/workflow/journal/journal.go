// Package journal 保存与业务变更同事务提交的事件，游标按流递增。
//
// events, reset, err := journal.Read(ctx, db, scope, after)
package journal

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Kind 为事件的固定协议名称。
type Kind string

const (
	// Message 表示公开消息。
	Message Kind = "message.created"
	// Task 表示任务投影更新。
	Task Kind = "task.updated"
	// Action 表示命令回执。
	Action Kind = "action.updated"
	// Opened 表示问题待处理。
	Opened Kind = "question.opened"
	// Closed 表示问题关闭。
	Closed Kind = "question.closed"
	// Preferences 表示偏好改变。
	Preferences Kind = "preferences.updated"
	// Reset 要求重读快照。
	Reset Kind = "snapshot.required"
	// Plan 表示计划提交。
	Plan Kind = "plan.committed"
	// Started 表示领取节点。
	Started Kind = "node.started"
	// Settled 表示节点结算。
	Settled Kind = "node.settled"
	// Finished 表示运行结束。
	Finished Kind = "run.settled"
	// Waiting 表示节点等待。
	Waiting Kind = "node.waiting"
)

// Event 为一帧可续接事件。
type Event struct {
	// ID 为唯一事件标识。
	ID string `json:"eventId"`
	// Cursor 为本流序号。
	Cursor int64 `json:"cursor,string"`
	// Scope 限定可见范围。
	Scope string `json:"conversationId"`
	// Kind 为事件种类。
	Kind Kind `json:"kind"`
	// At 为毫秒时间。
	At int64 `json:"at"`
	// Data 为公开投影或内部事实。
	Data json.RawMessage `json:"data"`
}

// Append 与业务数据共用写事务，写入失败时调用方须回滚。
func Append(ctx context.Context, tx *sql.Tx, scope string, kind Kind, value any) error {
	now := time.Now().UnixMilli()
	var seq int64
	err := tx.QueryRowContext(ctx, `INSERT INTO workflow_cursors(id,sequence,create_time,update_time) VALUES(?,1,?,?)
 ON CONFLICT(id) DO UPDATE SET sequence=sequence+1,update_time=excluded.update_time RETURNING sequence`, scope, now, now).Scan(&seq)
	if err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	event := Event{ID: uuid.NewString(), Cursor: seq, Scope: scope, Kind: kind, At: now, Data: data}
	raw, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO workflow_events(id,scope,sequence,payload,create_time,update_time) VALUES(?,?,?,?,?,?)`, event.ID, scope, seq, string(raw), now, now)
	if err == nil && seq%100 == 0 {
		_, err = tx.ExecContext(ctx, "DELETE FROM workflow_events WHERE scope=? AND (sequence<=? OR create_time<?)", scope, seq-10000, now-(7*24*time.Hour).Milliseconds())
	}
	return err
}

// Read 返回最多一百帧；过期、高于当前游标或存在缺口时要求读取一致快照。
func Read(ctx context.Context, db *sql.DB, scope string, after int64) ([]Event, bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT c.sequence,e.payload FROM workflow_cursors c LEFT JOIN workflow_events e ON e.scope=c.id AND e.sequence>? WHERE c.id=? ORDER BY e.sequence LIMIT 100`, after, scope)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var events []Event
	var high int64
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&high, &raw); err != nil {
			return nil, false, err
		}
		if raw == nil {
			break
		}
		var e Event
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, false, err
		}
		if e.Cursor != after+1 || e.At < time.Now().Add(-7*24*time.Hour).UnixMilli() {
			return nil, true, nil
		}
		after = e.Cursor
		events = append(events, e)
	}
	return events, len(events) == 0 && after != high, rows.Err()
}
