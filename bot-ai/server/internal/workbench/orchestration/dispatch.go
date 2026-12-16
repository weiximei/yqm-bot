package orchestration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/graph"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// streamKey 区分 Agent 和 Bot 实际执行登记。
func streamKey(step task.Step) conversation.StreamKey {
	scope := conversation.StreamBot
	if step.Kind == task.Agent {
		scope = conversation.StreamAgent
	}
	return conversation.StreamKey{Scope: scope, Owner: step.TargetID, ID: step.ID}
}

// dispatch 使用单一目标轮次，并在额度不足且明确尚未受理时排队。
func (s *Service) dispatch(ctx context.Context, r task.Record, step task.Step) (err error) {
	step.Phase = task.Running
	defer func() {
		state := graph.Succeeded
		if err != nil || step.Phase != task.Succeeded {
			if err == nil {
				err = ai.ErrUpstream
			}
			state, step.Phase, step.Note = graph.Failed, task.Failed, "执行未完成，请核对原对话。"
			if ctx.Err() != nil {
				state, step.Phase, step.Note = graph.Cancelled, task.Cancelled, "任务已停止。"
			}
		}
		step.PrivateQuestion = false
		step.Question, step.Steering = "", ""
		store, cancel := context.WithTimeout(context.WithoutCancel(ctx), conversation.TurnSettlement)
		defer cancel()
		err = errors.Join(err, s.saveStep(store, r, step, state))
	}()
	target := task.Target{Kind: step.Kind, Owner: step.TargetID, Conversation: step.ConversationID, New: step.NewConversation && step.ConversationID == ""}
	if step.Kind == task.Group && r.Request.Target != nil {
		target.Members, target.All = r.Request.Target.Members, r.Request.Target.All
	}
	if _, err := s.target(ctx, target); err != nil {
		return err
	}
	if target.New {
		thread, err := s.history.CreateConversation(ctx, step.TargetID, step.ID)
		if err != nil {
			return err
		}
		step.ConversationID = thread.ID
	}
	latest, err := s.Repo.Read(ctx, r.ID)
	if err != nil {
		return err
	}
	var body strings.Builder
	if r.Scope == dialogue.Main {
		body.WriteString("【主 Bot 派发】\n")
	}
	body.WriteString(step.Text)
	material, err := s.Repo.Material(ctx, r.Scope, r.Request.Files)
	if err != nil {
		return err
	}
	body.WriteString(material.Text)
	var imageIDs []string
	var uploads []agent.Upload
	for index, image := range material.Images {
		name := material.Names[index]
		if step.Kind == task.Agent {
			uploads = append(uploads, agent.Upload{Name: name, Data: image.Data})
		} else {
			id := uuid.NewString()
			if _, err := s.chat.StageImage(ctx, step.TargetID, id, name, image.Data); err != nil {
				return err
			}
			imageIDs = append(imageIDs, id)
		}
	}
	for _, id := range step.After {
		for _, prior := range latest.Steps {
			if prior.NodeID == id && prior.Phase == task.Succeeded {
				body.WriteString("\n\n已完成的前置任务（" + prior.TargetName + "）\n" + short(prior.Result, 600))
			}
		}
	}
	deadline := time.Now().Add(3 * time.Minute)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		finished := make(chan error, 1)
		started := false
		_, err := s.streams.Start(streamKey(step), func(_ context.Context, out *conversation.TurnStream) error {
			var mu sync.Mutex
			last := time.Now()
			emit := func(event conversation.TurnEvent) error {
				mu.Lock()
				defer mu.Unlock()
				data, err := json.Marshal(event)
				if err != nil {
					return err
				}
				out.Push(append(data, '\n'))
				if event.Kind == conversation.ChatStarted {
					started = true
				}
				return s.consume(ctx, r, &step, event, &last)
			}
			var failure error
			if step.Kind == task.Agent {
				failure = s.agents.Send(ctx, step.TargetID, agent.Input{ID: step.ID, Dispatched: true, MCPSelection: step.MCPSelection, SkillSelection: step.SkillSelection, Text: body.String(), Attachments: uploads}, emit)
			} else {
				in := chat.TurnInput{ID: step.ID, Dispatched: true, MCPSelection: step.MCPSelection, SkillSelection: step.SkillSelection, ConversationID: step.ConversationID, Text: body.String(), ImageIDs: imageIDs}
				if step.Kind == task.Group {
					in.Audience = chat.ChatAudienceAuto
					if t := r.Request.Target; t != nil {
						if t.All {
							in.Audience = chat.ChatAudienceAll
						}
						if len(t.Members) > 0 {
							in.Audience = ""
							in.MemberIDs = t.Members
						}
					}
				}
				failure = s.chat.Send(ctx, step.TargetID, in, emit)
			}
			finished <- failure
			return failure
		})
		if err == nil {
			err = <-finished
		}
		if !errors.Is(err, conversation.ErrBusy) || started || time.Now().After(deadline) {
			return err
		}
		if step.Phase != task.Waiting {
			step.Phase, step.Note = task.Waiting, "正在等候可用会话或执行资源。"
			if err := s.saveStep(ctx, r, step, graph.Waiting); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(600 * time.Millisecond):
		}
	}
}

