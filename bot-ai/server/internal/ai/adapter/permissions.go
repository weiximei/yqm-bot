package adapter

import (
	"context"
	"os"
	"slices"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

// InspectPermissions 探测本机工具的原生权限选项，不发送模型任务。
//
//	choices, err := adapter.InspectPermissions(ctx, model, selectedModel)
func InspectPermissions(ctx context.Context, model ai.Model, selectedModel string) (ai.PermissionCatalog, error) {
	result := ai.PermissionCatalog{Options: []ai.PermissionOption{}}
	local, ok := WithAgentTools(model).(*acpModel)
	if !ok {
		return result, nil
	}
	dir, err := os.MkdirTemp("", "yqm-acp-permissions-")
	if err != nil {
		return result, ai.ErrUnavailable
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, acpStartupTimeout)
	defer cancel()
	opened, err := local.openSession(ctx, dir, &textACPClient{})
	if err != nil {
		return result, err
	}
	defer opened.close()
	if selectedModel == "" {
		selectedModel = local.model
	}
	options, err := local.applyOptions(ctx, opened.connection, opened.session, ai.Preferences{Model: selectedModel})
	if err != nil {
		return result, err
	}
	return local.permissionCatalog(opened.session, options), nil
}

// WithPermissionSelection 为当前任务绑定浏览器明确选择的权限值，其他连接沿用原生规则。
//
//	model = adapter.WithPermissionSelection(model, selected)
func WithPermissionSelection(model ai.Model, selected ai.PermissionSelection) ai.Model {
	if local, ok := model.(*acpModel); ok {
		next := *local
		next.permissionSelection = selected
		return &next
	}
	return model
}

// permissionOption 优先找到独立审批选项，避免把沙箱、推理或自主运行设置当成审批开关。
func permissionOption(options []acp.SessionConfigOption) *acp.SessionConfigOptionSelect {
	for _, option := range options {
		if value := option.Select; value != nil {
			switch value.Id {
			case "approval", "approval_policy", "approvalMode", "permissionMode", "permission_mode":
				return value
			}
		}
	}
	return selectOption(options, acp.SessionConfigOptionCategoryMode)
}

// permissionCatalog 投影正式执行也会核验的值，支持新旧 ACP 能力。
func (m *acpModel) permissionCatalog(session acp.NewSessionResponse, options []acp.SessionConfigOption) ai.PermissionCatalog {
	result := ai.PermissionCatalog{Options: []ai.PermissionOption{}}
	seen := make(map[string]bool)
	// appendOption 限制单个选项的显示内容，同时保留适配器原始值。
	appendOption := func(value, label string, description *string) {
		selection := ai.PermissionSelection{OptionID: result.OptionID, Value: value}
		if !selection.Valid() || seen[value] || len(result.Options) == 50 || (m.brand == acpCodex && value == "agent-full-access") {
			return
		}
		label = publicToolText(label, 160)
		if m.brand == acpClaude && value == string(claudeManualMode) {
			label = "手动审批"
		}
		if label == "" {
			label = value
		}
		seen[value] = true
		option := ai.PermissionOption{Option: ai.Option{Value: value, Label: label}}
		if description != nil {
			option.Description = publicToolText(*description, 480)
		}
		result.Options = append(result.Options, option)
	}
	if current := permissionOption(options); current != nil {
		result.OptionID = string(current.Id)
		for _, option := range valuesOf(current.Options) {
			appendOption(string(option.Value), option.Name, option.Description)
		}
	} else if session.Modes != nil {
		for _, option := range session.Modes.AvailableModes {
			appendOption(string(option.Id), option.Name, option.Description)
		}
	}
	return result
}

// applyPermission 在发送提示词前重新核验当次会话声明的选项及回执。
// 没有切换接口时沿用原生规则。仍有接口但拒绝所选值时，任务不会按其他模式提交。
func (m *acpModel) applyPermission(ctx context.Context, opened openedACP, options []acp.SessionConfigOption) error {
	selected := m.permissionSelection
	catalog := m.permissionCatalog(opened.session, options)
	if len(catalog.Options) == 0 {
		return nil
	}
	if selected.OptionID != catalog.OptionID || !slices.ContainsFunc(catalog.Options, func(option ai.PermissionOption) bool {
		return option.Value == selected.Value
	}) {
		return ai.ErrPermissionUnconfirmed
	}
	if selected.OptionID == "" {
		if string(opened.session.Modes.CurrentModeId) == selected.Value {
			return nil
		}
		if _, err := opened.connection.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: opened.session.SessionId, ModeId: acp.SessionModeId(selected.Value)}); err != nil {
			return ai.ErrPermissionUnconfirmed
		}
		return nil
	}
	current := permissionOption(options)
	if string(current.CurrentValue) == selected.Value {
		return nil
	}
	updated, err := opened.connection.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{ValueId: &acp.SetSessionConfigOptionValueId{
		SessionId: opened.session.SessionId, ConfigId: current.Id, Value: acp.SessionConfigValueId(selected.Value),
	}})
	if err == nil {
		confirmed := permissionOption(updated.ConfigOptions)
		if confirmed != nil && confirmed.Id == current.Id && string(confirmed.CurrentValue) == selected.Value {
			return nil
		}
	}
	return ai.ErrPermissionUnconfirmed
}
