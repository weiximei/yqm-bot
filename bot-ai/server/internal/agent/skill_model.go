package agent

import (
	"context"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// StreamDraft 在独立临时会话中使用指定 Agent 连接的默认文本策略和共享并发额度。
// 调用方传入已校验的系统指令与任务历史，取消后由适配器关闭临时会话。
//
//	err := agents.StreamDraft(ctx, ai.ProviderCodex, connectionID, messages, onText)
func (service *Service) StreamDraft(ctx context.Context, provider ai.Provider, connectionID string, messages []ai.Text, onText func(string) error) error {
	if connectionID != "" && !conversation.ValidID(connectionID) {
		return conversation.ErrInput
	}
	release, ok := service.budget.TryAcquire()
	if !ok {
		return conversation.ErrBusy
	}
	defer release()
	resolved, err := service.runtime.Resolve(ctx, service.repository.db, aiprofile.Selection{Provider: provider, ID: connectionID}, ai.AccessRestricted)
	if err != nil {
		return err
	}
	return resolved.Model.Stream(ctx, messages, onText)
}
