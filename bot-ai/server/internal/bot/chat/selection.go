package chat

import (
	"context"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/center"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
)

// SkillCenter 供主对话复用已装配的服务，旧宿主未配置时为空。
func (chat *ChatService) SkillCenter() *center.Service {
	if chat == nil || chat.resources == nil {
		return nil
	}
	return chat.resources.Center
}

// SkillTarget 重读成员、目录和连接，拒绝借用其他项目身份。
func (chat *ChatService) SkillTarget(ctx context.Context, t contract.Target) (contract.Target, error) {
	reader := chat.repository.read()
	owner, err := reader.profile(ctx, t.Owner)
	if err != nil {
		return t, err
	}
	var targets []string
	if t.Member != "" {
		targets = []string{t.Member}
	}
	actors, err := resolveReplyBots(ctx, reader, owner, targets, "")
	if err != nil {
		return t, err
	}
	actor := actors[0]
	t.Connection = actor.connectionID
	if t.Connection == "" {
		t.Connection = string(actor.provider)
	}
	dir, err := reader.skillDirectory(ctx, SkillContext{OwnerID: t.Owner, BotID: actor.speaker.ID, ConversationID: t.Conversation})
	if err != nil {
		return t, err
	}
	t.Workspace = ""
	if dir != "" {
		t.Workspace, err = resourceWorkspace(ctx, reader.db, dir)

	}
	return t, err
}

// resolveSelection 在分工和排队之前锁定选择。旧群快捷词必须只有一个明确接收者。
func (chat *ChatService) resolveSelection(ctx context.Context, id string, input *TurnInput, targets []string) error {
	c := chat.SkillCenter()
	if input.RetryReplyID != "" && c != nil {
		previous, err := c.Uses(ctx, strings.TrimSuffix(input.RetryReplyID, ":assistant"))
		if err != nil {
			return err
		}
		if len(previous) > 0 {
			if input.SkillSelection != nil || previous[0].Target.Owner != id || previous[0].Target.Conversation != input.ConversationID {
				return bot.ErrInput
			}
			input.SkillSelection = &contract.Selection{Mode: contract.Explicit, Items: []contract.Ref{previous[0].Ref}, Targets: []contract.Target{previous[0].Target}}
			return nil
		}
	}
	if input.SkillSelection == nil && (input.Dispatched || !contract.Qualified(strings.TrimSpace(input.Text))) {
		return nil
	}
	if c == nil || input.GroupSourceID != "" || input.Audience == ChatAudienceAuto {
		return bot.ErrInput
	}
	t := contract.Target{Owner: id, Conversation: input.ConversationID}
	if input.Audience == ChatAudienceAll {
		reader := chat.repository.read()
		owner, err := reader.profile(ctx, id)
		if err != nil {
			return err
		}
		actors, err := resolveReplyBots(ctx, reader, owner, nil, ChatAudienceAll)
		if err != nil {
			return err
		}
		for _, a := range actors {
			targets = append(targets, a.speaker.ID)
		}
		// 使用显式成员列表冻结预检受众，新增成员不获得本轮任务。
		input.MemberIDs = targets
	}
	if input.Dispatched {
		return nil
	}
	var selection *contract.Selection
	var err error
	if len(targets) > 0 {
		selection, err = c.ResolveGroup(ctx, t, targets, input.Text, input.SkillSelection)
	} else {
		selection, err = c.Resolve(ctx, t, input.Text, input.SkillSelection)
	}
	if err != nil {
		return err
	}
	input.SkillSelection = selection
	return nil
}

// SelectMCP 复用受理前身份解析。主任务不得在未指定接收者时取得平台许可。
func (chat *ChatService) SelectMCP(ctx context.Context, t contract.Target, members []string, text string, sel *policy.Selection, skill *contract.Selection) (*policy.Selection, error) {
	return chat.resources.Select(ctx, t, members, text, sel, skill)
}

// MCPTarget 在常规业务范围之外识别受限文本和未登记目录，不按空项目继承。
func (chat *ChatService) MCPTarget(ctx context.Context, t contract.Target) (contract.Target, error) {
	actual, err := chat.SkillTarget(ctx, t)
	if err != nil {
		return actual, err
	}
	reader := chat.repository.read()
	settings, err := reader.settings(ctx, t.Owner, t.Conversation)
	if err != nil {
		return actual, err
	}
	if settings.FileAccess == chatsettings.FileAccessReadOnly {
		actual.Connection = ""
	}
	if actual.Workspace == "" {
		actor := t.Owner
		if t.Member != "" {
			actor = t.Member
		}
		dir, err := reader.skillDirectory(ctx, SkillContext{OwnerID: t.Owner, BotID: actor, ConversationID: t.Conversation})
		if err != nil {
			return actual, err
		}
		if dir != "" {
			actual.Workspace = policy.Unregistered
		}
	}
	return actual, nil
}
