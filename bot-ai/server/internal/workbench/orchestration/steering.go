package orchestration

import (
	"context"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// steered 仅按任务、运行和已投递的指令确认。用户从原会话直接追加时没有对应的主会话命令。
func (s *Service) steered(ctx context.Context, r task.Record, step task.Step, text string) error {
	v, err := s.Repo.Read(ctx, r.ID)
	if err != nil {
		return err
	}
	if v.Pending == nil || strings.TrimSpace(v.Pending.Text) != text {
		return nil
	}
	return s.delivery(ctx, r, step, v.Pending.ID, task.Confirmed)
}

// delivery 对同一指令只写一次最终投递状态。
func (s *Service) delivery(ctx context.Context, r task.Record, step task.Step, id string, d task.Delivery) error {
	return s.update(ctx, r.ID, r.RunID, func(w *dialogue.Writer, v *task.Record) error {
		if v.Pending == nil || v.Pending.ID != id || len(v.Steps) != 1 || v.Steps[0].ID != step.ID {
			return task.ErrConflict
		}
		return recordDelivery(w, v, d)
	})
}

// closePending 对重启或结束时尚未确认的指令保持未知，禁止重复投递。
func closePending(w *dialogue.Writer, v *task.Record) error {
	if v.Pending == nil {
		return nil
	}
	return recordDelivery(w, v, task.Uncertain)
}

// recordDelivery 把确认说明发回追加消息，不进入下一轮规划上下文。
func recordDelivery(w *dialogue.Writer, v *task.Record, d task.Delivery) error {
	id := v.Pending.ID
	v.Pending = nil
	text := "补充要求是否送达还没有确认，请在原对话核对。"
	if d == task.Rejected {
		text = "当前执行没有接收这条补充要求，请在原对话核对。"
	}
	if d == task.Confirmed {
		text = "补充要求已交给当前执行。"
		if v.Steps[0].Steering == ai.NativeSteerNext {
			text = "补充要求已提交，将在下一轮生效。"
		}
	}
	if err := w.Delivery(*v, id, d); err != nil {
		return err
	}
	m := reply(*v, dialogue.Answer, text, id+":delivery")
	m.ReplyTo = id
	return w.Add(m, nil)
}
