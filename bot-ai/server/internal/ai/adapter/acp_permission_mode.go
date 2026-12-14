package adapter

import (
	"context"
	"errors"
	"slices"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

// ErrManualApprovalUnconfirmed 表示适配器未确认指定的审批模式，本轮不会提交任务。
var ErrManualApprovalUnconfirmed = errors.New("Claude Code 未确认手动审批，本轮任务未提交")

// claudeManualMode 是 Claude ACP 对手动权限模式发布的稳定 ID。
const claudeManualMode acp.SessionModeId = "default"

// SupportsManualApproval 判断当前本机策略是否能尝试设置手动审批。实际协议能力在新会话中核验。
//
//	if adapter.SupportsManualApproval(model) { /* 展示手动审批选项 */ }
func SupportsManualApproval(model ai.Model) bool {
	local, ok := model.(*acpModel)
	return ok && local.brand == acpClaude
}

// WithManualApproval 返回仅本轮使用的 Claude ACP 快照，其他策略明确拒绝。
//
//	model, err := adapter.WithManualApproval(model)
func WithManualApproval(model ai.Model) (ai.Model, error) {
	local, ok := model.(*acpModel)
	if !ok || local.brand != acpClaude {
		return nil, ErrManualApprovalUnconfirmed
	}
	next := *local
	next.manualApproval = true
	return &next, nil
}

// setClaudeManualApproval 优先读取模型设置后的权限选项并验证返回值，兼容旧版 ACP 模式请求。
func setClaudeManualApproval(ctx context.Context, connection *acp.ClientSideConnection, session acp.NewSessionResponse, options []acp.SessionConfigOption) error {
	if mode := selectOption(options, acp.SessionConfigOptionCategoryMode); mode != nil {
		target := acp.SessionConfigValueId(claudeManualMode)
		if mode.CurrentValue == target {
			return nil
		}
		if !slices.ContainsFunc(valuesOf(mode.Options), func(option acp.SessionConfigSelectOption) bool { return option.Value == target }) {
			return ErrManualApprovalUnconfirmed
		}
		response, err := connection.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{ValueId: &acp.SetSessionConfigOptionValueId{
			SessionId: session.SessionId, ConfigId: mode.Id, Value: target,
		}})
		if err == nil {
			confirmed := selectOption(response.ConfigOptions, acp.SessionConfigOptionCategoryMode)
			if confirmed != nil && confirmed.Id == mode.Id && confirmed.CurrentValue == target {
				return nil
			}
		}
		return ErrManualApprovalUnconfirmed
	}
	if session.Modes == nil || !slices.ContainsFunc(session.Modes.AvailableModes, func(mode acp.SessionMode) bool { return mode.Id == claudeManualMode }) {
		return ErrManualApprovalUnconfirmed
	}
	if _, err := connection.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: session.SessionId, ModeId: claudeManualMode}); err != nil {
		return ErrManualApprovalUnconfirmed
	}
	return nil
}
