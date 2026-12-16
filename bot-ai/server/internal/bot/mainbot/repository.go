package mainbot

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// profileID 是独立于名称的本机单例 UUID。
const profileID = "cddd0711-1489-411a-8323-a18445006117"

// defaultProfileName 是新工作台首次建立主对话时使用的显示名称。
const defaultProfileName = "Bot"

// Repository 管理主对话快照，不持有运行上下文。
type Repository struct {
	// db 是当前本机工作台的业务数据库。
	db *sql.DB
}

// NewRepository 使用当前本机 SQLite 建立主对话读写边界。
//
//	repository := mainbot.NewRepository(db)
func NewRepository(db *sql.DB) Repository { return Repository{db: db} }

// initialize 建立默认名称。未启动的记录视为中断，可能已执行的记录等待核对。
func (r Repository) initialize(ctx context.Context) error {
	now := time.Now().UnixMilli()
	_, err := r.db.ExecContext(ctx, `INSERT INTO main_bot_profiles(id,display_name,create_time,update_time) VALUES(?,?,?,?) ON CONFLICT(id) DO NOTHING`, profileID, defaultProfileName, now, now)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `UPDATE main_bot_turns SET phase=CASE WHEN phase=? THEN ? ELSE ? END,update_time=? WHERE phase IN (?,?,?) AND NOT EXISTS(SELECT 1 FROM tasks WHERE tasks.id=main_bot_turns.id)`, Queued, Interrupted, Unknown, now, Queued, Running, Waiting)
	return err
}

// profile 读取稳定身份及用户当前名称。
func (r Repository) profile(ctx context.Context) (Profile, error) {
	var profile Profile
	err := r.db.QueryRowContext(ctx, "SELECT id,display_name,revision FROM main_bot_profiles WHERE id=?", profileID).
		Scan(&profile.ID, &profile.Name, &profile.Revision)
	return profile, err
}

// rename 用名称修订阻止多个窗口覆盖较新的编辑。
func (r Repository) rename(ctx context.Context, name string, revision int) error {
	result, err := r.db.ExecContext(ctx, `UPDATE main_bot_profiles SET display_name=?,revision=CAST(revision AS INTEGER)+1,update_time=? WHERE id=? AND revision=?`,
		name, time.Now().UnixMilli(), profileID, revision)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrConflict
	}
	return err
}

// storedTurn 在公开轮次快照旁保留选中的模型，用于跨重启请求去重。
type storedTurn struct {
	Turn
	// Model 是首次受理的本轮模型选择，旧快照省略。
	Model *ModelSelection `json:"modelSelection,omitempty"`
}

// accept 先持久化一次用户提交，重复身份须保持目标、正文及模型选择一致。
func (r Repository) accept(ctx context.Context, input Input) (bool, error) {
	snapshot, err := json.Marshal(storedTurn{Model: input.Model})
	if err != nil {
		return false, err
	}
	now := time.Now().UnixMilli()
	result, err := r.db.ExecContext(ctx, `INSERT INTO main_bot_turns(id,body,target_id,conversation_id,new_conversation,snapshot,phase,create_time,update_time)
		VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, input.ID, input.Text, input.TargetID, input.ConversationID, input.NewConversation, string(snapshot), Queued, now, now)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	if err != nil || count != 0 {
		return count != 0, err
	}
	var prior Input
	if err := r.db.QueryRowContext(ctx, "SELECT body,target_id,conversation_id,new_conversation,snapshot FROM main_bot_turns WHERE id=?", input.ID).
		Scan(&prior.Text, &prior.TargetID, &prior.ConversationID, &prior.NewConversation, &snapshot); err != nil {
		return false, err
	}
	var saved storedTurn
	if err := json.Unmarshal(snapshot, &saved); err != nil {
		return false, err
	}
	modelChanged := (input.Model == nil) != (saved.Model == nil) ||
		(input.Model != nil && *input.Model != *saved.Model)
	if input.Text != prior.Text || input.TargetID != prior.TargetID || input.ConversationID != prior.ConversationID || input.NewConversation != prior.NewConversation || modelChanged {
		return false, ErrConflict
	}
	return false, nil
}

// save 将同一执行者的公开任务状态和摘要原子替换。
func (r Repository) save(ctx context.Context, turn Turn) error {
	data, err := json.Marshal(storedTurn{Turn: turn, Model: turn.model})
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, "UPDATE main_bot_turns SET phase=?,snapshot=?,update_time=? WHERE id=?",
		turn.Phase, string(data), time.Now().UnixMilli(), turn.ID)
	return err
}

// turns 按持久行顺序读回最近对话，快照与真实终态分别取值。
func (r Repository) turns(ctx context.Context, before int64) ([]Turn, int64, error) {
	if before <= 0 {
		before = 1<<63 - 1
	}
	rows, err := r.db.QueryContext(ctx, `SELECT rowid,id,body,create_time,phase,snapshot FROM main_bot_turns
		WHERE rowid<? ORDER BY rowid DESC LIMIT 31`, before)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	turns := make([]Turn, 0, 30)
	var cursor int64
	for rows.Next() {
		var sequence int64
		var id, body, snapshot string
		var at int64
		var phase Phase
		if err := rows.Scan(&sequence, &id, &body, &at, &phase, &snapshot); err != nil {
			return nil, 0, err
		}
		if len(turns) == 30 {
			return turns, cursor, nil
		}
		var turn Turn
		if err := json.Unmarshal([]byte(snapshot), &turn); err != nil {
			return nil, 0, err
		}
		turn.ID, turn.Text, turn.At, turn.Phase = id, body, at, phase
		turn.Reply = HistoricalReply(turn.Reply)
		for index := range turn.Steps {
			step := &turn.Steps[index]
			if (phase == Unknown || phase == Interrupted) && (step.Phase == Running || step.Phase == Queued || step.Phase == Waiting) {
				step.Phase = phase
			}
		}
		if phase == Unknown {
			turn.Reply = "上次服务退出时任务尚未确认结算。请先核对原对话已保存的结果。"
		}
		turns, cursor = append(turns, turn), sequence
	}
	return turns, 0, rows.Err()
}
