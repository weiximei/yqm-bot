package dialogue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/feedback"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// FeedbackSource 是已发布文案的来源，作废时为空。
type FeedbackSource string

const (
	// Local 使用服务端模板。
	Local FeedbackSource = "local"
	// Generated 使用校验后的候选。
	Generated FeedbackSource = "model"
)

// Notice 是等待发布的事实快照，不包含用户原文或执行上下文。
type Notice struct {
	// Message 保留稳定身份与本地备用文案，不预占序号。
	Message Message
	// Run 是受理时的工作流运行。
	Run string
	// Plan 为有效计划版本。
	Plan int
	// Revision 在阶段合并时递增。
	Revision int
	// Deadline 为绝对截止时间。
	Deadline time.Time
	// Facts 为允许表达的受控事实。
	Facts feedback.Facts
	// Model 为发言连接的选择快照。
	Model aiprofile.Frozen
	// State 为数据库内当前状态。
	State conversation.FeedbackState
	// Session 为计量使用的会话 ID。
	Session string
	// Agent 区分 Agent 与 Bot 来源。
	Agent bool
}

// Reader 仅允许其他领域在本事务内核对设置，不暴露写入能力。
func (w *Writer) Reader() storage.RowQuerier { return w.tx }

// Discard 由停止、问题、正文、终态以及计划变更在同一个写事务内撤销待发消息。
func (w *Writer) Discard(id string) error {
	_, err := w.tx.ExecContext(w.ctx, `UPDATE dialogue_feedback SET phase=?,payload='',reason=?,update_time=? WHERE task_id=? AND phase IN (?,?)`, conversation.FeedbackDiscarded, feedback.Superseded, w.now, id, conversation.FeedbackPending, conversation.FeedbackRunning)
	return err
}

