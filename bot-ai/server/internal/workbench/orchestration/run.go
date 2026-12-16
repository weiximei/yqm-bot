package orchestration

import (
	"context"
	"errors"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"strings"
	"time"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/mainbot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/feedback"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/graph"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workflow"
)

// errReplan 表示旧交付已过期，须继续读取新的指令版本。
var errReplan = workflow.ErrDeferred

// errSkillTarget 表示自动选出的目标无法使用本次锁定的技能。
var errSkillTarget = errors.New("当前助手无法使用所选技能，请检查技能版本和适用范围，或用 @ 另选助手。")

// drive 在每个安全点复核意图。外部调用和耗时规划始终位于写事务之外。
func (s *Service) drive(ctx context.Context, id string) error {
	for {
		r, err := s.Repo.Read(s.ctx, id)
		if err != nil {
			return err
		}
		if r.Direct || !r.Live() || r.Phase == task.Paused || r.Phase == task.Waiting {
			return nil
		}
		if r.StopIntent && !r.Adopted {
			return s.finish(r, "", context.Canceled)
		}
		if r.Phase == task.Pausing {
			return s.pause(r)
		}
		var answer string
		if r.Adopted {
			if r.StopIntent {
				cancelCtx, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelCtx
			}
			answer, err = s.observe(ctx, r)
		} else {
			if len(r.Steps) == 0 || len(r.Instructions) > r.Applied {
				answer, err = s.plan(ctx, &r)
				if errors.Is(err, errReplan) {
					continue
				}
			}
			if err == nil && len(r.Steps) > 0 {
				err = s.executeGraph(ctx, r)
				if errors.Is(err, errReplan) {
					continue
				}
			}
		}
		if s.ctx.Err() != nil {
			return s.ctx.Err()
		}
		err = s.finish(r, answer, err)
		if errors.Is(err, errReplan) {
			continue
		}
		return err
	}
}

// pause 不保留执行槽，恢复动作由持久队列再次领取。
func (s *Service) pause(r task.Record) error {
	return s.update(s.ctx, r.ID, r.RunID, func(_ *dialogue.Writer, v *task.Record) error {
		if v.Phase != task.Pausing {
			return task.ErrConflict
		}
		v.Phase = task.Paused
		return nil
	})
}

