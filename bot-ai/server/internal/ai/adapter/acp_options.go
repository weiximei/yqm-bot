package adapter

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

// InspectOptions 通过临时 ACP 会话取得真正的模型目录，并验证显式选项。
// 只握手、建会话和选择能力，不发送提示词。兼容 HTTP 不调用上游目录接口。
//
//	choices, err := adapter.InspectOptions(ctx, model, ai.Preferences{})
func InspectOptions(ctx context.Context, model ai.Model, preferences ai.Preferences) (ai.Catalog, error) {
	return inspectOptions(ctx, model, preferences, false)
}

// InspectAllOptions 在同一个临时 ACP 会话读取模型菜单和已公布模型的思考等级。
// 某个模型无法确认时保留其余目录，调用方可以随后单独检查该模型。
//
//	choices, err := adapter.InspectAllOptions(ctx, model, ai.Preferences{})
func InspectAllOptions(ctx context.Context, model ai.Model, preferences ai.Preferences) (ai.Catalog, error) {
	return inspectOptions(ctx, model, preferences, true)
}

// inspectOptions 按实际探测范围复用同一个握手和临时会话。
func inspectOptions(ctx context.Context, model ai.Model, preferences ai.Preferences, allModels bool) (ai.Catalog, error) {
	result := ai.Catalog{Models: []ai.Option{}, Efforts: []ai.Option{}}
	local, ok := model.(*acpModel)
	if !ok {
		return result, nil
	}
	dir, err := os.MkdirTemp("", "yqm-acp-options-")
	if err != nil {
		return result, ai.ErrUnavailable
	}
	defer os.RemoveAll(dir)
	startup, cancel := context.WithTimeout(ctx, acpStartupTimeout)
	defer cancel()
	opened, err := local.openSession(startup, dir, &textACPClient{})
	if err != nil {
		return result, err
	}
	defer opened.close()
	if selected := selectOption(opened.session.ConfigOptions, acp.SessionConfigOptionCategoryModel); selected != nil {
		result.DefaultModel = string(selected.CurrentValue)
	}
	if preferences.Model == "" {
		preferences.Model = local.model
	}
	options, err := local.applyOptions(startup, opened.connection, opened.session, preferences)
	if err != nil {
		if !allModels || !errors.Is(err, ai.ErrUnsupportedOption) {
			return result, err
		}
		options = opened.session.ConfigOptions
	}
	result.Models = visibleOptions(options, acp.SessionConfigOptionCategoryModel)
	efforts := modelEfforts(options)
	result.Efforts, result.CurrentEffort = efforts.Efforts, efforts.CurrentEffort
	if allModels {
		session := opened.session
		session.ConfigOptions = options
		result.ModelEfforts = local.inspectModelEfforts(startup, opened.connection, session, result.Models)
	}
	return result, ctx.Err()
}

// modelEfforts 投影已确认模型的档位，并核对当前值仍在选项中。
func modelEfforts(options []acp.SessionConfigOption) ai.ModelEfforts {
	result := ai.ModelEfforts{Efforts: visibleOptions(options, acp.SessionConfigOptionCategoryThoughtLevel)}
	if selected := selectOption(options, acp.SessionConfigOptionCategoryThoughtLevel); selected != nil {
		if slices.ContainsFunc(result.Efforts, func(option ai.Option) bool {
			return option.Value == string(selected.CurrentValue)
		}) {
			result.CurrentEffort = ai.Effort(selected.CurrentValue)
		}
	}
	return result
}

// inspectModelEfforts 在临时会话中逐一确认档位，使用每次响应的最新选项继续查询。
func (m *acpModel) inspectModelEfforts(ctx context.Context, connection *acp.ClientSideConnection, session acp.NewSessionResponse, models []ai.Option) map[string]ai.ModelEfforts {
	result := make(map[string]ai.ModelEfforts, len(models))
	if selected := selectOption(session.ConfigOptions, acp.SessionConfigOptionCategoryModel); selected != nil {
		result[string(selected.CurrentValue)] = modelEfforts(session.ConfigOptions)
	}
	for _, model := range models {
		if ctx.Err() != nil {
			break
		}
		if _, confirmed := result[model.Value]; confirmed {
			continue
		}
		query, cancel := context.WithTimeout(ctx, 3*time.Second)
		options, err := m.applyOptions(query, connection, session, ai.Preferences{Model: model.Value})
		cancel()
		if err == nil {
			session.ConfigOptions = options
			result[model.Value] = modelEfforts(options)
		}
	}
	return result
}

