package chat

import (
	"context"
	"fmt"
	"slices"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// AIConnection 表示一个固定品牌在本机的可用性和已保存的启停状态。
type AIConnection struct {
	// Provider 是 Web 和原有 Bot 记录共用的品牌身份。
	Provider ai.Provider `json:"provider"`
	// Mode 缺失时表示服务启动时没有发现连接。
	Mode ai.Mode `json:"mode"`
	// Enabled 表示用户启用且本机确实存在适配器。
	Enabled bool `json:"enabled"`
}

// AIConnections 是公共 AI 连接总览及用于并发写入校验的修订。
type AIConnections struct {
	// DefaultProvider 是当前可用于新会话的首选工具，全部停用时为空。
	DefaultProvider ai.Provider `json:"defaultProvider"`
	// Version 为存储的启停与默认变更版本，旧库中为零。
	Version int64 `json:"version"`
	// Connections 包含所有可配置的固定品牌及客观状态。
	Connections []AIConnection `json:"connections"`
}

// AIConnectionUpdate 表示用户明确请求修改一项工作台连接设置。
type AIConnectionUpdate struct {
	// Provider 指向固定品牌。
	Provider ai.Provider `json:"provider"`
	// Version 是最近从 Go 读取的连接总览修订。
	Version int64 `json:"version"`
	// Enabled 非空时更新连接的启用状态。
	Enabled *bool `json:"enabled"`
	// MakeDefault 为真时保存该品牌为新建会话默认值。
	MakeDefault bool `json:"makeDefault"`
}

// AIConnections 读取连接的真实配置状态、启停和新会话默认值。
//
//	connections, err := chat.AIConnections(ctx)
func (chat *ChatService) AIConnections(ctx context.Context) (AIConnections, error) {
	policy, version, err := chat.repository.read().connectionPolicy(ctx)
	return chat.connectionView(policy, version), err
}

// RuntimeChoices 返回同一权限下可用的连接，首项为公共默认。供全局设置和工作台选择器使用。
func (chat *ChatService) RuntimeChoices(ctx context.Context, access ai.ExecutionAccess) ([]aiprofile.Choice, error) {
	return chat.runtime.Choices(ctx, chat.repository.read().db, access)
}

// connectionView 在没有有效首选工具时按固定顺序选用已启用的品牌。
func (chat *ChatService) connectionView(policy ai.ConnectionPolicy, version int64) AIConnections {
	view := AIConnections{Version: version}
	for _, provider := range ai.Providers() {
		entry := AIConnection{Provider: provider}
		if model := chat.connection(provider); model != nil {
			entry.Mode = model.Mode()
			entry.Enabled = policy.Enabled(provider)
		}
		if entry.Enabled && (view.DefaultProvider == "" || provider == policy.Default) {
			view.DefaultProvider = provider
		}
		view.Connections = append(view.Connections, entry)
	}
	return view
}

// SaveAIConnection 应用明确的启停或默认变更。只允许启用本机固定配置中的真实工具。
func (chat *ChatService) SaveAIConnection(ctx context.Context, input AIConnectionUpdate) (AIConnections, error) {
	var view AIConnections
	toggle := input.Enabled != nil
	if !ai.ValidProvider(input.Provider) || toggle == input.MakeDefault || input.Version < 0 {
		return view, bot.ErrInput
	}
	if chat.connection(input.Provider) == nil {
		return view, fmt.Errorf("%w: 请先配置该工具的本机连接", bot.ErrInput)
	}
	err := chat.repository.write(ctx, func(tx chatTransaction) error {
		policy, version, err := tx.reader.connectionPolicy(ctx)
		if err != nil {
			return err
		}
		if version != input.Version {
			return ErrWorkbenchSettingsConflict
		}
		changed := false
		if input.MakeDefault {
			if !policy.Enabled(input.Provider) {
				return fmt.Errorf("%w: 请先启用该连接", bot.ErrInput)
			}
			changed = policy.Default != input.Provider
			policy.Default = input.Provider
		} else if *input.Enabled != policy.Enabled(input.Provider) {
			changed = true
			if *input.Enabled {
				policy.Disabled = slices.DeleteFunc(policy.Disabled, func(provider ai.Provider) bool { return provider == input.Provider })
			} else {
				policy.Disabled = append(policy.Disabled, input.Provider)
				if policy.Default == input.Provider {
					policy.Default = ""
				}
			}
		}
		if changed {
			if err := tx.saveConnectionPolicy(ctx, version, policy); err != nil {
				return err
			}
			version++
		}
		view = chat.connectionView(policy, version)
		return nil
	})
	return view, err
}

// connectionPolicy 读取工作台共用配置，允许在接纳事务内获得明确快照。
func (reader chatReader) connectionPolicy(ctx context.Context) (ai.ConnectionPolicy, int64, error) {
	return storage.ReadConnectionPolicy(ctx, reader.db)
}

// saveConnectionPolicy 写入已校验的启停和默认工具。
func (tx chatTransaction) saveConnectionPolicy(ctx context.Context, version int64, policy ai.ConnectionPolicy) error {
	return storage.SaveConnectionPolicy(ctx, tx.sql, version, policy)
}
