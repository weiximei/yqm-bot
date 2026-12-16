package orchestration

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	fm "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile/feedbackmodel"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/feedback"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	"github.com/google/uuid"
)

// expressionLimit 包含受理、握手、生成和候选判定。
const expressionLimit = 800 * time.Millisecond

// ack 只为明确任务登记首句。缺少本轮实际连接时不再搜索默认账号。
func (s *Service) ack(ctx context.Context, w *dialogue.Writer, r task.Record, p persona.Preferences, text string, actual conversation.FeedbackStart, out *dialogue.Result) (*conversation.PendingFeedback, error) {
	start := conversation.FeedbackTime(ctx)
	n := dialogue.Notice{Run: r.RunID, Plan: r.Revision, Session: r.Scope, Message: reply(r, dialogue.Ack, text, r.ID+":ack"), Facts: feedback.Facts{Purpose: feedback.Ack, Preferences: p, Document: len(r.Request.Files) > 0}}
	if r.Direct {
		n.Agent = r.Steps[0].Kind == task.Agent
		n.Session = r.Steps[0].ConversationID
	} else if r.Scope == dialogue.Main && r.Request.Model != nil {
		actual = conversation.FeedbackStart{Provider: r.Request.Model.Provider, ConnectionID: r.Request.Model.ID}
	}
	if start.IsZero() {
		n.Deadline = time.Now()
		return w.Register(n, feedback.Legacy, out)
	}
	n.Deadline = start.Add(expressionLimit)
	reason := s.prepare(ctx, w, &n, actual, r.Direct)
	return w.Register(n, reason, out)
}

// prepare 不等待目录，在受理事务内冻结已确认的发言连接和本地备用原因。
func (s *Service) prepare(ctx context.Context, w *dialogue.Writer, n *dialogue.Notice, actual conversation.FeedbackStart, direct bool) feedback.Outcome {
	if s.feedback == nil || actual.Provider == "" {
		return feedback.NoModel
	}
	if time.Until(n.Deadline) < 10*time.Millisecond {
		return feedback.Timeout
	}
	target := aiprofile.Selection{Provider: actual.Provider, ID: actual.ConnectionID}
	frozen, err := s.feedback.Freeze(ctx, w.Reader(), target)
	if err != nil || direct && frozen.RuntimeRevision != actual.Revision {
		return feedback.Changed
	}
	n.Model = frozen
	switch frozen.View.Status {
	case fm.Ready:
		return ""
	case fm.Disabled:
		return feedback.Disabled
	case fm.Cooldown:
		return feedback.Paused
	}
	if frozen.Unsupported {
		return feedback.Restricted
	}
	return feedback.NoModel
}

// milestone 只对后继仍需执行的阶段做一次表达。合并时按当前全部成果重算待办数量。
func (s *Service) milestone(ctx context.Context, w *dialogue.Writer, r *task.Record, p persona.Preferences, step task.Step, text string) error {
	facts := feedback.Facts{Purpose: feedback.MilestonePurpose, Preferences: p, Stage: step.TargetName}
	for _, v := range r.Steps {
		switch v.Phase {
		case task.Queued, task.Running, task.Waiting:
			facts.Left++
		}
	}
	n := dialogue.Notice{Run: r.RunID, Plan: r.Revision, Session: r.Scope, Message: reply(*r, dialogue.Finding, text, step.ID+":finding"), Facts: facts, Deadline: time.Now().Add(expressionLimit)}
	reason := feedback.Legacy
	if r.AsyncFeedback {
		reason = feedback.NoModel
		if m := r.Request.Model; m != nil && r.Scope == dialogue.Main {
			reason = s.prepare(ctx, w, &n, conversation.FeedbackStart{Provider: m.Provider, ConnectionID: m.ID}, false)
		}
	}
	pending, err := w.Register(n, reason, nil)
	if err == nil && pending == nil {
		r.LastFeedback = time.Now().UnixMilli()
	}
	return err
}

// recoverFeedback 不重试已计费或状态不明的调用，过期记录直接作废。
func (s *Service) recoverFeedback() error {
	for {
		batch, err := s.Repo.Notices(s.ctx)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		for _, n := range batch {
			err = s.Repo.Write(s.ctx, func(w *dialogue.Writer) error {
				now := time.Now()
				reason := feedback.Recovered
				if !now.Before(n.Deadline) {
					reason = feedback.Expired
				}
				return w.Publish(n, "", reason, time.Time{})
			})
			if err != nil {
				return err
			}
		}
	}
}

// settle 在写锁内复核即时快照。时间竞争失败的候选只能用于计量。
func (s *Service) settle(n dialogue.Notice, text string, reason feedback.Outcome) {
	err := s.Repo.Write(s.ctx, func(w *dialogue.Writer) error {
		if text != "" {
			current, err := s.feedback.Freeze(s.ctx, w.Reader(), n.Model.Target)
			if err != nil || !n.Model.Matches(current) {
				text = ""
				reason = feedback.Changed
			}
		}
		return w.Publish(n, text, reason, time.Time{})
	})
	if err == nil {
		s.notify()
	} else if s.ctx.Err() == nil {
		log.Print("反馈提交失败，等待重试")
	}
}

