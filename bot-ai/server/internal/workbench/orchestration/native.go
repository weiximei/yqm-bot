package orchestration

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/graph"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// NativeSend 保留原始领域受理和流式协议，由运行时提供执行上下文。
type NativeSend func(context.Context, func(conversation.TurnEvent) error) error

// Native 适配用户直接发起的单聊、群聊、Agent 文本轮次。在原领域真正受理后登记工作流，保持原始失败与重试语义。
func (s *Service) Native(ctx context.Context, key conversation.StreamKey, send NativeSend, emit func(conversation.TurnEvent) error) error {
	if s == nil {
		return send(ctx, emit)
	}
	return s.runtime.Single(ctx, "native", func(ctx context.Context) error {
		executionCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		var mu sync.Mutex
		var record task.Record
		var step task.Step
		var ended, awaiting bool
		err := send(executionCtx, func(e conversation.TurnEvent) error {
			mu.Lock()
			defer mu.Unlock()
			switch e.Kind {
			case conversation.ChatStarted:
				scope := "bot:" + key.Owner + ":" + e.ConversationID
				kind := task.Bot
				if key.Scope == conversation.StreamAgent {
					scope = "agent:" + key.Owner
					kind = task.Agent
				} else if len(e.Replies) > 0 || e.Dispatch != nil || e.Speaker != nil && e.Speaker.ID != "" && e.Speaker.ID != key.Owner {
					kind = task.Group
				}
				name := "Bot"
				if e.Speaker != nil {
					name = e.Speaker.Name
				}
				step = task.Step{NodeID: "native", ID: key.ID, TargetID: key.Owner, Kind: kind, ConversationID: e.ConversationID, TargetName: name, Text: e.UserText, Phase: task.Running}
				record = task.Record{Direct: true, Request: task.Request{ID: key.ID, Text: e.UserText}, View: task.View{ID: key.ID, Scope: scope, Title: short(e.UserText, 80), RunID: key.ID, Revision: 1, At: time.Now().UnixMilli(), Phase: task.Running, Steps: []task.Step{step}}}
				s.mu.Lock()
				if s.active[key.ID] != nil {
					s.mu.Unlock()
					return task.ErrConflict
				}
				s.active[key.ID] = &execution{cancel: cancel}
				s.mu.Unlock()
				err := s.Repo.Write(ctx, func(w *dialogue.Writer) error {
					if _, err := w.Task(key.ID); !errors.Is(err, dialogue.ErrMissing) {
						return task.ErrConflict
					}
					if err := w.Save(&record); err != nil {
						return err
					}
					if err := w.Plan(record, specification(record)); err != nil {
						return err
					}
					if err := w.Node(record, step, graph.Running); err != nil {
						return err
					}
					if e.SourceID != "" || e.RetryOf != "" {
						return nil
					}
					if err := w.Add(dialogue.Message{ID: key.ID, Scope: scope, Kind: dialogue.User, TaskID: key.ID, Text: e.UserText}, nil); err != nil {
						return err
					}
					prefs, err := w.Preferences(scope)
					if err != nil {
						return err
					}
					if e.Dispatch != nil && len(e.Replies) == 0 {
						return nil
					}
					if text := prefs.Acknowledge(e.UserText, false); text != "" {
						e.Feedback, err = s.ack(ctx, w, record, prefs, text, e.Connection, nil)
						awaiting = e.Feedback != nil
						if !awaiting {
							e.Acknowledgement = text
						}
						return err
					}
					return nil
				})
				if err != nil {
					s.mu.Lock()
					delete(s.active, key.ID)
					s.mu.Unlock()
					record.ID = ""
					return err
				}
				s.notify()
			case conversation.ChatDelta:
				if awaiting && strings.TrimSpace(e.Text) != "" {
					awaiting = false
					if err := s.Repo.Write(ctx, func(w *dialogue.Writer) error { return w.Discard(record.ID) }); err != nil {
						return err
					}
					s.notify()
				}
				if len(step.Result) < 32000 {
					step.Result = short(step.Result+e.Text, 8000)
				}
			case conversation.ChatNative:
				if e.Native != nil && record.ID != "" {
					switch e.Native.Kind {
					case ai.NativeReady:
						step.Steering, step.ReplyID = e.Native.Steering, e.ReplyID
						if step.ReplyID == "" {
							step.ReplyID = step.ID + ":assistant"
						}
						if err := s.saveStep(ctx, record, step, graph.Running); err != nil {
							return err
						}
					case ai.NativeSteered:
						if err := s.steered(ctx, record, step, e.Native.Text); err != nil {
							return err
						}
					case ai.NativeQuestionOpened:
						if q := e.Native.Question; q != nil {
							step.PrivateQuestion = q.Sensitive || q.URL != ""
							step.Phase, step.Question, step.ReplyID = task.Waiting, q.ID, e.ReplyID
							if err := s.saveStep(ctx, record, step, graph.Waiting); err != nil {
								return err
							}
						}
					case ai.NativeQuestionClosed:
						step.PrivateQuestion = false
						step.Phase, step.Question = task.Running, ""
						if err := s.saveStep(ctx, record, step, graph.Running); err != nil {
							return err
						}
					}
				}
			case conversation.ChatFinished:
				if e.Dispatch != nil && step.Result == "" {
					step.Result = e.Dispatch.Reason
				}
				if record.ID != "" {
					if err := s.settleNative(record, step, e.State); err != nil {
						return err
					}
					ended = true
				}
			}
			return emit(e)
		})
		if record.ID != "" {
			if !ended {
				state := conversation.TurnFailed
				if executionCtx.Err() != nil {
					state = conversation.TurnInterrupted
				}
				err = errors.Join(err, s.settleNative(record, step, state))
			}
			s.mu.Lock()
			delete(s.active, record.ID)
			s.mu.Unlock()
			s.notify()
		}
		return err
	})
}

