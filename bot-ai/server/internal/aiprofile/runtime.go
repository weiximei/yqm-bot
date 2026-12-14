package aiprofile

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// Runtime 统一工作台的连接解析、权限选择和执行额度。调用方仍管理各自的会话及终态。
type Runtime struct {
	// profiles 装配并解密当前连接保存的本机配置。
	profiles *Service
	// startup 保存 Go 启动时发现的品牌适配器。
	startup map[ai.Provider]ai.Model
	// budget 在模型执行、原生终端和工具维护之间共享。
	budget *conversation.Budget
}

// Selection 标识一条已选连接。两项均为空时使用符合本轮权限的工作台默认连接。
type Selection struct {
	// ID 是命名连接 UUID；使用内置品牌时留空。
	ID string `json:"id"`
	// Provider 是内置品牌或已保存会话的品牌校验值；仅按 UUID 查询时可留空。
	Provider ai.Provider `json:"provider"`
}

// Choice 是浏览器可见的已解析连接身份。
type Choice struct {
	Selection
	// Name 是命名连接的标题；内置连接由客户端按品牌展示。
	Name string `json:"name"`
	// Preferences 是该连接已保存的模型和档位，空值沿用工具配置。
	Preferences ai.Preferences `json:"preferences"`
	// DefaultModel 是连接实际使用的模型名称，空时由浏览器显示工具默认。
	DefaultModel string `json:"defaultModel"`
}

// Resolved 冻结一次受理使用的连接、模型和设置修订。
type Resolved struct {
	// Choice 是此次调用实际使用的连接。
	Choice
	// Model 是只用于本轮的配置快照。
	Model ai.Model
	// Revision 是模型偏好或命名连接对应的存储修订。
	Revision int64
}

// NewRuntime 绑定启动策略和所有模型入口共用的额度。
//
//	runtime := aiprofile.NewRuntime(profiles, adapters, budget)
//	selected, err := runtime.Resolve(ctx, db, aiprofile.Selection{}, ai.AccessRestricted)
func NewRuntime(profiles *Service, startup map[ai.Provider]ai.Model, budget *conversation.Budget) *Runtime {
	if budget == nil {
		budget = conversation.NewBudget()
	}
	return &Runtime{profiles: profiles, startup: maps.Clone(startup), budget: budget}
}

// Profiles 返回 HTTP 配置管理使用的命名连接服务。
func (r *Runtime) Profiles() *Service { return r.profiles }

// Budget 返回同一进程的执行与维护额度，也用于工作目录的生命周期登记。
func (r *Runtime) Budget() *conversation.Budget { return r.budget }

// Base 读取品牌当前发布的本机适配器。诊断仍可检查已停用的连接。
func (r *Runtime) Base(provider ai.Provider) ai.Model {
	base := r.startup[provider]
	if r.profiles != nil {
		return r.profiles.LocalModel(provider, base)
	}
	return base
}

// BuiltinPreferences 读取与固定品牌和当前协议匹配的偏好，供设置、对话、目录和终端共用。
func (r *Runtime) BuiltinPreferences(ctx context.Context, db storage.RowQuerier, provider ai.Provider, mode ai.Mode) (ai.Preferences, int64, error) {
	return storage.ReadModelPreferences(ctx, db, provider, mode)
}

// ApplyPreferences 将已校验的一轮偏好应用到当前快照；真实模型目录在适配器启动时复核。
func (r *Runtime) ApplyPreferences(model ai.Model, preferences ai.Preferences) (ai.Model, error) {
	configurable, ok := model.(ai.ConfigurableModel)
	if !ok || !ai.SupportsEffort(model.Mode(), preferences.Effort) {
		return nil, ai.ErrUnsupportedOption
	}
	return configurable.WithPreferences(preferences), nil
}

// Resolve 解析调用方选中的连接。旧会话的显式品牌和 UUID 始终作为固定选择校验。
func (r *Runtime) Resolve(ctx context.Context, db storage.RowQuerier, selected Selection, access ai.ExecutionAccess) (Resolved, error) {
	state, err := r.readConnections(ctx, db)
	if err != nil {
		return Resolved{}, err
	}
	if selected.ID != "" || selected.Provider != "" {
		return r.resolve(ctx, db, state, selected, access)
	}
	for _, candidate := range state.defaults() {
		result, err := r.resolve(ctx, db, state, candidate, access)
		if err == nil {
			return result, nil
		}
		if !errors.Is(err, ai.ErrUnavailable) && !errors.Is(err, ai.ErrRestrictedTools) {
			return Resolved{}, err
		}
	}
	return Resolved{}, ai.ErrUnavailable
}

// Choices 返回具有指定执行能力的连接，顺序与 Resolve 选择默认连接时一致。
func (r *Runtime) Choices(ctx context.Context, db storage.RowQuerier, access ai.ExecutionAccess) ([]Choice, error) {
	available, err := r.Available(ctx, db, access)
	if err != nil {
		return nil, err
	}
	result := make([]Choice, 0, len(available))
	for _, item := range available {
		result = append(result, item.Choice)
	}
	return result, nil
}

