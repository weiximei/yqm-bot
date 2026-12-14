package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
)

// canUseWorkspace 仅在本机 CLI 文本策略具备工作目录接口时启用目录。
func (chat *ChatService) canUseWorkspace(ctx context.Context, reader chatReader, owner chatProfile) (bool, error) {
	model, _, err := chat.profileModel(ctx, reader, owner)
	if errors.Is(err, ai.ErrUnavailable) {
		return false, nil
	}
	return adapter.HasWorkspace(model), err
}

// settingsView 根据当前连接与会话归属构造侧栏显示数据。
func (chat *ChatService) settingsView(ctx context.Context, reader chatReader, owner chatProfile, conversationID string, record chatsettings.Record) (chatsettings.ConversationSettingsView, error) {
	view := chatsettings.ConversationSettingsView{ConversationID: conversationID, Version: record.Version,
		Settings: record.ConversationSettings, Workspaces: []chatsettings.WorkspaceChoice{}, RestrictedTools: owner.kind == bot.KindGroup}
	if owner.kind == bot.KindGroup {
		owner.provider = bot.ProviderCodex
	}
	model, _, err := chat.profileModel(ctx, reader, owner)
	if errors.Is(err, ai.ErrUnavailable) || (err == nil && model == nil) {
		return view, nil
	}
	if err != nil {
		return view, err
	}
	view.Mode, view.Model = model.Mode(), model.Name()
	view.LocalWorkspace = adapter.HasWorkspace(model)
	view.RestrictedTools = view.RestrictedTools || adapter.SupportsRestrictedTools(model)
	if view.LocalWorkspace && owner.kind == bot.KindAssistant {
		options, err := reader.workspaceChoices(ctx)
		if err != nil {
			return view, err
		}
		view.Workspaces = options
	}
	return view, nil
}

// ConversationSettings 读取当前会话偏好与连接能力。空会话地址只读默认设置。
//
//	view, err := chat.ConversationSettings(ctx, botID, conversationID)
func (chat *ChatService) ConversationSettings(ctx context.Context, botID, conversationID string) (chatsettings.ConversationSettingsView, error) {
	reader := chat.repository.read()
	owner, err := reader.profile(ctx, botID)
	if err != nil {
		return chatsettings.ConversationSettingsView{}, err
	}
	record, err := reader.settings(ctx, botID, conversationID)
	if err != nil {
		return chatsettings.ConversationSettingsView{}, err
	}
	return chat.settingsView(ctx, reader, owner, conversationID, record)
}

