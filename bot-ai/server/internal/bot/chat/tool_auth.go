package chat

import (
	"context"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
)

// StartToolLogin 启动已经注册的原生品牌登录。
func (chat *ChatService) StartToolLogin(ctx context.Context, provider bot.Provider, id, profile string) (adapter.LoginView, error) {
	model, err := chat.toolAccountConnection(ctx, provider, profile)
	if err != nil {
		return adapter.LoginView{}, err
	}
	chat.feedback.Invalidate(aiprofile.Selection{ID: profile, Provider: provider})
	return chat.toolAuth.Start(model, provider, id, profile)
}

// ToolLogin 返回由该品牌和任务共同定位的最新授权状态。
func (chat *ChatService) ToolLogin(provider bot.Provider, id, profile string) (adapter.LoginView, error) {
	view, err := chat.toolAuth.State(provider, id, profile)
	if err == nil && view.State == adapter.LoginConfirmed {
		chat.feedback.Invalidate(aiprofile.Selection{ID: profile, Provider: provider})
	}
	return view, err
}

// CancelToolLogin 停止指定品牌本机 CLI 的登录等待。
func (chat *ChatService) CancelToolLogin(provider bot.Provider, id, profile string) (adapter.LoginView, error) {
	return chat.toolAuth.Cancel(provider, id, profile)
}

// LogoutTool 退出当前原生品牌的共享认证，确认后由 UI 刷新。
func (chat *ChatService) LogoutTool(ctx context.Context, provider bot.Provider, profile string) (adapter.DiagnosticView, error) {
	model, err := chat.toolAccountConnection(ctx, provider, profile)
	if err != nil {
		return adapter.DiagnosticView{}, err
	}
	chat.feedback.Invalidate(aiprofile.Selection{ID: profile, Provider: provider})
	return chat.toolAuth.Logout(ctx, model, provider)
}

// toolAccountConnection 解析当前连接的已保存配置，避免用同品牌的其他路径或认证。
func (chat *ChatService) toolAccountConnection(ctx context.Context, provider bot.Provider, profile string) (ai.Model, error) {
	if profile == "" {
		return chat.connection(provider), nil
	}
	if chat.profiles == nil {
		return nil, adapter.ErrToolAuthUnsupported
	}
	return chat.profiles.SavedModel(ctx, profile, provider, chat.connection)
}

// CloseToolAuth 随应用关闭回收本机授权资源。
func (chat *ChatService) CloseToolAuth() {
	chat.toolAuth.Close()
}

// CheckAIProfile 对已保存命名连接执行只读检查，与品牌检查共用并发额度。
func (chat *ChatService) CheckAIProfile(ctx context.Context, id string) (adapter.DiagnosticView, error) {
	wait, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	select {
	case chat.diagnostics <- struct{}{}:
		defer func() { <-chat.diagnostics }()
	case <-wait.Done():
		return adapter.DiagnosticView{Status: adapter.DiagnosticCheckFailed, CheckedAt: time.Now().UTC()}, nil
	}
	return chat.profiles.Check(ctx, id, chat.connection)
}

// OpenNativeTerminal 为已启用品牌或已保存连接打开由用户明确选择的独立原生终端。
func (chat *ChatService) OpenNativeTerminal(ctx context.Context, connection, session, workspaceID string, history terminalhistory.SaveHistory) (terminal.View, error) {
	return chat.runtime.OpenTerminal(ctx, connection, session, workspaceID, history)
}

// OpenClaudeLoginTerminal 把手动授权交给本机原生 Claude CLI。
func (chat *ChatService) OpenClaudeLoginTerminal(ctx context.Context, profile string) error {
	model, err := chat.toolAccountConnection(ctx, ai.ProviderClaude, profile)
	if err != nil {
		return err
	}
	chat.feedback.Invalidate(aiprofile.Selection{ID: profile, Provider: ai.ProviderClaude})
	return chat.toolAuth.OpenClaudeLoginTerminal(ctx, model)
}

// AIProfileCatalog 使用连接保存的实际路径和环境，探测模型及单个或全部模型的可选等级。
func (chat *ChatService) AIProfileCatalog(ctx context.Context, id, model string, allModels bool) (ai.Catalog, error) {
	if chat.profiles == nil || !ai.ValidModelID(ai.ModeACP, model) {
		return ai.Catalog{}, bot.ErrInput
	}
	release, err := chat.reserveInspection(allModels)
	if err != nil {
		return ai.Catalog{}, err
	}
	defer release()
	configured, err := chat.profiles.SavedModel(ctx, id, "", chat.connection)
	if err != nil {
		return ai.Catalog{}, err
	}
	view, err := adapter.InspectProfileOptions(ctx, configured, model, allModels)
	if err != nil {
		return ai.Catalog{}, ai.ErrUnavailable
	}
	return view, nil
}