// Register 记录可直接发布的模板或待发事实，同一任务只能存在一条未结反馈。
func (w *Writer) Register(n Notice, reason feedback.Outcome, out *Result) (*conversation.PendingFeedback, error) {
	n.Revision = 1
	if n.Facts.Purpose == feedback.MilestonePurpose {
		// 阶段先于回执时只保留更新的事实。若已有调用，合并后直接落本地文案。

		var existing bool
		if err := w.tx.QueryRowContext(w.ctx, "SELECT EXISTS(SELECT 1 FROM dialogue_feedback WHERE id=?)", n.Message.ID).Scan(&existing); err != nil || existing {
			return nil, err
		}
		var phase conversation.FeedbackState
		var payload []byte
		err := w.tx.QueryRowContext(w.ctx, `SELECT phase,payload FROM dialogue_feedback WHERE task_id=? AND phase IN (?,?)`, n.Message.TaskID, conversation.FeedbackPending, conversation.FeedbackRunning).Scan(&phase, &payload)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			var previous Notice
			if err = json.Unmarshal(payload, &previous); err != nil {
				return nil, err
			}
			if err = w.Discard(n.Message.TaskID); err != nil {
				return nil, err
			}
			n.Revision += previous.Revision
			// 只合并同一计划尚未发布的相邻阶段，不重报此前已展示的成果。
			if previous.Facts.Purpose == feedback.MilestonePurpose && previous.Plan == n.Plan && previous.Run == n.Run {
				n.Facts.Stage = previous.Facts.Stage + "、" + n.Facts.Stage
				n.Message.Text = fmt.Sprintf("%s 已完成，结果已保存。还有 %d 项待处理。", n.Facts.Stage, n.Facts.Left)
			}
			if phase == conversation.FeedbackRunning {
				reason = feedback.Merged
			}
		}
	}
	state := conversation.FeedbackPending
	var payload, source string
	if reason == "" {
		data, err := json.Marshal(n)
		if err != nil {
			return nil, err
		}
		payload = string(data)
	} else {
		state = conversation.FeedbackPublished
		source = string(Local)
	}
	_, err := w.tx.ExecContext(w.ctx, `INSERT INTO dialogue_feedback(id,scope,task_id,run_id,purpose,phase,deadline,payload,source,reason,revision,create_time,update_time)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, n.Message.ID, n.Message.Scope, n.Message.TaskID, n.Run, n.Facts.Purpose, state, n.Deadline.UnixMilli(), payload, source, reason, n.Revision, w.now, w.now)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return nil, w.Add(n.Message, out)
	}
	pending := &conversation.PendingFeedback{Scope: n.Message.Scope, ID: n.Message.ID, Deadline: n.Deadline.UnixMilli(), State: state}
	err = w.tx.QueryRowContext(w.ctx, "SELECT coalesce(max(sequence),0) FROM workflow_cursors WHERE id=?", pending.Scope).Scan(&pending.Cursor)
	return pending, err
}

// Notices 按截止点读取至多 64 条未结记录。
func (r Repository) Notices(ctx context.Context) ([]Notice, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT payload,phase FROM dialogue_feedback WHERE phase IN (?,?) ORDER BY deadline LIMIT 64", conversation.FeedbackPending, conversation.FeedbackRunning)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Notice
	for rows.Next() {
		var data []byte
		var n Notice
		var phase conversation.FeedbackState
		if err = rows.Scan(&data, &phase); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &n); err != nil {
			return nil, err
		}
		n.State = phase
		items = append(items, n)
	}
	return items, rows.Err()
}

// BeginCall 条件领取并保存唯一调用身份，崩溃留下 unknown，恢复时不重发。
func (w *Writer) BeginCall(n Notice, id string) (bool, error) {
	if !time.Now().Before(n.Deadline) {
		return false, nil
	}
	change, err := w.tx.ExecContext(w.ctx, "UPDATE dialogue_feedback SET phase=?,update_time=? WHERE id=? AND phase=? AND revision=?", conversation.FeedbackRunning, w.now, n.Message.ID, conversation.FeedbackPending, n.Revision)
	if err != nil {
		return false, err
	}
	rows, err := change.RowsAffected()
	if err != nil || rows == 0 {
		return false, err
	}
	_, err = w.tx.ExecContext(w.ctx, `INSERT INTO feedback_model_calls(id,feedback_id,connection_key,provider,model_id,session_id,agent,purpose,started_at,outcome,duration_ms,create_time,update_time)
 VALUES(?,?,?,?,?,?,?,?,?,?,0,?,?)`, id, n.Message.ID, n.Model.Target.Key(), n.Model.Target.Provider, n.Model.View.Effective, n.Session, n.Agent, n.Facts.Purpose, w.now, feedback.Unknown, w.now, w.now)
	return err == nil, err
}

// Publish 在版本与作用域核对后竞争唯一发布权，过期判定使用写事务内当前时钟。
func (w *Writer) Publish(n Notice, text string, reason feedback.Outcome, now time.Time) error {
	m := n.Message
	r, err := w.Task(m.TaskID)
	if err != nil {
		return err
	}
	prefs, err := w.Preferences(m.Scope)
	if err != nil {
		return err
	}
	// 生产调用在写锁内完成读取后取时，测试可以注入固定判定时间。
	if now.IsZero() {
		now = time.Now()
	}
	valid := r.Scope == m.Scope && r.RunID == n.Run && r.Revision == n.Plan && r.Live() && !r.StopIntent && m.ReplyTo == r.ID && r.Phase != task.Waiting
	if n.Facts.Purpose == feedback.MilestonePurpose {
		valid = valid && validMilestone(r, n, prefs, now)
	} else if prefs != n.Facts.Preferences {
		m.Text = prefs.Acknowledge(r.Request.Text, n.Facts.Document)
		valid = valid && m.Text != ""
	}
	if reason == feedback.Recovered && !now.Before(n.Deadline) {
		reason = feedback.Expired
	}
	if prefs != n.Facts.Preferences && reason != feedback.Expired {
		text = ""
		reason = feedback.Changed
	}
	state, source := conversation.FeedbackPublished, Local
	switch {
	case !valid || reason == feedback.Expired:
		state, source, reason = conversation.FeedbackDiscarded, "", feedback.Expired
	case text != "" && reason == feedback.Success && now.Before(n.Deadline):
		source = Generated
		m.Text = text
	case text != "":
		reason = feedback.Timeout
	}
	result, err := w.tx.ExecContext(w.ctx, `UPDATE dialogue_feedback SET phase=?,payload='',reason=?,source=?,update_time=?
 WHERE id=? AND scope=? AND run_id=? AND revision=? AND phase IN (?,?)`, state, reason, source, now.UnixMilli(), m.ID, m.Scope, n.Run, n.Revision, conversation.FeedbackPending, conversation.FeedbackRunning)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 || state == conversation.FeedbackDiscarded {
		return err
	}
	if m.Kind == Finding {
		// 频控时间只随真实的消息发布，不改变任务版本或生成业务事件。
		r.LastFeedback = now.UnixMilli()
		raw, err := json.Marshal(r)
		if err != nil {
			return err
		}
		if _, err = w.tx.ExecContext(w.ctx, "UPDATE tasks SET payload=? WHERE id=?", string(raw), r.ID); err != nil {
			return err
		}
	}
	return w.Add(m, nil)
}

// validMilestone 核验发言时的阶段来源和剩余计数，避免展示已经失效的待办数量。
func validMilestone(r task.Record, n Notice, prefs persona.Preferences, now time.Time) bool {
	left := 0
	for _, s := range r.Steps {
		if s.Phase == task.Queued || s.Phase == task.Running || s.Phase == task.Waiting {
			left++
		}
	}
	if left != n.Facts.Left {
		return false
	}
	for _, s := range r.Steps {
		if s.ID+":finding" == n.Message.ID {
			return feedback.Milestone(r, prefs, s, now.UnixMilli()) != ""
		}
	}
	return false
}

// RecordCall 只结算一次调用，迟到计量不改变消息。仅同代次真实失败影响暂停策略。
func (w *Writer) RecordCall(r feedback.Receipt, v aiprofile.Frozen, current bool) error {
	in, out, cached := storage.TokenValues(r.Usage)
	changed, err := w.tx.ExecContext(w.ctx, `UPDATE feedback_model_calls SET outcome=?,duration_ms=?,candidate_at=?,cleanup_ms=?,input_tokens=?,output_tokens=?,cached_tokens=?,cost_micro_usd=?,update_time=? WHERE id=? AND outcome=?`, r.Outcome, r.Duration, r.Candidate, r.Cleanup, in, out, cached, r.Usage.CostMicroUSD(), w.now, r.ID, feedback.Unknown)
	if err != nil || !current || r.Outcome == feedback.Cancelled {
		return err
	}
	count, err := changed.RowsAffected()
	if err != nil || count == 0 {
		return err
	}
	if r.Outcome == feedback.Success {
		_, err = w.tx.ExecContext(w.ctx, "DELETE FROM feedback_model_health WHERE id=?", v.HealthKey())
		return err
	}
	retry := 0
	if r.Outcome == feedback.Denied {
		retry = -1
	}
	_, err = w.tx.ExecContext(w.ctx, `INSERT INTO feedback_model_health(id,connection_key,failures,retry_at,create_time,update_time) VALUES(?,?,1,?,?,?)
 ON CONFLICT(id) DO UPDATE SET failures=failures+1,retry_at=CASE WHEN excluded.retry_at<0 THEN -1 WHEN failures>=2 THEN ? ELSE 0 END,update_time=excluded.update_time`, v.HealthKey(), v.Target.Key(), retry, w.now, w.now, w.now+(5*time.Minute).Milliseconds())
	return err
}
