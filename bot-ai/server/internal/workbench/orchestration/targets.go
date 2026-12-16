package orchestration

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// choices 仅对明确的领域提及提供选择，防止将重名或未指定的任务送往其他项目。
func (s *Service) choices(ctx context.Context, text string) ([]task.Choice, error) {
	var targets []task.Choice
	switch {
	case strings.HasPrefix(text, "@Agent "), strings.HasPrefix(text, "@新Agent "):
		fresh := strings.HasPrefix(text, "@新Agent ")
		sessions, err := s.agents.Sessions(ctx)
		if err != nil {
			return nil, err
		}
		for _, item := range sessions {
			if item.Archived || item.Kind != conversation.AgentSessionChat {
				continue
			}
			choice := task.Choice{Label: fmt.Sprintf("%s · %s · %.8s", item.Title, item.Provider, item.ID), Target: task.Target{Kind: task.Agent, Owner: item.ID, Conversation: item.ID}}
			if fresh {
				choice.Target.Conversation, choice.Target.New = "", true
				choice.Label = "沿用项目和连接新建 · " + choice.Label
			}
			targets = append(targets, choice)
		}
	case strings.HasPrefix(text, "@群聊 "), strings.HasPrefix(text, "@Bot "):
		groups := strings.HasPrefix(text, "@群聊 ")
		items, err := s.library.List(ctx, catalog.Query{})
		if err != nil {
			return nil, err
		}
		for _, item := range items.Catalog {
			if (item.Kind == bot.KindGroup) != groups {
				continue
			}
			kind := task.Bot
			if groups {
				kind = task.Group
			}
			targets = append(targets, task.Choice{Label: item.Name, Target: task.Target{Kind: kind, Owner: item.ID}})
		}
	default:
		return nil, nil
	}
	if len(targets) == 0 {
		return nil, conversation.ErrInput
	}
	return targets, nil
}

// Adoption 描述尚可接管的活动轮次，排除原对话内容、回答和文件。
type Adoption struct {
	// Turn 为原轮次的真实标识。
	Turn string `json:"turnId"`
	// Choice 限制目标和显示名称。
	task.Choice
}

// Adoptable 枚举本机当前可接管的原生流。仅返回可访问、仍在执行且没有管理者的轮次。
func (s *Service) Adoptable(ctx context.Context) ([]Adoption, error) {
	keys := append(s.streams.Active(conversation.StreamBot), s.streams.Active(conversation.StreamAgent)...)
	items := make([]Adoption, 0, len(keys))
	for _, key := range keys {
		origin, err := s.Repo.Read(ctx, key.ID)
		if errors.Is(err, dialogue.ErrMissing) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !origin.Direct || !origin.Live() || origin.StopIntent || len(origin.Steps) != 1 {
			continue
		}
		step := origin.Steps[0]
		if streamKey(step) != key {
			continue
		}
		bound, err := s.Repo.Bound(ctx, step)
		if err != nil {
			return nil, err
		}
		if bound {
			continue
		}
		target := task.Target{Kind: step.Kind, Owner: key.Owner, Conversation: step.ConversationID}
		if target.Kind == task.Agent {
			target.Conversation = key.Owner
		}
		name, err := s.target(ctx, target)
		if errors.Is(err, conversation.ErrInput) || errors.Is(err, dialogue.ErrMissing) || errors.Is(err, conversation.ErrMissing) {
			continue
		}
		if err != nil {
			return nil, err
		}
		items = append(items, Adoption{Turn: key.ID, Choice: task.Choice{Target: target, Label: fmt.Sprintf("%s · %.8s", name, key.ID)}})
	}
	slices.SortFunc(items, func(a, b Adoption) int { return strings.Compare(a.Label, b.Label) })
	return items, nil
}

// SkillTargets 返回可显式派发的执行者，群成员分别展示，避免默认广播。
func (s *Service) SkillTargets(ctx context.Context) ([]task.Choice, error) {
	list, err := s.library.List(ctx, catalog.Query{})
	if err != nil {
		return nil, err
	}
	labels := map[string]string{}
	for _, item := range list.Catalog {
		if item.Kind == bot.KindAssistant {
			labels[item.ID] = item.Name
		}
	}
	out := []task.Choice{}
	for _, item := range list.Catalog {
		if item.Kind == bot.KindGroup {
			for _, id := range item.Members {
				if labels[id] != "" {
					out = append(out, task.Choice{Label: item.Name + " · " + labels[id], Target: task.Target{Kind: task.Group, Owner: item.ID, Members: []string{id}}})
				}
			}
		} else {
			out = append(out, task.Choice{Label: item.Name, Target: task.Target{Kind: task.Bot, Owner: item.ID}})
		}
	}
	sessions, err := s.agents.Sessions(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range sessions {
		if !a.Archived && a.Kind == conversation.AgentSessionChat {
			out = append(out, task.Choice{Label: fmt.Sprintf("%s · %s · %.8s", a.Title, a.Provider, a.ID), Target: task.Target{Kind: task.Agent, Owner: a.ID, Conversation: a.ID}})
		}
	}
	return out, nil
}
