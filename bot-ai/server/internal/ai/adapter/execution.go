package adapter

import "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"

// ExecutionModel 按本轮所需权限派生连接快照。无法关闭工具的连接不能用于后台纯文本调用。
//
//	model, err := adapter.ExecutionModel(model, ai.AccessRestricted)
func ExecutionModel(model ai.Model, access ai.ExecutionAccess) (ai.Model, error) {
	if model == nil {
		return nil, ai.ErrUnavailable
	}
	switch access {
	case ai.AccessConfigured:
		return model, nil
	case ai.AccessNative:
		return WithAgentTools(model), nil
	case ai.AccessRestricted:
		switch local := model.(type) {
		case *acpModel:
			if SupportsRestrictedTools(local) {
				next := *local
				next.agentTools = false
				next.manualApproval = false
				next.permissionSelection = ai.PermissionSelection{}
				return &next, nil
			}
		case PiModel:
			local.restricted = true
			return local, nil
		default:
			if model.Mode() == ai.ModeHTTP {
				return model, nil
			}
		}
	}
	return nil, ai.ErrRestrictedTools
}
