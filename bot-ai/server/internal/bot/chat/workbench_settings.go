package chat

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// modelID 允许常见兼容模型标识中的命名空间和版本分隔符。
var modelID = regexp.MustCompile(`^[a-zA-Z0-9_./:@-]{0,160}$`)

// ErrWorkbenchSettingsConflict 表示公共设置已被其他窗口改动，或连接已切换。
var ErrWorkbenchSettingsConflict = conversation.ErrSettingsConflict

// AIPreferencesView 输出可供 Web 展示的连接配置和已保存偏好。
type AIPreferencesView struct {
	// Mode 是启动时启用的连接模式，空串表示不可用。
	Mode ai.Mode `json:"mode"`
	// DefaultModel 是启动配置的模型，空串表示使用工具默认。
	DefaultModel string `json:"defaultModel"`
	// Version 是当前模式的偏好版本，未保存时为 0。
	Version int64 `json:"version"`
	// Preferences 是已保存的模型和推理偏好。
	Preferences ai.Preferences `json:"preferences"`
}

// AIPreferences 读取当前连接与已有默认模型设置，不主动发出模型请求。
//
//	view, err := chat.AIPreferences(ctx)
func (chat *ChatService) AIPreferences(ctx context.Context, providers ...bot.Provider) (AIPreferencesView, error) {
	return chat.readAIPreferences(ctx, chat.repository.read(), connectionProvider(providers))
}

// CheckAI 对服务启动时选择的连接执行只读检查。
//
//	status := chat.CheckAI(ctx)
func (chat *ChatService) CheckAI(ctx context.Context, providers ...bot.Provider) adapter.DiagnosticView {
	wait, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	select {
	case chat.diagnostics <- struct{}{}:
		defer func() { <-chat.diagnostics }()
	case <-wait.Done():
		return adapter.DiagnosticView{Status: adapter.DiagnosticCheckFailed, CheckedAt: time.Now().UTC()}
	}
	return adapter.Check(ctx, chat.connection(connectionProvider(providers)))
}

// AICatalog 读取固定 ACP 连接公开的模型和指定模型的思考等级，不发送用户消息。
//
//	choices, err := chat.AICatalog(ctx, ai.ProviderClaude, "", true)
func (chat *ChatService) AICatalog(ctx context.Context, provider bot.Provider, model string, allModels bool) (ai.Catalog, error) {
	if !ai.ValidProvider(provider) || !validModelID(ai.ModeACP, model) {
		return ai.Catalog{}, bot.ErrInput
	}
	if allModels {
		configured, err := chat.inspectableConnection(ctx, provider, "", false)
		if err != nil {
			return ai.Catalog{}, err
		}
		release, err := chat.reserveInspection(true)
		if err != nil {
			return ai.Catalog{}, err
		}
		defer release()
		view, err := adapter.InspectAllOptions(ctx, configured, ai.Preferences{Model: model})
		if err != nil {
			return view, fmt.Errorf("无法读取模型列表。%w", ai.ErrUnavailable)
		}
		return view, nil
	}
	return chat.inspectAI(ctx, provider, ai.Preferences{Model: model})
}

// inspectAI 限制诊断子进程数量，并向浏览器映射不含凭据的失败原因。
func (chat *ChatService) inspectAI(ctx context.Context, provider bot.Provider, preferences ai.Preferences) (ai.Catalog, error) {
	model := chat.connection(provider)
	if model == nil {
		return ai.Catalog{}, ai.ErrUnavailable
	}
	select {
	case chat.inspections <- struct{}{}:
		defer func() { <-chat.inspections }()
	default:
		return ai.Catalog{}, fmt.Errorf("%w: 有模型目录正在读取，请稍后重试", ErrChatBusy)
	}
	options, err := adapter.InspectOptions(ctx, model, preferences)
	if errors.Is(err, ai.ErrUnsupportedOption) {
		return options, fmt.Errorf("%w: %s", bot.ErrInput, err)
	}
	if err != nil {
		return options, fmt.Errorf("无法读取模型列表。%w", ai.ErrUnavailable)
	}
	return options, nil
}

// connectionProvider 保留旧客户端默认 Codex 的行为。
func connectionProvider(providers []bot.Provider) bot.Provider {
	if len(providers) > 0 {
		return providers[0]
	}
	return bot.ProviderCodex
}

// readAIPreferences 在发送受理或公共设置读取时返回稳定连接配置。
func (chat *ChatService) readAIPreferences(ctx context.Context, reader chatReader, provider bot.Provider) (AIPreferencesView, error) {
	return chat.readModelPreferences(ctx, reader, provider, chat.connection(provider))
}

// readModelPreferences 读取品牌和接入方式配套的偏好，分离显式 HTTP 和 ACP。
func (chat *ChatService) readModelPreferences(ctx context.Context, reader chatReader, provider bot.Provider, model ai.Model) (AIPreferencesView, error) {
	var view AIPreferencesView
	if model == nil {
		return view, nil
	}
	view.Mode, view.DefaultModel = model.Mode(), model.Name()
	if _, ok := model.(ai.ConfigurableModel); !ok {
		return view, nil
	}
	var err error
	view.Preferences, view.Version, err = chat.runtime.BuiltinPreferences(ctx, reader.db, provider, view.Mode)
	return view, err
}