// applyOptions 依次设置模型和等级，模型选择可能改变后续等级选项。
func (m *acpModel) applyOptions(ctx context.Context, connection *acp.ClientSideConnection, session acp.NewSessionResponse, preferences ai.Preferences) ([]acp.SessionConfigOption, error) {
	options := session.ConfigOptions
	for _, setting := range []struct {
		category acp.SessionConfigOptionCategory
		value    string
	}{{acp.SessionConfigOptionCategoryModel, preferences.Model}, {acp.SessionConfigOptionCategoryThoughtLevel, string(preferences.Effort)}} {
		if setting.value == "" {
			continue
		}
		chosen := selectOption(options, setting.category)
		if chosen == nil {
			return nil, ai.ErrUnsupportedOption
		}
		if string(chosen.CurrentValue) == setting.value {
			continue
		}
		allowed := false
		for _, option := range valuesOf(chosen.Options) {
			if string(option.Value) == setting.value {
				allowed = true
				break
			}
		}
		if !allowed && !(m.explicitModel && setting.category == acp.SessionConfigOptionCategoryModel) {
			return nil, ai.ErrUnsupportedOption
		}
		response, err := connection.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{ValueId: &acp.SetSessionConfigOptionValueId{
			SessionId: session.SessionId, ConfigId: chosen.Id, Value: acp.SessionConfigValueId(setting.value),
		}})
		if err != nil {
			return nil, ai.ErrUnsupportedOption
		}
		options = response.ConfigOptions
		confirmed := selectOption(options, setting.category)
		if confirmed == nil || confirmed.Id != chosen.Id || string(confirmed.CurrentValue) != setting.value {
			return nil, ai.ErrUnsupportedOption
		}
	}
	return options, nil
}

// selectOption 找到适配器声明的语义类别，兼容省略类别的固定选项 ID。
func selectOption(options []acp.SessionConfigOption, category acp.SessionConfigOptionCategory) *acp.SessionConfigOptionSelect {
	var fallback *acp.SessionConfigOptionSelect
	for _, candidate := range options {
		value := candidate.Select
		if value == nil {
			continue
		}
		if value.Category != nil && *value.Category == category {
			return value
		}
		if value.Category == nil && fallback == nil && (string(value.Id) == string(category) ||
			(category == acp.SessionConfigOptionCategoryThoughtLevel && value.Id == "effort")) {
			fallback = value
		}
	}
	return fallback
}

// valuesOf 保留适配器返回的分组和组内顺序，统一成可比较的值列表。
func valuesOf(options acp.SessionConfigSelectOptions) []acp.SessionConfigSelectOption {
	if options.Ungrouped != nil {
		return *options.Ungrouped
	}
	var result []acp.SessionConfigSelectOption
	if options.Grouped != nil {
		for _, group := range *options.Grouped {
			result = append(result, group.Options...)
		}
	}
	return result
}

// visibleOptions 仅映射可保存的模型或等级，限制目录大小和显示文本长度。
func visibleOptions(options []acp.SessionConfigOption, category acp.SessionConfigOptionCategory) []ai.Option {
	result := make([]ai.Option, 0)
	selected := selectOption(options, category)
	if selected == nil {
		return result
	}
	seen := make(map[string]bool)
	for _, option := range valuesOf(selected.Options) {
		value := string(option.Value)
		if value == "" || len(value) > 160 || seen[value] || (category == acp.SessionConfigOptionCategoryThoughtLevel && !ai.ValidEffort(ai.Effort(value))) {
			continue
		}
		label := option.Name
		if category != acp.SessionConfigOptionCategoryThoughtLevel {
			label = strings.TrimSpace(label)
		}
		if strings.TrimSpace(label) == "" || len(label) > 240 || strings.ContainsFunc(label, unicode.IsControl) {
			label = value
		}
		result = append(result, ai.Option{Value: value, Label: label})
		seen[value] = true
		if len(result) == 150 {
			break
		}
	}
	return result
}
