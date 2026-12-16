package dialogue

import (
	"context"
	"encoding/json"
	"strconv"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/graph"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workflow/journal"
)

// Plan 将冻结的计划与可恢复的输入一同保存。
func (w *Writer) Plan(r task.Record, spec graph.Spec) error {
	// 先核验实际会启动的图，再与输入修订原子提交。
	if _, err := graph.Compile(spec, map[string]graph.Ports{"dispatch@1": {Out: map[string]string{"result": "textRef"}}}); err != nil {
		return err
	}
	data, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	key := r.RunID + ":" + strconv.Itoa(r.Revision)
	_, err = w.tx.ExecContext(w.ctx, `INSERT INTO workflow_plans(id,run_id,number,payload,create_time,update_time) VALUES(?,?,?,?,?,?)`, key, r.RunID, r.Revision, string(data), w.now, w.now)
	if err != nil {
		return err
	}
	for _, step := range r.Steps {
		phase := graph.Pending
		switch step.Phase {
		case task.Succeeded:
			phase = graph.Succeeded
		case task.Failed:
			phase = graph.Failed
		case task.Cancelled:
			phase = graph.Cancelled
		case task.Running:
			phase = graph.Running
		}
		raw, err := json.Marshal(step)
		if err != nil {
			return err
		}
		if _, err = w.tx.ExecContext(w.ctx, `INSERT INTO workflow_nodes(id,run_id,phase,payload,create_time,update_time) VALUES(?,?,?,?,?,?)`, key+":"+step.NodeID, r.RunID, phase, string(raw), w.now, w.now); err != nil {
			return err
		}
	}
	return journal.Append(w.ctx, w.tx, "run:"+r.RunID, journal.Plan, r.Revision)
}

// Node 原子更新活动节点、尝试与内部事实，操作键沿用目标轮次身份。
func (w *Writer) Node(r task.Record, step task.Step, phase graph.Phase) error {
	key := r.RunID + ":" + strconv.Itoa(r.Revision) + ":" + step.NodeID
	data, err := json.Marshal(step)
	if err != nil {
		return err
	}
	_, err = w.tx.ExecContext(w.ctx, `INSERT INTO workflow_nodes(id,run_id,phase,payload,create_time,update_time) VALUES(?,?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET phase=excluded.phase,payload=excluded.payload,update_time=excluded.update_time`, key, r.RunID, phase, string(data), w.now, w.now)
	if err != nil {
		return err
	}
	if phase == graph.Blocked || phase == graph.Cancelled && step.Unclaimed {
		return journal.Append(w.ctx, w.tx, "run:"+r.RunID, journal.Settled, step.NodeID)
	}
	if phase == graph.Running {
		var count int
		if err := w.tx.QueryRowContext(w.ctx, "SELECT count(*) FROM workflow_attempts WHERE run_id=? AND id<>?", r.RunID, r.RunID+":"+step.ID).Scan(&count); err != nil {
			return err
		}
		if count >= 256 {
			return task.ErrConflict
		}
	}
	_, err = w.tx.ExecContext(w.ctx, `INSERT INTO workflow_attempts(id,run_id,node_id,phase,payload,create_time,update_time) VALUES(?,?,?,?,?,?,?)
 ON CONFLICT(id) DO UPDATE SET phase=excluded.phase,payload=excluded.payload,update_time=excluded.update_time`, r.RunID+":"+step.ID, r.RunID, key, phase, string(data), w.now, w.now)
	if err != nil {
		return err
	}
	kind := journal.Settled
	if phase == graph.Running {
		kind = journal.Started
	}
	if phase == graph.Waiting {
		kind = journal.Waiting
	}
	return journal.Append(w.ctx, w.tx, "run:"+r.RunID, kind, step.NodeID)
}

// bindingID 将管理权限定在实际的执行域、会话主体和轮次。
func bindingID(step task.Step) string {
	return string(step.Kind) + ":" + step.TargetID + ":" + step.ID
}

// Bound 只供接管列表过滤，提交时仍须用 Bind 竞争唯一归属。
func (r Repository) Bound(ctx context.Context, step task.Step) (bool, error) {
	var bound bool
	err := r.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM task_bindings WHERE id=?)", bindingID(step)).Scan(&bound)
	return bound, err
}

// Bind 串行竞争原轮次管理权，避免接管导致重复执行。
func (w *Writer) Bind(r task.Record, step task.Step) error {
	key := bindingID(step)
	result, err := w.tx.ExecContext(w.ctx, `INSERT INTO task_bindings(id,task_id,run_id,payload,create_time,update_time) VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, key, r.ID, r.RunID, step.ID, w.now, w.now)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return task.ErrConflict
	}
	return err
}

// Question 开启或关闭一次性问题，并将等待标识同步到公开流。
func (w *Writer) Question(r task.Record, step task.Step, open bool) error {
	key := r.RunID + ":" + step.ID + ":" + step.Question
	kind := journal.Opened
	var err error
	if open {
		_, err = w.tx.ExecContext(w.ctx, `INSERT INTO workflow_waits(id,run_id,payload,create_time,update_time) VALUES(?,?,?,?,?)`, key, r.RunID, step.Question, w.now, w.now)
	} else {
		kind = journal.Closed
		_, err = w.tx.ExecContext(w.ctx, "UPDATE workflow_waits SET del_flag='1',update_time=? WHERE id=?", w.now, key)
	}
	if err != nil {
		return err
	}
	return journal.Append(w.ctx, w.tx, r.Scope, kind, map[string]string{"taskId": r.ID, "attemptId": step.ID, "questionId": step.Question})
}

// Claim 在向原生控制器提交前竞争唯一答复权。
func (w *Writer) Claim(r task.Record, step task.Step) error {
	result, err := w.tx.ExecContext(w.ctx, `INSERT INTO task_receipts(id,task_id,payload,create_time,update_time) VALUES(?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, step.ID+":"+step.Question, r.ID, step.Question, w.now, w.now)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if n == 0 {
		return task.ErrConflict
	}
	return err
}

// Delivery 将指令确认与用户可见的事实放在同一事务，首次受理回执保持不变。
func (w *Writer) Delivery(v task.Record, id string, delivery task.Delivery) error {
	out := Result{ID: id, Scope: v.Scope, Delivery: delivery}
	raw, err := json.Marshal(out.Delivery)
	if err != nil {
		return err
	}
	if _, err = w.tx.ExecContext(w.ctx, `UPDATE task_commands SET payload=json_set(payload,'$.delivery',json(?)),update_time=? WHERE task_id=? AND id=?`, string(raw), w.now, v.ID, id); err != nil {
		return err
	}
	return journal.Append(w.ctx, w.tx, v.Scope, journal.Action, out)
}

// RejectAnswer 只在原生控制器明确拒绝输入且同一问题仍待答时释放本次消费权。
// 未确认、已投递及因停止关闭的问题不通过本入口重试。
func (w *Writer) RejectAnswer(r task.Record, step task.Step) error {
	stored, err := w.Task(r.ID)
	if err != nil {
		return err
	}
	if stored.RunID != r.RunID || stored.StopIntent || !stored.Live() {
		return nil
	}
	for _, item := range stored.Steps {
		if item.ID == step.ID && item.Question == step.Question && item.Phase == task.Waiting {
			_, err = w.tx.ExecContext(w.ctx, "DELETE FROM task_receipts WHERE id=? AND task_id=?", step.ID+":"+step.Question, r.ID)
			return err
		}
	}
	return nil
}
