package mainbot

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// legacyPhase 将新增阶段映射到旧客户端可识别的状态集合。
func legacyPhase(p task.Phase) Phase {
	switch p {
	case task.Accepted, task.Queued:
		return Queued
	case task.Paused, task.Pausing, task.Waiting:
		return Waiting
	case task.Cancelled:
		return Interrupted
	case task.Failed:
		return Failed
	case task.Succeeded:
		return Succeeded
	case task.Unknown:
		return Unknown
	default:
		return Running
	}
}

// Project 把已持久任务映射到 v1 原始快照，与任务共用事务，供旧历史和规划使用。
func Project(ctx context.Context, tx *sql.Tx, r task.Record) error {
	t := Turn{ID: r.ID, At: r.At, Text: r.Request.Text, Phase: legacyPhase(r.Phase), Reply: r.Summary}
	for _, s := range r.Steps {
		step := Step{ID: s.ID, Text: s.Text, Phase: legacyPhase(s.Phase), TargetID: s.TargetID, TargetName: s.TargetName, ConversationID: s.ConversationID, Result: s.Result, Note: s.Note}
		for _, a := range s.Approvals {
			step.Approvals = append(step.Approvals, Approval(a))
		}
		t.Steps = append(t.Steps, step)
	}
	data, err := json.Marshal(storedTurn{Turn: t, Model: r.Request.Model})
	if err != nil {
		return err
	}
	var target task.Target
	if r.Request.Target != nil {
		target = *r.Request.Target
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO main_bot_turns(id,body,target_id,conversation_id,new_conversation,snapshot,phase,create_time,update_time)
 VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET snapshot=excluded.snapshot,phase=excluded.phase,update_time=excluded.update_time`, r.ID, r.Request.Text, target.Owner, target.Conversation, target.New, string(data), t.Phase, r.At, time.Now().UnixMilli())
	if err == nil && r.Version == 1 && r.Request.Target == nil && len(r.Request.Files) == 0 && r.Live() {
		return memory.RegisterSource(ctx, tx, memory.Target{Main: true, Turn: r.ID}, r.Request.Text, r.At)
	}
	return err
}

// Legacy 返回尚未建立任务投影的旧记录，按原序号一次读取一页。
func (r Repository) Legacy(ctx context.Context) ([]task.Record, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT m.id,m.body,m.target_id,m.conversation_id,m.new_conversation,m.snapshot,m.phase,m.create_time FROM main_bot_turns m LEFT JOIN tasks t ON t.id=m.id WHERE t.id IS NULL ORDER BY m.rowid LIMIT 30`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []task.Record
	for rows.Next() {
		var rec task.Record
		var raw []byte
		var phase Phase
		target := task.Target{Kind: task.Bot}
		if err := rows.Scan(&rec.ID, &rec.Request.Text, &target.Owner, &target.Conversation, &target.New, &raw, &phase, &rec.At); err != nil {
			return nil, err
		}
		var old storedTurn
		if err := json.Unmarshal(raw, &old); err != nil {
			return nil, err
		}
		rec.RunID, rec.Request.ID, rec.Request.Model, rec.Summary, rec.Revision = rec.ID, rec.ID, old.Model, old.Reply, 1
		if target.Owner != "" {
			rec.Request.Target = &target
		}
		rec.Phase = restored(phase)
		for i, step := range old.Steps {
			s := task.Step{ID: step.ID, NodeID: fmt.Sprintf("step%d", i), Kind: task.Bot, TargetID: step.TargetID, TargetName: step.TargetName, ConversationID: step.ConversationID, Text: step.Text, Note: step.Note, Result: step.Result, Phase: restored(step.Phase)}
			if i > 0 {
				s.After = []string{rec.Steps[i-1].NodeID}
			}
			for _, a := range step.Approvals {
				s.Approvals = append(s.Approvals, task.Approval(a))
			}
			rec.Steps = append(rec.Steps, s)
		}
		records = append(records, rec)
	}
	return records, rows.Err()
}

// restored 禁止无检查点的旧轮次自动重新执行。
func restored(p Phase) task.Phase {
	switch p {
	case Succeeded:
		return task.Succeeded
	case Failed:
		return task.Failed
	case Interrupted:
		return task.Cancelled
	}
	return task.Unknown
}