// consume 将下游真实事件写入当前步骤。正文每秒至多更新一次，最终结算单独保存。
func (s *Service) consume(ctx context.Context, r task.Record, step *task.Step, event conversation.TurnEvent, last *time.Time) error {
	switch event.Kind {
	case conversation.ChatStarted:
		step.Phase, step.ConversationID, step.Note = task.Running, event.ConversationID, ""
		if step.Kind == task.Agent {
			step.ReplyID = step.ID
		} else {
			step.ReplyID = step.ID + ":assistant"
		}
	case conversation.ChatReplyStarted:
		if step.Kind == task.Group {
			step.ReplyID = event.ReplyID
		}
		return nil
	case conversation.ChatDelta:
		if len(step.Result) < 32000 {
			step.Result = short(step.Result+event.Text, 8000)
		}
		if time.Since(*last) < time.Second {
			return nil
		}
	case conversation.ChatNative:
		if event.Native == nil {
			return nil
		}
		switch event.Native.Kind {
		case ai.NativeSteered:
			return s.steered(ctx, r, *step, event.Native.Text)
		case ai.NativeReady:
			step.Steering = event.Native.Steering
		case ai.NativeQuestionOpened:
			q := event.Native.Question
			if q == nil {
				return nil
			}
			step.PrivateQuestion = q.Sensitive || q.URL != ""
			step.Question, step.ReplyID, step.Phase, step.Note = q.ID, event.ReplyID, task.Waiting, "等待原对话中的输入或登录。"
			if err := s.saveStep(ctx, r, *step, graph.Waiting); err != nil {
				return err
			}
			if index, ok := automaticChoice(r.Scope, *step, *q); ok {
				return s.approve(ctx, r, step, q, index)
			}
			return nil
		case ai.NativeQuestionClosed:
			step.PrivateQuestion = false
			step.Question, step.Phase, step.Note = "", task.Running, ""
		default:
			return nil
		}
	case conversation.ChatFinished:
		if event.State == conversation.TurnCompleted {
			step.Phase, step.Note = task.Succeeded, ""
		} else {
			step.Phase = task.Failed
		}
		return nil
	default:
		return nil
	}
	*last = time.Now()
	return s.saveStep(ctx, r, *step, graph.Running)
}

// control 只通过目标域原生控制器提交一次性问题。
func (s *Service) control(ctx context.Context, step task.Step, input conversation.NativeInput) error {
	if step.Kind == task.Agent {
		return s.agents.Control(ctx, step.TargetID, step.ID, input)
	}
	return s.chat.Control(ctx, step.TargetID, step.ReplyID, input)
}

// automaticChoice 仅对已标明本次操作和范围的单选许可自动答复。范围缺失、混合输入和群内问题交回原会话。
func automaticChoice(scope string, step task.Step, q ai.NativeQuestion) (int, bool) {
	if scope != dialogue.Main || (step.Kind != task.Bot && step.Kind != task.Agent) ||
		q.Purpose != ai.NativeQuestionPermission || q.Sensitive || q.URL != "" || q.Form != nil || q.Other || q.Multiple ||
		q.ID == "" || strings.TrimSpace(q.Prompt) == "" || strings.TrimSpace(q.Detail) == "" {
		return 0, false
	}
	choice := -1
	for index, option := range q.Options {
		if option.Permission == ai.NativeAllowOnce {
			if choice >= 0 {
				return 0, false
			}
			choice = index
		}
	}
	return choice, choice >= 0
}