// coordinate 单协程管理到期与取消，生成进程最多占用四席中的一席。无待发记录时只等事务通知。
func (s *Service) coordinate() {
	// 数据库保留墙钟截止点，运行中映射回同一单调时钟基准。
	origin := time.Now()
	var running string
	var cancel context.CancelFunc
	done := make(chan struct{}, 1)
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for s.ctx.Err() == nil {
		changed := s.Changed()
		batch, err := s.Repo.Notices(s.ctx)
		wait := time.Hour
		if err != nil {
			wait = 100 * time.Millisecond
		}
		seen := false
		for _, n := range batch {
			n.Deadline = origin.Add(n.Deadline.Sub(origin))
			remaining := time.Until(n.Deadline)
			if remaining <= 0 {
				// 到期落库失败时可能再无业务通知，按有限间隔补扫，不再次领取模型。
				wait = min(wait, 100*time.Millisecond)
				s.settle(n, "", feedback.Timeout)
				continue
			}
			wait = min(wait, remaining, 50*time.Millisecond)
			if n.State == conversation.FeedbackRunning {
				if running == n.Message.ID {
					current, err := s.feedback.GetFrozen(s.ctx, n.Model.Target)
					if err == nil && n.Model.Matches(current) {
						seen = true
						continue
					}
				}
				s.settle(n, "", feedback.Changed)
				continue
			}
			if running != "" {
				s.settle(n, "", feedback.Busy)
				continue
			}
			ctx, stop := context.WithTimeout(s.ctx, remaining)
			release, ok := s.feedback.Budget().TryFeedback(stop)
			if !ok {
				stop()
				s.settle(n, "", feedback.Busy)
				continue
			}
			model, err := s.feedback.Model(ctx, n.Model)
			if err != nil {
				release()
				stop()
				s.settle(n, "", feedback.Changed)
				continue
			}
			id := uuid.NewString()
			claimed := false
			err = s.Repo.Write(ctx, func(w *dialogue.Writer) error {
				current, err := s.feedback.Freeze(ctx, w.Reader(), n.Model.Target)
				if err != nil || !n.Model.Matches(current) {
					return conversation.ErrSettingsConflict
				}
				claimed, err = w.BeginCall(n, id)
				return err
			})
			if err != nil || !claimed {
				release()
				stop()
				s.settle(n, "", feedback.Changed)
				continue
			}
			running, cancel, seen = n.Message.ID, stop, true
			s.work.Go(func() {
				defer func() { release(); stop(); done <- struct{}{} }()
				s.generate(ctx, n, model, id)
			})
		}
		if running != "" && !seen && err == nil {
			cancel()
		}
		timer.Reset(wait)
		select {
		case <-s.ctx.Done():
			return
		case <-done:
			running = ""
		case <-changed:
		case <-timer.C:
		}
	}
}

// generate 单次临时受限文本调用，完整校验后再竞争发布，取消后仍结算真实用量。
func (s *Service) generate(ctx context.Context, n dialogue.Notice, model ai.Model, id string) {
	started := time.Now()
	stream, captured := ai.CaptureUsage(ctx)
	var body strings.Builder
	overflow := false
	cancelled := make(chan time.Time, 1)
	watch := context.AfterFunc(ctx, func() { cancelled <- time.Now() })
	err := model.Stream(stream, n.Facts.Prompt(), func(part string) error {
		if body.Len()+len(part) > feedback.Limit {
			overflow = true
			return ai.ErrToolProtocol
		}
		body.WriteString(part)
		return nil
	})
	ended := time.Now()
	receipt := feedback.Receipt{ID: id, Duration: ended.Sub(started).Milliseconds(), Usage: *captured, Outcome: feedback.Success}
	cancelAt := ended
	if !watch() {
		cancelAt = <-cancelled
		delay := max(int64(0), ended.Sub(cancelAt).Milliseconds())
		receipt.Cleanup = &delay
	}
	text := ""
	if err == nil && !overflow {
		text = n.Facts.Validate(body.String())
		if text != "" {
			at := time.Now().UnixMilli()
			receipt.Candidate = &at
		}
	}
	switch {
	case errors.Is(ctx.Err(), context.Canceled) && cancelAt.Before(n.Deadline):
		receipt.Outcome = feedback.Cancelled
	case !time.Now().Before(n.Deadline) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		receipt.Outcome = feedback.Timeout
	case errors.Is(err, ai.ErrAuthenticationRequired) || errors.Is(err, ai.ErrUnsupportedOption):
		receipt.Outcome = feedback.Denied
	case overflow || errors.Is(err, ai.ErrToolProtocol):
		receipt.Outcome = feedback.Invalid
	case err != nil:
		receipt.Outcome = feedback.Error
	case text == "":
		receipt.Outcome = feedback.Invalid
	}
	if receipt.Outcome != feedback.Success {
		text = ""
	}
	if s.ctx.Err() == nil {
		s.settle(n, text, receipt.Outcome)
	}
	store, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), conversation.TurnSettlement)
	defer cancel()
	if err := s.Repo.Write(store, func(w *dialogue.Writer) error {
		current, err := s.feedback.Freeze(store, w.Reader(), n.Model.Target)
		return w.RecordCall(receipt, n.Model, err == nil && n.Model.Matches(current))
	}); err != nil {
		log.Print("表达用量结算失败，保留未知状态")
	}
}