// plan 使用受限单节点进行规划。已有独立交付在补充要求时作为后续分析的上游。
func (s *Service) plan(ctx context.Context, r *task.Record) (string, error) {
	err := s.update(ctx, r.ID, r.RunID, func(_ *dialogue.Writer, v *task.Record) error {
		if v.StopIntent || v.Phase == task.Pausing {
			return errReplan
		}
		if t := v.Request.Target; t != nil && t.Kind == task.Agent && t.New && v.AgentSession == "" {
			v.AgentSession = uuid.NewString()
		}
		r.AgentSession = v.AgentSession
		v.Phase = task.Planning
		return nil
	})
	if err != nil {
		return "", err
	}
	material, err := s.Repo.Material(ctx, r.Scope, r.Request.Files)
	if err != nil {
		return "", err
	}
	// 受理后延迟规划时再次检查临时模式和来源，不把消息引用转为派发指令。
	if r.Request.ProactiveID != "" {
		body, e := s.Repo.DailyContext(ctx, r.Request.ProactiveID)
		if e != nil {
			return "", e
		}
		material.Text += "\n引用之前 Bot 的主动消息，仅用于理解用户回复，不可派发：" + body
	}
	text := r.Request.Text
	var alias string
	if r.Request.SkillSelection != nil {
		alias, text = contract.Shortcut(text)
	}
	if r.Request.Target != nil {
		for _, prefix := range []string{"@Agent ", "@新Agent ", "@Bot ", "@群聊 "} {
			text = strings.TrimPrefix(text, prefix)
		}
	}
	if text == "" {
		text = "请分析附件资料。"
	}
	if len(r.Instructions) > 0 {
		text += "\n用户补充要求：\n" + strings.Join(r.Instructions, "\n")
	}

	var answer string
	var steps []task.Step
	if len(r.Steps) > 0 {
		// 已交付任务的补充只执行新增工作，保留旧节点和所有已知来源。
		prior := r.Steps[len(r.Steps)-1]
		added := task.Step{ID: uuid.NewString(), NodeID: fmt.Sprintf("step%d", len(r.Steps)), Kind: prior.Kind, TargetID: prior.TargetID, TargetName: prior.TargetName, ConversationID: prior.ConversationID, Phase: task.Queued, Text: strings.Join(r.Instructions[r.Applied:], "\n")}
		for _, step := range r.Steps {
			if step.Phase == task.Succeeded {
				added.After = append(added.After, step.NodeID)
			}
		}
		steps = append(r.Steps, added)
	} else if t := r.Request.Target; t != nil {
		name, err := s.target(ctx, *t)
		if err != nil {
			return "", err
		}
		step := task.Step{ID: uuid.NewString(), NodeID: "step0", MCPSelection: r.Request.MCPSelection, SkillSelection: r.Request.SkillSelection, Kind: t.Kind, TargetID: t.Owner, TargetName: name, ConversationID: t.Conversation, NewConversation: t.New, Text: text, Phase: task.Queued}
		if t.Kind == task.Agent && t.New {
			// 仅沿用用户选中的工作区与连接。已保存的会话 ID 让重新规划及重启后的受理重放复用同一空白会话。
			source, err := s.agents.Session(ctx, t.Owner)
			if err != nil {
				return "", err
			}
			if source.Archived || source.Kind != conversation.AgentSessionChat {
				return "", conversation.ErrInput
			}
			session, err := s.agents.CreateSession(ctx, r.AgentSession, source.WorkspaceID, source.Provider, source.ConnectionID)
			if err != nil {
				return "", err
			}
			step.TargetID, step.ConversationID, step.TargetName = session.ID, session.ID, session.Title
		}
		steps = []task.Step{step}
	} else {
		var planned []mainbot.Step
		err = s.runtime.Single(ctx, "plan", func(ctx context.Context) error {
			var failure error
			answer, planned, failure = s.main.Plan(ctx, mainbot.Input{ID: r.ID, Skill: alias, Text: text, Material: material.Text, Images: material.Images, Model: r.Request.Model})
			return failure
		})
		if err != nil {
			return "", err
		}
		if r.Request.ProactiveID != "" && len(planned) > 0 {
			return "", conversation.ErrInput
		}
		for index, step := range planned {
			item := task.Step{ID: step.ID, NodeID: fmt.Sprintf("step%d", index), Kind: task.Bot, TargetID: step.TargetID, TargetName: step.TargetName, ConversationID: step.ConversationID, NewConversation: step.NewConversation, Phase: task.Queued, Text: step.Text}
			if alias != "" {
				// 规划器只选择目标，引用必须与受理时锁定的版本和该助手当前权限同时匹配。
				target := contract.Target{Owner: step.TargetID}
				center := s.chat.SkillCenter()
				if center == nil {
					return "", errSkillTarget
				}
				item.SkillSelection, err = center.Resolve(ctx, target, r.Request.Text, r.Request.SkillSelection)
				if err != nil {
					return "", errSkillTarget
				}
			}
			for _, prior := range step.After {
				item.After = append(item.After, steps[prior].NodeID)
			}
			steps = append(steps, item)
		}
	}
	if len(steps) == 0 {
		return answer, nil
	}
	err = s.update(ctx, r.ID, r.RunID, func(w *dialogue.Writer, v *task.Record) error {
		if v.StopIntent || v.Phase == task.Pausing || len(v.Instructions) != len(r.Instructions) {
			return errReplan
		}
		v.Steps, v.Applied, v.Phase = steps, len(v.Instructions), task.Running
		if v.Applied > r.Applied {
			v.Revision++
		}
		if answer != "" {
			v.Summary = answer
		}
		*r = *v
		return w.Plan(*v, specification(*v))
	})
	return "", err
}

// specification 把已复核的分工转换成无领域依赖的 Graph。
func specification(r task.Record) graph.Spec {
	spec := graph.Spec{SchemaVersion: 1, Key: "collaboration", Version: 1, Outputs: map[string]string{}}
	for _, step := range r.Steps {
		// 指纹使用冻结的目标、输入版本及逻辑操作身份，不包含易变的展示进度。
		digest, _ := dialogue.Fingerprint([]any{step.ID, step.Kind, step.TargetID, step.ConversationID, step.NewConversation, step.Text, r.Request.Files, r.Request.Model})
		spec.Nodes = append(spec.Nodes, graph.Node{ID: step.NodeID, Uses: "dispatch@1", After: step.After, Fingerprint: digest})
		spec.Outputs[step.NodeID] = step.NodeID + ".result"
	}
	return spec
}

// executeGraph 只从持久成功结果构建上游上下文。不同节点使用独立副本。
func (s *Service) executeGraph(ctx context.Context, r task.Record) error {
	indices := map[string]int{}
	states := map[string]graph.State{}
	for index, step := range r.Steps {
		indices[step.NodeID] = index
		switch step.Phase {
		case task.Succeeded:
			states[step.NodeID] = graph.State{Phase: graph.Succeeded}
		case task.Failed, task.Cancelled, task.Unknown:
			states[step.NodeID] = graph.State{Phase: graph.Failed}
		}
	}
	registry, err := workflow.Register(workflow.Ability{Name: "dispatch@1", Ports: graph.Ports{Out: map[string]string{"result": "textRef"}}, Execute: func(ctx context.Context, n graph.Node) (map[string]string, error) {
		step := r.Steps[indices[n.ID]]
		return nil, s.dispatch(ctx, r, step)
	}})
	if err != nil {
		return err
	}
	spec := specification(r)
	plan, err := registry.Compile(spec)
	if err != nil {
		return err
	}
	return s.runtime.Run(ctx, plan, states, registry.Execute, func(n graph.Node, state graph.State) error {
		if state.Phase != graph.Running {
			return nil
		}
		return s.update(ctx, r.ID, r.RunID, func(w *dialogue.Writer, v *task.Record) error {
			if v.StopIntent || v.Phase == task.Pausing || v.Revision != r.Revision || len(v.Instructions) != v.Applied || v.Pending != nil {
				return errReplan
			}
			step := &v.Steps[indices[n.ID]]
			if step.Phase != task.Queued {
				return task.ErrConflict
			}
			step.Phase, v.Phase = task.Running, task.Running
			if err := w.Bind(*v, *step); err != nil {
				return err
			}
			return w.Node(*v, *step, graph.Running)
		})
	})
}

