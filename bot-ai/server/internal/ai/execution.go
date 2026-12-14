package ai

import "errors"

// ExecutionAccess 是一次调用允许使用的执行能力，由本地服务的业务入口选择。
type ExecutionAccess string

const (
	// AccessConfigured 保留连接的基础策略，由交互会话选择本轮授权。
	AccessConfigured ExecutionAccess = "configured"
	// AccessNative 启用交互会话的原生工具及审批。
	AccessNative ExecutionAccess = "native"
	// AccessRestricted 在执行层禁用工具，适用于后台分析及独立的交付复核。
	AccessRestricted ExecutionAccess = "restricted"
)

// ErrRestrictedTools 表示当前连接无法满足纯文本任务的执行权限。
var ErrRestrictedTools = errors.New("此 AI 连接不支持禁用工具的任务，请选择支持受限文本的连接")
