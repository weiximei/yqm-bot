package orchestration

import (
	"context"
	"errors"
	"slices"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/handoff"
	"github.com/google/uuid"
)

// Dispatch 只派发一个已确认的群成员，不转发其他成员正文。实际运行仍走主 Bot 的领取与 Graph 检查点。
// 由 testingService.ConnectHandoffs(engine, authorize) 注入，同一 job.ID 复用主对话请求。
func (s *Service) Dispatch(ctx context.Context, r handoff.Record, j handoff.Job, text string) error {
	_, err := s.Submit(ctx, dialogue.Main, task.Request{ID: j.ID, Text: text, Target: &task.Target{Kind: task.Group, Owner: r.Group, Conversation: r.Session, Members: []string{j.Member}}})
	return err
}

// Inspect 只读取原始派发的状态与引用。用户从主窗口另起的重试不得被协作停止。
// 例如 updated, err := engine.Inspect(ctx, record, job, false)。
func (s *Service) Inspect(ctx context.Context, r handoff.Record, j handoff.Job, stop bool) (handoff.Job, error) {
	v, err := s.Repo.Read(ctx, j.ID)
	if errors.Is(err, dialogue.ErrMissing) {
		// 预登记后可能在派发前退出，不能补发，也不能等待一个未受理的任务。
		return j, task.ErrConflict
	}
	if err != nil {
		return j, err
	}
	t := v.Request.Target
	if v.Scope != dialogue.Main || t == nil || t.Kind != task.Group || t.Owner != r.Group || t.Conversation != r.Session || !slices.Equal(t.Members, []string{j.Member}) || v.RetryOf != "" || j.Graph != "" && j.Graph != v.RunID || len(v.Instructions) > 0 {
		return j, task.ErrConflict
	}
	j.Graph, j.Phase = v.RunID, v.Phase
	if len(v.Steps) > 0 {
		j.Node, j.Attempt = v.Steps[0].NodeID, v.Steps[0].ID
	}
	if stop && v.Live() && !v.StopIntent {
		_, err = s.Action(ctx, v.ID, task.Command{ID: uuid.NewString(), Action: task.Stop, RunID: v.RunID, Version: v.Version})
		if errors.Is(err, task.ErrConflict) {
			// 领取或完成与停止竞争时保持等待，下次重新核对运行身份和版本。
			return j, nil
		}
	}
	return j, err
}

// Report 仅把已持久化的终态和报告号送回本机主对话。相同协作身份重入不会追加第二条。
// 例如 err := engine.Report(ctx, record)，由后台结算调用，不拼接成员原文。
func (s *Service) Report(ctx context.Context, r handoff.Record) error {
	if !r.Terminal() || len(r.Jobs) < 2 || r.ID == "" {
		return task.ErrConflict
	}
	job := r.Jobs[1]
	if job.Graph == "" {
		job = r.Jobs[0]
	}
	if job.Graph == "" {
		return nil
	}
	id := "handoff-" + r.ID
	text := "群协作验收 · " + r.Note
	if r.Run != "" {
		text += "。报告 " + r.Run
	}
	digest, err := dialogue.Fingerprint([]string{job.ID, job.Graph, text})
	if err != nil {
		return err
	}
	_, fresh, err := s.Repo.Accept(ctx, dialogue.Main, id, digest, func(w *dialogue.Writer, out *dialogue.Result) error {
		v, err := w.Task(job.ID)
		if err != nil {
			return err
		}
		if v.Scope != dialogue.Main || v.RunID != job.Graph {
			return nil
		}
		return w.Add(reply(v, dialogue.Finding, text, id), out)
	})
	if err == nil && fresh {
		s.NotifyMessages()
	}
	return err
}