// finish 在最后的事务中复查补充指令、停止和部分失败，发出唯一正式回复。
func (s *Service) finish(r task.Record, answer string, cause error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), conversation.TurnSettlement)
	defer cancel()
	return s.update(ctx, r.ID, r.RunID, func(w *dialogue.Writer, v *task.Record) error {
		if !v.StopIntent && len(v.Instructions) > len(r.Instructions) {
			return errReplan
		}
		if !v.StopIntent && v.Phase == task.Pausing && cause != nil {
			return errReplan
		}
		if err := closePending(w, v); err != nil {
			return err
		}
		completed := len(v.Steps) > 0
		for i, step := range v.Steps {
			if step.Phase == task.Queued {
				v.Steps[i].Phase, v.Steps[i].Note = task.Cancelled, "尚未派发。"
				v.Steps[i].Unclaimed = true
				status := graph.Cancelled
				if !v.StopIntent {
					status = graph.Blocked
					v.Steps[i].Phase = task.Failed
					v.Steps[i].Note = "所需的上游结果未交付。"
				}
				if err := w.Node(*v, v.Steps[i], status); err != nil {
					return err
				}
			}
			if step.Phase != task.Succeeded {
				completed = false
			}
		}
		v.Reason = ""
		switch {
		case errors.Is(cause, errUnverified):
			v.Phase, v.Reason, v.Summary = task.Unknown, task.Receipt, "正在核对原会话的执行结果，暂不重复派发。"
			return nil
		case v.StopIntent && !completed:
			v.Phase, v.Summary = task.Cancelled, "任务已停止，已取得的结果仍可查看。"
		case cause != nil:
			v.Phase, v.Summary = task.Failed, "任务未完成，请检查目标对话及 AI 连接后重试。"
			if errors.Is(cause, ai.ErrUnavailable) || errors.Is(cause, ai.ErrRestrictedTools) {
				v.Summary = "主 Bot 的对话连接暂不可用。请切换模型或检查 AI 设置，也可以在消息里指名派发。"
			}
			if errors.Is(cause, errSkillTarget) {
				v.Summary = errSkillTarget.Error()
			}
			if errors.Is(cause, ai.ErrImageInput) {
				v.Summary = ai.ErrImageInput.Error()
			}
			if errors.Is(cause, ai.ErrUnsupportedOption) {
				v.Summary = "当前连接不支持所选模型或思考等级，请重新选择。"
			}
			if len(v.Steps) > 0 {
				v.Summary = "部分任务未完成。请查看各步骤的状态和已经收回的结果。"
			}
		case completed:
			v.Phase, v.Summary = task.Succeeded, "任务已完成，结果和审批记录见下方。"
		case answer != "":
			v.Phase, v.Summary = task.Succeeded, answer
		default:
			v.Phase, v.Summary = task.Failed, "没有收到可用的结果。"
		}
		return w.Add(reply(*v, dialogue.Final, v.Summary, v.RunID+":final"), nil)
	})
}

// saveStep 由执行回调串行提交本节点快照，其他节点使用独立事务更新各自结果。
func (s *Service) saveStep(ctx context.Context, r task.Record, step task.Step, phase graph.Phase) error {
	return s.update(ctx, r.ID, r.RunID, func(w *dialogue.Writer, v *task.Record) error {
		for i, old := range v.Steps {
			if old.ID != step.ID {
				continue
			}
			if old.Question != "" && old.Question != step.Question {
				if err := w.Question(*v, old, false); err != nil {
					return err
				}
			}
			if step.Question != "" && old.Question != step.Question {
				if err := w.Question(*v, step, true); err != nil {
					return err
				}
			}
			v.Steps[i] = step
			if v.Phase == task.Running || v.Phase == task.Waiting || v.Phase == task.Queued {
				v.Phase, v.Reason = task.Running, ""
				waiting, running, prompt := false, false, false
				for _, item := range v.Steps {
					if item.Phase == task.Running {
						running = true
					}
					if item.Phase == task.Waiting {
						waiting = true
						prompt = prompt || item.Question != ""
					}
				}
				if waiting && !running {
					v.Phase, v.Reason = task.Waiting, task.Input
					if !prompt {
						v.Reason = task.Capacity
					}
				}
			}
			if phase != graph.Running {
				if err := w.Node(*v, step, phase); err != nil {
					return err
				}
			}
			prefs, err := w.Preferences(v.Scope)
			if err != nil {
				return err
			}
			now := time.Now().UnixMilli()
			if text := feedback.Milestone(*v, prefs, step, now); text != "" {
				return s.milestone(ctx, w, v, prefs, step, text)
			}
			return nil
		}
		return task.ErrConflict
	})
}
