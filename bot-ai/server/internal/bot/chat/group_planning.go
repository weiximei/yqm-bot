package chat

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/group"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// groupPlanLimit 限制负责人等待空闲席位和生成答复的总时间。
const groupPlanLimit = 45 * time.Second

// planGroup 使用工作台默认连接完成协调。请求与模型均在写事务外准备，已选择会话随后随分工再次校验。
func (chat *ChatService) planGroup(ctx context.Context, botID string, input *TurnInput) (group.Decision, error) {
	reader := chat.repository.read()
	duplicate, err := reader.hasTurn(ctx, input.ID)
	if err != nil {
		return group.Decision{}, err
	}
	if duplicate {
		return group.Decision{}, ErrChatDuplicate
	}
	owner, err := reader.profile(ctx, botID)
	if err != nil {
		return group.Decision{}, err
	}
	if owner.kind != bot.KindGroup || input.ResultRequested || input.Preferences != nil || input.Runtime != nil {
		return group.Decision{}, fmt.Errorf("%w: 此操作仅支持群聊自动分配", bot.ErrInput)
	}
	thread, err := findChatConversation(ctx, reader.db, botID, input.ConversationID)
	if err != nil {
		return group.Decision{}, err
	}
	input.ConversationID = thread
	request, err := chat.groupPlanningRequest(ctx, reader, owner, *input)
	if err != nil {
		return group.Decision{}, err
	}
	model, err := chat.runtime.Resolve(ctx, reader.db, aiprofile.Selection{}, ai.AccessConfigured)
	if errors.Is(err, ai.ErrUnavailable) {
		return group.Decision{Phase: conversation.GroupNeedsMember, Reply: "群负责人的模型连接暂不可用。你可以检查默认 AI 连接，或直接 @ 成员接手。"}, nil
	}
	if err != nil {
		return group.Decision{}, err
	}
	planCtx, cancel := context.WithTimeout(ctx, groupPlanLimit)
	defer cancel()
	release, err := chat.budget.Acquire(planCtx)
	if err == nil {
		defer release()
		var decision group.Decision
		decision, err = group.Plan(planCtx, model.Model, request)
		if err == nil && ctx.Err() == nil {
			decision.Coordinator = conversation.FeedbackStart{Provider: model.Provider, ConnectionID: model.ID, Revision: model.Revision}
			return decision, nil
		}
	}
	if ctx.Err() != nil {
		return group.Decision{}, ctx.Err()
	}
	return group.Decision{Phase: conversation.GroupNeedsMember, Reply: "群负责人这次没能生成答复。你可以再试一次，或直接 @ 成员接手。"}, nil
}

// groupPlanningRequest 只准备同群公开消息和成员用途，独立会话指令、工具和工作目录不进入负责人调用。
func (chat *ChatService) groupPlanningRequest(ctx context.Context, reader chatReader, owner chatProfile, input TurnInput) (group.Request, error) {
	request := group.Request{Message: input.Text, HasImages: len(input.ImageIDs) > 0, Reassign: input.GroupSourceID != ""}
	before, quoteID := int64(math.MaxInt64), input.QuotedMessageID
	if request.Reassign {
		source, err := reader.groupSource(ctx, owner.speaker.ID, input.ConversationID, input.GroupSourceID, "")
		if err != nil {
			return group.Request{}, err
		}
		request.Message, quoteID, before = source.text, source.quoteID, source.sequence
		if source.remaining != "" {
			request.Message = source.remaining
		}
	}
	settings, err := reader.settings(ctx, owner.speaker.ID, input.ConversationID)
	if err != nil {
		return group.Request{}, err
	}
	if settings.Context && input.ConversationID != "" && (chat.resources == nil || !chat.resources.Memory.Temporary(ctx)) {
		history, err := reader.priorMessages(ctx, input.ConversationID, 0, before, quoteID)
		if err != nil {
			return group.Request{}, err
		}
		request.History = chatContext(history, bot.KindGroup)
	}
	if quoteID != "" {
		quote, err := reader.quotedText(ctx, input.ConversationID, quoteID, before)
		if err != nil {
			return group.Request{}, err
		}
		request.Quote = quote.author + "：" + quote.body
	}
	members, err := resolveReplyBots(ctx, reader, owner, nil, ChatAudienceAll)
	if err != nil {
		return group.Request{}, err
	}
	for _, member := range members {
		model, _, err := chat.profileModel(ctx, reader, member)
		if err != nil && !errors.Is(err, ai.ErrUnavailable) {
			return group.Request{}, err
		}
		request.Members = append(request.Members, group.Member{
			ID: member.speaker.ID, Name: member.speaker.Name, Purpose: member.purpose, Available: err == nil && model != nil,
		})
	}
	return request, nil
}