// settleNative 以真实下游终态写入当前运行，原生正文仍可在原会话读取。
func (s *Service) settleNative(r task.Record, step task.Step, state conversation.TurnState) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), conversation.TurnSettlement)
	defer cancel()
	return s.update(ctx, r.ID, r.RunID, func(w *dialogue.Writer, v *task.Record) error {
		if err := closePending(w, v); err != nil {
			return err
		}
		phase := graph.Failed
		v.Phase = task.Failed
		switch state {
		case conversation.TurnCompleted:
			v.Phase, phase = task.Succeeded, graph.Succeeded
		case conversation.TurnInterrupted:
			v.Phase, phase = task.Cancelled, graph.Cancelled
		}
		if step.Question != "" {
			if err := w.Question(*v, step, false); err != nil {
				return err
			}
		}
		step.PrivateQuestion = false
		step.Phase, step.Question = v.Phase, ""
		v.Steps, v.Summary, v.Reason = []task.Step{step}, step.Result, ""
		if err := w.Node(*v, step, phase); err != nil {
			return err
		}
		if step.Result == "" {
			return nil
		}
		m := reply(*v, dialogue.Final, step.Result, r.RunID+":final")
		m.Speaker = step.TargetName
		return w.Add(m, nil)
	})
}

// WithdrawFeedback 在原生域确认停止请求后立即撤回首句，不等待模型进程实际退出。
// 仅供已核验轮次身份的停止路由调用，任务终态仍由原生流落库。
func (s *Service) WithdrawFeedback(id string) {
	if s == nil || !conversation.ValidID(id) {
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, conversation.TurnSettlement)
	defer cancel()
	if err := s.Repo.Write(ctx, func(w *dialogue.Writer) error { return w.Discard(id) }); err != nil {
		log.Print("原生首句撤回失败，终态提交时再次清理")
		return
	}
	s.notify()
}