// approve 与停止互斥，在持久化消费权后再提交单次选择。
func (s *Service) approve(ctx context.Context, r task.Record, step *task.Step, q *ai.NativeQuestion, choice int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if step.Kind == task.Bot && step.ReplyID != step.ID+":assistant" || step.Kind == task.Agent && step.ReplyID != step.ID {
		return nil
	}
	err := s.Repo.Write(ctx, func(w *dialogue.Writer) error {
		v, err := w.Task(r.ID)
		if err != nil {
			return err
		}
		if v.RunID != r.RunID || v.StopIntent || !v.Live() {
			return context.Canceled
		}
		return w.Claim(v, *step)
	})
	if errors.Is(err, task.ErrConflict) {
		return nil
	}
	if err != nil {
		return err
	}
	entry := task.Approval{ID: q.ID, Title: q.Prompt, Scope: q.Detail, Decision: ai.NativeAllowOnce, At: time.Now().UnixMilli()}
	err = s.control(ctx, *step, conversation.NativeInput{Kind: conversation.NativeAnswer, QuestionID: q.ID, Answer: &ai.NativeAnswer{Selected: []int{choice}}})
	entry.Submitted = err == nil
	if len(step.Approvals) >= 128 {
		step.Approvals = step.Approvals[1:]
	}
	step.Approvals = append(step.Approvals, entry)
	if err == nil {
		step.Phase, step.Note = task.Running, ""
	} else {
		step.Note = "审批未确认，请查看原对话。"
	}
	return s.saveStep(ctx, r, *step, graph.Running)
}

// lookup 只承认原会话可核验的终态，未知交付禁止自动重发。
func (s *Service) lookup(ctx context.Context, step task.Step) (task.Step, bool) {
	var state conversation.TurnState
	if step.Kind == task.Agent {
		turns, err := s.agents.Turns(ctx, step.TargetID)
		if err != nil {
			return step, false
		}
		for _, t := range turns {
			if t.ID == step.ID {
				state, step.Result = t.State, short(t.Reply, 8000)
				break
			}
		}
	} else if step.ConversationID != "" {
		page, err := s.history.Messages(ctx, step.TargetID, step.ConversationID, 0)
		if err != nil {
			return step, false
		}
		for _, m := range page.Messages {
			if m.ID == step.ID+":assistant" {
				state, step.Result = m.State, short(m.Body, 8000)
				break
			}
		}
	}
	switch state {
	case conversation.TurnCompleted:
		step.Phase = task.Succeeded
	case conversation.TurnFailed:
		step.Phase = task.Failed
	case conversation.TurnInterrupted:
		step.Phase = task.Cancelled
	default:
		return step, false
	}
	step.Question, step.Note, step.Steering = "", "", ""
	return step, true
}

