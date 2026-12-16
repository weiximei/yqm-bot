package orchestration

import (
	"context"
	"path"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/mainbot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/filereference"
)

// Scope 在读取、发送和事件重连前核对真实会话归属。
func (s *Service) Scope(ctx context.Context, scope string) (*task.Target, error) {
	if scope == dialogue.Main {
		return nil, nil
	}
	domain, rest, _ := strings.Cut(scope, ":")
	owner, thread, _ := strings.Cut(rest, ":")
	if !conversation.ValidID(owner) {
		return nil, dialogue.ErrMissing
	}
	target := task.Target{Owner: owner, Conversation: thread}
	switch domain {
	case "agent":
		if thread != "" {
			return nil, dialogue.ErrMissing
		}
		target.Kind = task.Agent
	case "bot":
		if thread == "" {
			return nil, dialogue.ErrMissing
		}
		item, err := s.library.Detail(ctx, owner)
		if err != nil {
			return nil, dialogue.ErrMissing
		}
		target.Kind = task.Bot
		if item.Kind == bot.KindGroup {
			target.Kind = task.Group
		}
	default:
		return nil, dialogue.ErrMissing
	}
	if _, err := s.target(ctx, target); err != nil {
		return nil, dialogue.ErrMissing
	}
	return &target, nil
}

// Snapshot 读取已核验作用域的一页消息。仅在主对话读回时兼容旧版误存的规划结果。
//
//	page, err := service.Snapshot(ctx, dialogue.Main, 0)
func (s *Service) Snapshot(ctx context.Context, scope string, before int64) (dialogue.Page, error) {
	page, err := s.Repo.Snapshot(ctx, scope, before)
	if err != nil || scope != dialogue.Main {
		return page, err
	}
	for i, message := range page.Messages {
		if message.Kind == dialogue.Final {
			page.Messages[i].Text = mainbot.HistoricalReply(message.Text)
		}
	}
	for i, item := range page.Tasks {
		page.Tasks[i].Summary = mainbot.HistoricalReply(item.Summary)
	}
	return page, nil
}

// ProjectFile 仅允许选中会话已登记目录下经服务核验的不可变版本。
func (s *Service) ProjectFile(ctx context.Context, scope, id, workspace, relative, version string) (dialogue.Attachment, error) {
	t, err := s.Scope(ctx, scope)
	if err != nil || t == nil || version == "" {
		return dialogue.Attachment{}, dialogue.ErrMissing
	}
	var root filereference.Workspace
	if t.Kind == task.Agent {
		root, err = s.agents.FileWorkspace(ctx, t.Owner)
	} else {
		root, err = s.chat.FileWorkspace(ctx, t.Owner, t.Conversation, "")
	}
	if err != nil {
		return dialogue.Attachment{}, err
	}
	file, err := filereference.Read(ctx, root, workspace, relative, "", func(_ string, media string, size int) bool { return media == "text/plain" && size <= 80000 })
	if err != nil || file.Revision != version {
		return dialogue.Attachment{}, dialogue.ErrFile
	}
	return s.Repo.Stage(ctx, scope, id, path.Base(relative), file.Data)
}

// Preferences 读取或更新一个会话的发言偏好。
func (s *Service) Preferences(ctx context.Context, scope, id string, p *persona.Preferences) (persona.Preferences, error) {
	if p != nil {
		if !conversation.ValidID(id) || !p.Valid() {
			return persona.Preferences{}, conversation.ErrInput
		}
		digest, err := dialogue.Fingerprint(p)
		if err != nil {
			return persona.Preferences{}, err
		}
		if _, _, err = s.Repo.Accept(ctx, scope, id, digest, func(w *dialogue.Writer, _ *dialogue.Result) error { return w.SetPreferences(scope, *p) }); err != nil {
			return persona.Preferences{}, err
		}
		s.notify()
	}
	var saved persona.Preferences
	err := s.Repo.Write(ctx, func(w *dialogue.Writer) error {
		var err error
		saved, err = w.Preferences(scope)
		return err
	})
	return saved, err
}