// SaveAIPreferences 校验当前服务连接的模型偏好，再保存并返回确认版本。
// HTTP 使用原有固定出口，网页不会修改凭据、执行命令或连接地址。
//
//	view, err := chat.SaveAIPreferences(ctx, view.Mode, view.Version, ai.Preferences{Model: "gpt-5"})
func (chat *ChatService) SaveAIPreferences(ctx context.Context, mode ai.Mode, version int64, preferences ai.Preferences, providers ...bot.Provider) (AIPreferencesView, error) {
	var view AIPreferencesView
	provider := connectionProvider(providers)
	model, configurable := chat.connection(provider).(ai.ConfigurableModel)
	if !configurable || model.Mode() != mode {
		return view, ErrWorkbenchSettingsConflict
	}
	preferences.Model = strings.TrimSpace(preferences.Model)
	if !validModelID(mode, preferences.Model) || !validEffort(mode, preferences.Effort) {
		return view, fmt.Errorf("%w: 模型名称或思考等级无效", bot.ErrInput)
	}
	if mode == ai.ModeACP && preferences != (ai.Preferences{}) {
		current, err := chat.AIPreferences(ctx, provider)
		if err != nil {
			return view, err
		}
		if current.Version != version {
			return view, ErrWorkbenchSettingsConflict
		}
		if current.Preferences != preferences {
			if _, err := chat.inspectAI(ctx, provider, preferences); err != nil {
				return view, err
			}
		}
	}
	err := chat.repository.write(ctx, func(tx chatTransaction) error {
		current, err := chat.readAIPreferences(ctx, tx.reader, provider)
		if err != nil {
			return err
		}
		if current.Version != version {
			return ErrWorkbenchSettingsConflict
		}
		if current.Preferences != preferences {
			if err := tx.savePreferences(ctx, provider, mode, version, preferences); err != nil {
				return err
			}
			current.Version++
			current.Preferences = preferences
		}
		view = current
		return nil
	})
	return view, err
}

// validModelID 让 ACP 使用不含控制字符的原始模型标识，实际选项由适配器目录校验。
// 兼容 HTTP 仍沿用原有模型命名规则。
func validModelID(mode ai.Mode, value string) bool {
	if mode == ai.ModeACP {
		return len(value) <= 160 && strings.TrimSpace(value) == value && !strings.ContainsFunc(value, unicode.IsControl)
	}
	return modelID.MatchString(value)
}

// validEffort 校验当前连接支持的等级枚举。
func validEffort(mode ai.Mode, effort ai.Effort) bool {
	return effort == ai.EffortDefault || ((mode == ai.ModeCLI || mode == ai.ModeACP) && ai.SupportsEffort(mode, effort))
}

// AIPermissions 探测已启用连接的模式选择器，复用目录探测的并发额度。
//
//	modes, err := chat.AIPermissions(ctx, bot.ProviderClaude, "", "")
func (chat *ChatService) AIPermissions(ctx context.Context, provider bot.Provider, connectionID, model string) (ai.PermissionCatalog, error) {
	configured, release, err := chat.connectionForInspection(ctx, provider, connectionID, model)
	if err != nil {
		return ai.PermissionCatalog{}, err
	}
	defer release()
	return adapter.InspectPermissions(ctx, configured, model)
}

// AICommands 读取已启用连接公开的原生命令，使用目录检查的并发额度。
//
//	commands, err := chat.AICommands(ctx, bot.ProviderClaude, "", "")
func (chat *ChatService) AICommands(ctx context.Context, provider bot.Provider, connectionID, model string) ([]ai.NativeCommand, error) {
	configured, release, err := chat.connectionForInspection(ctx, provider, connectionID, model)
	if err != nil {
		return nil, err
	}
	defer release()
	return adapter.InspectCommands(ctx, configured, model)
}

// connectionForInspection 核验公开连接标识与启用状态，并登记一次有界本机检查。
func (chat *ChatService) connectionForInspection(ctx context.Context, provider bot.Provider, connectionID, model string) (ai.Model, func(), error) {
	if !validModelID(ai.ModeACP, model) {
		return nil, nil, bot.ErrInput
	}
	configured, err := chat.inspectableConnection(ctx, provider, connectionID, true)
	if err != nil {
		return nil, nil, err
	}
	release, err := chat.reserveInspection(false)
	return configured, release, err
}

// inspectableConnection 解析启用的连接。批量目录以固定品牌的工具默认模型为起点。
func (chat *ChatService) inspectableConnection(ctx context.Context, provider bot.Provider, connectionID string, useSavedModel bool) (ai.Model, error) {
	if !bot.ValidProvider(provider) || (connectionID != "" && !aiprofile.ValidConnectionID(connectionID)) {
		return nil, bot.ErrInput
	}
	reader := chat.repository.read()
	if connectionID == "" {
		policy, _, err := reader.connectionPolicy(ctx)
		if err != nil {
			return nil, err
		}
		if !policy.Enabled(provider) {
			return nil, ai.ErrUnavailable
		}
	}
	var configured ai.Model
	if connectionID == "" && !useSavedModel {
		configured = chat.connection(provider)
	} else {
		var err error
		configured, _, err = chat.profileModel(ctx, reader, chatProfile{provider: provider, connectionID: connectionID})
		if err != nil {
			return nil, err
		}
	}
	if configured == nil {
		return nil, ai.ErrUnavailable
	}
	return configured, nil
}

// reserveInspection 为批量预读或普通检查分配独立额度，调用方完成时释放。
func (chat *ChatService) reserveInspection(allModels bool) (func(), error) {
	slots := chat.inspections
	if allModels {
		slots = chat.catalogPreloads
	}
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	default:
		return nil, ErrChatBusy
	}
}
