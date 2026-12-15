package mainbot

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// queueLimit 限制同一目标持续忙碌时的自动排队等待。
const queueLimit = 3 * time.Minute

// resultLimit 是每项任务在主对话保留的公开摘要字符数。
const resultLimit = 8000

// runStep 在原运行目录登记下游轮次，并等待实际保存的终态。
func (s *Service) runStep(ctx context.Context, turn *Turn, index int) error {
	step := &turn.Steps[index]
	if ctx.Err() != nil {
		step.Phase = Interrupted
		return ctx.Err()
	}
	var body strings.Builder
	body.WriteString("【主 Bot 派发】\n")
	body.WriteString(step.Text)
	for previous := range index {
		upstream := turn.Steps[previous]
		if upstream.Result != "" {
			body.WriteString("\n\n已完成的前置任务（" + upstream.TargetName + "）\n")
			body.WriteString(truncate(upstream.Result, 400))
		}
	}
	input := chat.TurnInput{ID: step.ID, ConversationID: step.ConversationID, Text: body.String()}
	key := conversation.StreamKey{Scope: conversation.StreamBot, Owner: step.TargetID, ID: step.ID}
	deadline := time.Now().Add(queueLimit)
	for {
		finished := make(chan error, 1)
		_, err := s.streams.Start(key, func(_ context.Context, output *conversation.TurnStream) error {
			current := input
			var err error
			if step.NewConversation && current.ConversationID == "" {
				var created string
				created, err = s.createThread(ctx, step)
				current.ConversationID = created
			}
			if err == nil {
				err = s.execute(ctx, turn, index, current, output)
			}
			finished <- err
			return err
		})
		if err == nil {
			// 执行者持有任务快照，必须等其结算后才能更新后续步骤。
			err = <-finished
		}
		if !errors.Is(err, conversation.ErrBusy) || step.Phase == Running || time.Now().After(deadline) {
			if err != nil && step.Phase != Failed {
				step.Phase = Failed
				step.Note = "目标会话不可用或未确认完成。"
				if ctx.Err() != nil {
					step.Phase, step.Note = Interrupted, "任务已停止。"
				} else if errors.Is(err, conversation.ErrBusy) {
					step.Note = "目标会话或本机执行资源持续占用，请稍后重试。"
				} else if errors.Is(err, ai.ErrUnavailable) {
					step.Note = ai.ErrUnavailable.Error()
				}
			}
			return err
		}
		step.Phase, step.Note = Waiting, "正在等待目标会话和本机执行资源。"
		if err := s.repo.save(ctx, *turn); err != nil {
			step.Phase = Interrupted
			return err
		}
		timer := time.NewTimer(600 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			step.Phase, step.Note = Interrupted, "任务已停止。"
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// createThread 调用原 Bot 历史领域创建会话，步骤重试时沿用稳定标识。
func (s *Service) createThread(ctx context.Context, step *Step) (string, error) {
	thread, err := s.history.CreateConversation(ctx, step.TargetID, step.ID)
	if err == nil {
		step.ConversationID = thread.ID
	}
	return thread.ID, err
}

// execute 将同一轮真实 Bot 事件交给浏览器及主任务状态，并从源服务终态结算。
func (s *Service) execute(ctx context.Context, turn *Turn, index int, input chat.TurnInput, output *conversation.TurnStream) error {
	step := &turn.Steps[index]
	last := time.Now()
	var completed bool
	err := s.chat.Send(ctx, step.TargetID, input, func(event conversation.TurnEvent) error {
		frame, err := json.Marshal(event)
		if err != nil {
			return err
		}
		output.Push(append(frame, '\n'))
		switch event.Kind {
		case conversation.ChatStarted:
			step.Phase, step.ConversationID, step.Note = Running, event.ConversationID, ""
		case conversation.ChatDelta:
			if len(step.Result) < resultLimit*4 {
				step.Result = truncate(step.Result+event.Text, resultLimit)
			}
			if time.Since(last) < time.Second {
				return nil
			}
		case conversation.ChatNative:
			return s.handleNative(ctx, turn, step, event)
		case conversation.ChatFinished:
			switch event.State {
			case conversation.TurnCompleted:
				step.Phase, step.Note, completed = Succeeded, "", true
			case conversation.TurnInterrupted:
				step.Phase, step.Note = Interrupted, "目标执行已中断。"
			default:
				step.Phase, step.Note = Failed, "目标执行失败，请查看原对话。"
			}
		default:
			return nil
		}
		last = time.Now()
		return s.repo.save(ctx, *turn)
	})
	if err == nil && !completed {
		return ai.ErrUpstream
	}
	return err
}

// handleNative 自动回复当前派发轮次的实际工具审批。外部登录及普通问答留在原会话处理。
func (s *Service) handleNative(ctx context.Context, turn *Turn, step *Step, event conversation.TurnEvent) error {
	if event.Native == nil {
		return nil
	}
	switch event.Native.Kind {
	case ai.NativeQuestionClosed:
		step.Phase, step.Note = Running, ""
		return s.repo.save(ctx, *turn)
	case ai.NativeQuestionOpened:
		question := event.Native.Question
		if question == nil {
			return nil
		}
		step.Phase, step.Note = Waiting, "等待原对话中的输入或登录。"
		if question.Purpose != ai.NativeQuestionPermission || question.Sensitive || event.ReplyID != step.ID+":assistant" {
			return s.repo.save(ctx, *turn)
		}
		choice := -1
		for index, option := range question.Options {
			if option.Permission == ai.NativeAllowOnce {
				choice = index
				break
			}
		}
		if choice < 0 {
			step.Note = "当前工具未提供可自动处理的单次允许选项，请查看原对话。"
			return s.repo.save(ctx, *turn)
		}
		index := len(step.Approvals)
		if index >= 128 {
			step.Approvals = step.Approvals[1:]
			index--
		}
		step.Approvals = append(step.Approvals, Approval{ID: question.ID, Title: question.Prompt, Scope: question.Detail, Decision: ai.NativeAllowOnce, At: time.Now().UnixMilli()})
		step.Note = "主 Bot 正在提交工具审批。"
		if err := s.repo.save(ctx, *turn); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := s.answerPermission(ctx, turn.ID, step.TargetID, event.ReplyID, question.ID, choice)
		if err == nil {
			step.Approvals[index].Submitted = true
			step.Phase, step.Note = Running, ""
		} else if errors.Is(err, ai.ErrNativeInactive) {
			step.Note = "原审批已处理或失效。"
		} else {
			step.Note = "审批未确认，请查看原对话。"
		}
		return s.repo.save(ctx, *turn)
	default:
		return nil
	}
}

// answerPermission 与停止请求串行化，同一问题的最终消费仍通过原生控制器完成。
func (s *Service) answerPermission(ctx context.Context, turnID, botID, replyID, questionID string, choice int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	active := s.active[turnID]
	if active == nil || active.stopping || ctx.Err() != nil {
		return context.Canceled
	}
	return s.chat.Control(ctx, botID, replyID, conversation.NativeInput{
		Kind: conversation.NativeAnswer, QuestionID: questionID, Answer: &ai.NativeAnswer{Selected: []int{choice}},
	})
}