// SaveSettings 校验并原子保存本会话设置，不修改 Bot 默认配置。
// 已打开的旧版本会被拒绝；尚无任何会话时可随保存创建空会话。
//
//	result, err := chat.SaveSettings(ctx, botID, update)
func (chat *ChatService) SaveSettings(ctx context.Context, botID string, input chatsettings.SaveConversationSettings) (chatsettings.ConversationSettingsView, error) {
	var view chatsettings.ConversationSettingsView
	value := input.Settings
	if !chatsettings.ValidStyle(value.Style) || !chatsettings.ValidFileAccess(value.FileAccess) ||
		displaytext.Length(value.Instructions) > 20_000 || strings.ContainsRune(value.Instructions, 0) ||
		displaytext.Length(value.Directory) > 2000 || len(input.ConversationID) > 128 || input.Version < 0 {
		return view, fmt.Errorf("%w: 请检查回复风格、指令、目录和文件访问", bot.ErrInput)
	}
	verified := ""
	reader := chat.repository.read()
	owner, err := reader.profile(ctx, botID)
	if err != nil {
		return view, err
	}
	local, err := chat.canUseWorkspace(ctx, reader, owner)
	if err != nil {
		return view, err
	}
	if value.Directory != "" && owner.kind == bot.KindAssistant && local {
		// 查询授权范围后再检查磁盘，防止未登记的路径触发本机文件系统访问。
		options, err := reader.workspaceChoices(ctx)
		if err != nil {
			return view, err
		}
		if !chatsettings.HasWorkspace(options, value.Directory) {
			return view, fmt.Errorf("%w: 请选择已登记的工作目录", bot.ErrInput)
		}
		verified, err = ai.WorkspacePath(value.Directory)
		if err != nil {
			return view, fmt.Errorf("%w: %s", bot.ErrInput, err.Error())
		}
	}
	err = chat.repository.write(ctx, func(tx chatTransaction) error {
		owner, err := tx.reader.profile(ctx, botID)
		if err != nil {
			return err
		}
		if owner.kind != bot.KindAssistant && value.Directory != "" {
			return fmt.Errorf("%w: 群成员使用各自的工作目录", bot.ErrInput)
		}
		if input.ConversationID == "" {
			exists, err := tx.hasConversation(ctx, botID)
			if err != nil {
				return err
			}
			if exists {
				return fmt.Errorf("%w：首个会话已建立，请刷新页面", chatsettings.ErrConflict)
			}
			if input.Version != 0 {
				return chatsettings.ErrConflict
			}
			input.ConversationID, err = tx.conversation(ctx, botID, "", owner.revision, time.Now().UnixMilli())
			if err != nil {
				return err
			}
		}
		current, err := tx.reader.settings(ctx, botID, input.ConversationID)
		if err != nil {
			return err
		}
		if current.Version != input.Version {
			return chatsettings.ErrConflict
		}
		if value.Directory != "" {
			local, err := chat.canUseWorkspace(ctx, tx.reader, owner)
			if err != nil {
				return err
			}
			if local {
				options, err := tx.reader.workspaceChoices(ctx)
				if err != nil {
					return err
				}
				if !chatsettings.HasWorkspace(options, value.Directory) {
					return fmt.Errorf("%w: 工作目录已从配置移除", bot.ErrInput)
				}
			} else if value.Directory == current.Directory {
				verified = current.VerifiedDirectory
			} else {
				return fmt.Errorf("%w: 当前连接不支持本机工作目录", bot.ErrInput)
			}
		}
		next := chatsettings.Persisted{ConversationSettings: value, VerifiedDirectory: verified}
		if current.Version != 0 && next == current.Persisted {
			view, err = chat.settingsView(ctx, tx.reader, owner, input.ConversationID, current)
			return err
		}
		version := current.Version + 1
		if err := chatsettings.Save(ctx, tx.sql, input.ConversationID, next, version); err != nil {
			return err
		}
		view, err = chat.settingsView(ctx, tx.reader, owner, input.ConversationID, chatsettings.Record{Persisted: next, Version: version})
		return err
	})
	return view, err
}

// applySettings 将有权限的最新会话偏好绑定到各自的回复快照。
// 原生工具策略也适用于未保存偏好的会话。HTTP 不会收到本机目录。
func (chat *ChatService) applySettings(ctx context.Context, tx chatTransaction, snapshot *chatSnapshot, actors []chatProfile, settings chatsettings.Record) error {
	for index := range snapshot.replies {
		snapshot.replies[index].fileAccess = settings.FileAccess
	}
	if settings.Version == 0 {
		return nil
	}
	local := adapter.HasWorkspace(snapshot.model)
	if local && settings.Directory != "" {
		options, err := tx.reader.workspaceChoices(ctx)
		if err != nil {
			return err
		}
		if !chatsettings.HasWorkspace(options, settings.Directory) {
			return fmt.Errorf("%w: 工作目录已从配置移除，请重新选择", bot.ErrInput)
		}
	}
	for index, actor := range actors {
		reply := &snapshot.replies[index]
		reply.instructions = chatsettings.SupplementInstructions(reply.instructions, settings.ConversationSettings)
		if adapter.HasWorkspace(reply.model) {
			reply.directory = actor.directory
			if settings.Directory != "" {
				reply.directory, reply.verifiedDirectory = settings.Directory, settings.VerifiedDirectory
			}
		}
	}
	return nil
}