// Available 返回 Go 目录使用的可执行模型快照。对浏览器只返回 Choices 的公开字段。
func (r *Runtime) Available(ctx context.Context, db storage.RowQuerier, access ai.ExecutionAccess) ([]Resolved, error) {
	state, err := r.readConnections(ctx, db)
	if err != nil {
		return nil, err
	}
	result := make([]Resolved, 0, len(state.named.Records)+len(ai.Providers()))
	for _, selection := range state.defaults() {
		resolved, err := r.resolve(ctx, db, state, selection, access)
		if err == nil {
			result = append(result, resolved)
		} else if !errors.Is(err, ai.ErrUnavailable) && !errors.Is(err, ai.ErrRestrictedTools) {
			return nil, err
		}
	}
	return result, nil
}

// connections 持有同次选择所见的品牌策略和命名记录。
type connections struct {
	// policy 是固定品牌的启用和默认设置。
	policy ai.ConnectionPolicy
	// named 是同一读取时刻的命名连接。
	named snapshot
	// revision 是命名连接设置的存储版本。
	revision int64
}

// readConnections 使用调用方的读取快照，保留会话受理和 SQLite 写入之间的原有边界。
func (r *Runtime) readConnections(ctx context.Context, db storage.RowQuerier) (connections, error) {
	policy, _, err := storage.ReadConnectionPolicy(ctx, db)
	state := connections{policy: policy}
	if err != nil || r.profiles == nil {
		return state, err
	}
	state.named, state.revision, err = read(ctx, db)
	return state, err
}

// defaults 先核对命名默认，其次是内置默认及其余可用连接。仅未指定身份的调用应用此顺序。
func (s connections) defaults() []Selection {
	var choices []Selection
	if s.named.DefaultID != "" {
		choices = append(choices, Selection{ID: s.named.DefaultID})
	}
	if ai.ValidProvider(s.policy.Default) {
		choices = append(choices, Selection{Provider: s.policy.Default})
	}
	for _, provider := range ai.Providers() {
		if provider != s.policy.Default {
			choices = append(choices, Selection{Provider: provider})
		}
	}
	for _, item := range s.named.Records {
		if item.ID != s.named.DefaultID {
			choices = append(choices, Selection{ID: item.ID})
		}
	}
	return choices
}

// resolve 验证身份与启停，读取该连接自己的密文和偏好，再应用本轮执行权限。
func (r *Runtime) resolve(ctx context.Context, db storage.RowQuerier, state connections, selected Selection, access ai.ExecutionAccess) (Resolved, error) {
	if selected.ID != "" {
		for _, item := range state.named.Records {
			if item.ID != selected.ID || (selected.Provider != "" && item.Provider != selected.Provider) {
				continue
			}
			if item.Mode != ai.ModeACP {
				return Resolved{}, errLegacyMode
			}
			if !item.Enabled {
				break
			}
			env, err := r.profiles.connectionEnvironment(item)
			if err != nil {
				return Resolved{}, fmt.Errorf("%w: %w", ai.ErrUnavailable, err)
			}
			model, err := r.profiles.conversationStrategy(item.Profile, r.Base(item.Provider), env)
			if err != nil {
				return Resolved{}, err
			}
			choice := Choice{Selection: Selection{ID: item.ID, Provider: item.Provider}, Name: item.Name,
				Preferences: item.Preferences, DefaultModel: model.Name()}
			model, err = adapter.ExecutionModel(model, access)
			return Resolved{Choice: choice, Model: model, Revision: state.revision}, err
		}
		return Resolved{}, ai.ErrUnavailable
	}
	if !ai.ValidProvider(selected.Provider) || !state.policy.Enabled(selected.Provider) {
		return Resolved{}, ai.ErrUnavailable
	}
	model := r.Base(selected.Provider)
	if model == nil {
		return Resolved{}, ai.ErrUnavailable
	}
	var version int64
	var preferences ai.Preferences
	if configurable, ok := model.(ai.ConfigurableModel); ok {
		var err error
		preferences, version, err = r.BuiltinPreferences(ctx, db, selected.Provider, model.Mode())
		if err != nil {
			return Resolved{}, err
		}
		model = configurable.WithPreferences(preferences)
	}
	choice := Choice{Selection: selected, Preferences: preferences, DefaultModel: model.Name()}
	model, err := adapter.ExecutionModel(model, access)
	return Resolved{Choice: choice, Model: model, Revision: version}, err
}

// ParseSelection 将工作台任务的连接键转为显式品牌、命名身份或空默认。
func ParseSelection(value string) Selection {
	if value == "" {
		return Selection{}
	}
	if provider := ai.Provider(value); ai.ValidProvider(provider) {
		return Selection{Provider: provider}
	}
	return Selection{ID: value}
}
