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

// ExpressionModel 派生一次性、无工具、无历史且必须确认原始型号的文本适配器。
// 调用方控制超时和额度，Stream 返回时临时会话已清理。
//
// model, err := adapter.ExpressionModel(resolved.Model,"gpt-5-mini")
// if err != nil { return err }
// return model.Stream(ctx,messages,collect)
func ExpressionModel(model ai.Model, id string) (ai.Model, error) {
	if id == "" || !ai.ValidModelID(ai.ModeACP, id) {
		return nil, ai.ErrUnsupportedOption
	}
	restricted, err := ExecutionModel(model, ai.AccessRestricted)
	if err != nil {
		return nil, err
	}
	local, ok := restricted.(*acpModel)
	if !ok {
		return nil, ai.ErrRestrictedTools
	}
	local.model, local.effort, local.nativeRoot = id, ai.EffortDefault, ""
	local.explicitModel = false
	local.expression = true
	return local, nil
}