// Adopt 核对原轮次还在执行，登记现有管理关系，避免再次派发。
func (s *Service) Adopt(ctx context.Context, scope, id, turn string, target task.Target) (dialogue.Result, error) {
	if scope != dialogue.Main || !conversation.ValidID(id) || !conversation.ValidID(turn) || target.New || target.All || len(target.Members) > 0 {
		return dialogue.Result{}, conversation.ErrInput
	}
	digest, err := dialogue.Fingerprint([]any{id, turn, target})
	if err != nil {
		return dialogue.Result{}, err
	}
	if previous, found, err := s.Repo.Lookup(ctx, scope, id, digest); found || err != nil {
		return previous, err
	}
	name, err := s.target(ctx, target)
	if err != nil {
		return dialogue.Result{}, err
	}
	step := task.Step{ID: turn, NodeID: "adopt", Kind: target.Kind, TargetID: target.Owner, TargetName: name, ConversationID: target.Conversation, Phase: task.Running}
	origin, err := s.Repo.Read(ctx, turn)
	if err != nil || !origin.Direct || !origin.Live() || len(origin.Steps) != 1 || origin.Steps[0].TargetID != target.Owner || origin.Steps[0].Kind != target.Kind || (target.Kind != task.Agent && origin.Steps[0].ConversationID != target.Conversation) {
		return dialogue.Result{}, dialogue.ErrMissing
	}
	if s.streams.Find(streamKey(step)) == nil {
		return dialogue.Result{}, dialogue.ErrMissing
	}
	r := task.Record{Request: task.Request{ID: id, Text: "接管 " + name}, View: task.View{Adopted: true, ID: id, RunID: uuid.NewString(), Scope: scope, Revision: 1, Phase: task.Accepted, At: time.Now().UnixMilli(), Steps: []task.Step{step}, Title: "接管 " + name}}
	out, _, err := s.Repo.Accept(ctx, scope, id, digest, func(w *dialogue.Writer, out *dialogue.Result) error {
		// 列表读取与写入期间原轮次可能已经结算或开始停止。
		current, err := w.Task(turn)
		if err != nil {
			return err
		}
		if !current.Direct || !current.Live() || current.StopIntent || current.RunID != origin.RunID {
			return task.ErrConflict
		}
		if err := w.Plan(r, specification(r)); err != nil {
			return err
		}
		if err := w.Bind(r, step); err != nil {
			return err
		}
		if err := w.Add(dialogue.Message{ID: id, Scope: scope, Kind: dialogue.User, TaskID: id, Text: r.Title}, out); err != nil {
			return err
		}
		if err := w.Save(&r); err != nil {
			return err
		}
		out.Task = &r.View
		return w.Add(reply(r, dialogue.Ack, "已接管这轮对话，会继续跟进原来的任务。", id+":ack"), out)
	})
	if err == nil {
		s.notify()
	}
	return out, err
}

// errUnverified 阻止未确认退出时误报成功或取消。
var errUnverified = errors.New("执行尚未确认结束")

// observe 接回原流，停止时调用原控制器，保留原轮次的唯一结算。
func (s *Service) observe(ctx context.Context, r task.Record) (string, error) {
	step := r.Steps[0]
	stream := s.streams.Find(streamKey(step))
	last := time.Now()
	if stream != nil {
		for cursor := 0; ; cursor++ {
			data, err := stream.Read(ctx, cursor)
			if err != nil || data == nil {
				break
			}
			var event conversation.TurnEvent
			if err := json.Unmarshal(data, &event); err != nil {
				return "", err
			}
			if event.Kind == conversation.ChatNative && event.Native != nil && event.Native.Kind == ai.NativeQuestionOpened && event.Native.Question != nil {
				origin, readErr := s.Repo.Read(ctx, step.ID)
				if readErr != nil {
					return "", errUnverified
				}
				if len(origin.Steps) == 0 || origin.Steps[0].Question != event.Native.Question.ID {
					continue
				}
			}
			if err := s.consume(ctx, r, &step, event, &last); err != nil {
				break
			}
		}
	}
	if ctx.Err() != nil && s.ctx.Err() == nil {
		s.mu.Lock()
		direct := s.active[step.ID]
		if direct != nil {
			direct.cancel()
		}
		s.mu.Unlock()
	}
	if step.Phase != task.Succeeded {
		check, cancel := context.WithTimeout(s.ctx, conversation.TurnSettlement)
		defer cancel()
		for {
			if origin, readErr := s.Repo.Read(check, step.ID); readErr == nil && origin.Direct && !origin.Live() && origin.Phase != task.Unknown && len(origin.Steps) > 0 {
				step.Phase, step.Result, step.Question = origin.Phase, origin.Summary, ""
				break
			}
			found, ok := s.lookup(check, step)
			if ok {
				step = found
				break
			}
			select {
			case <-check.Done():
				return "", errUnverified
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	phase := graph.Succeeded
	if step.Phase == task.Failed {
		phase = graph.Failed
	}
	if step.Phase == task.Cancelled {
		phase = graph.Cancelled
	}
	if err := s.saveStep(s.ctx, r, step, phase); err != nil {
		return "", err
	}
	if step.Phase != task.Succeeded {
		return "", ai.ErrUpstream
	}
	return step.Result, nil
}
