package aiprofile

import (
	"context"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	workspaceregistry "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
)

// OpenTerminal 从已启用的固定品牌或已保存命名连接启动独立终端。
// 工作目录只从现有的登记项目读取，恢复参数由 Agent 归档服务提供。
//
//	view, err := runtime.OpenTerminal(ctx, connectionID, sessionID, workspaceID, saveHistory)
func (r *Runtime) OpenTerminal(ctx context.Context, connection, session, workspaceID string, history terminalhistory.SaveHistory, resume ...terminalhistory.ResumeHistory) (terminal.View, error) {
	s := r.profiles
	if s == nil {
		return terminal.View{}, ai.ErrUnavailable
	}
	var workspace string
	if workspaceID != "" {
		items, err := storage.ReadWorkspaces(ctx, s.db)
		if err != nil {
			return terminal.View{}, err
		}
		for _, item := range items {
			if item.ID == workspaceID {
				if err := workspaceregistry.ValidateTaskWorkspace(ctx, item); err != nil {
					return terminal.View{}, ai.ErrWorkspaceUnavailable
				}
				workspace = item.Root
				break
			}
		}
		if workspace == "" {
			return terminal.View{}, ai.ErrWorkspaceUnavailable
		}
	}
	admit := func(directory string) (func(), error) {
		return r.budget.ReserveWorkspaces(conversation.WorkspaceTerminal,
			conversation.WorkspaceTarget{Directory: directory, WorkspaceID: workspaceID})
	}
	if provider := ai.Provider(connection); ai.ValidProvider(provider) {
		launch, err := r.BuiltinTerminal(ctx, s.db, provider)
		if err != nil {
			return terminal.View{}, err
		}
		launch.History = terminalHistory(history, workspaceID, provider, "", false, resume...)
		launch.AdmitWorkspace, launch.AdmitModel = admit, r.admitTerminal
		return s.terminals.Open(ctx, connection, session, workspace, launch)
	}
	stored, _, err := read(ctx, s.db)
	if err != nil {
		return terminal.View{}, err
	}
	for _, item := range stored.Records {
		if item.ID != connection || !item.Enabled {
			continue
		}
		if len(resume) != 0 && item.Provider != resume[0].Provider {
			return terminal.View{}, terminalhistory.ErrTerminalResumeUnavailable
		}
		environment, err := s.connectionEnvironment(item)
		if err != nil {
			return terminal.View{}, err
		}
		launch := ai.ProfileLaunch{
			Provider: item.Provider, Mode: item.Mode, Command: item.Command, Environment: environment, Preferences: item.Preferences,
		}
		if runtime, found := s.piRuntime(item.Profile); found {
			return r.openProfileTerminal(ctx, connection, session, workspace, nil, launch, terminalHistory(history, workspaceID, item.Provider, item.ID, true, resume...), admit, runtime)
		}
		if item.Provider == ai.ProviderExternal && workspaceID == "" && s.releases != nil {
			for _, tool := range ai.CatalogTools() {
				if tool.ID == ai.CatalogPi || tool.LoginHint == "" {
					continue
				}
				program := s.releases.CatalogProgram(tool)
				if canCatalogLogin(tool, program, item.Profile) {
					command, err := adapter.CatalogLoginLaunch(tool, program, environment)
					if err != nil {
						return terminal.View{}, err
					}
					return s.terminals.Open(ctx, connection, session, "", command)
				}
			}
		}
		return r.openProfileTerminal(ctx, connection, session, workspace, r.Base(item.Provider), launch, terminalHistory(history, workspaceID, item.Provider, item.ID, false, resume...), admit)
	}
	return terminal.View{}, ai.ErrUnavailable
}

// BuiltinTerminal 为终端目录与启动入口使用同一启停、模型偏好和原生启动策略。
func (r *Runtime) BuiltinTerminal(ctx context.Context, db storage.RowQuerier, provider ai.Provider) (terminal.Launch, error) {
	policy, _, err := storage.ReadConnectionPolicy(ctx, db)
	if err != nil {
		return terminal.Launch{}, err
	}
	if !policy.Enabled(provider) {
		return terminal.Launch{}, ai.ErrUnavailable
	}
	preferences, _, err := r.BuiltinPreferences(ctx, db, provider, ai.ModeACP)
	if err != nil {
		return terminal.Launch{}, err
	}
	return adapter.TerminalLaunch(r.Base(provider), ai.ProfileLaunch{Provider: provider, Mode: ai.ModeACP, Preferences: preferences})
}

// Terminals 返回同一 Go 服务拥有的原生终端集合。
func (s *Service) Terminals() *terminal.Service { return s.terminals }

// openProfileTerminal 先解析固定品牌入口，再把已校验的启动配置交给 PTY 服务。
func (r *Runtime) openProfileTerminal(ctx context.Context, connection, session, workspace string, base ai.Model, profile ai.ProfileLaunch, history *terminalhistory.HistoryCapture, admit terminal.WorkspaceAdmission, pi ...ai.PiRuntime) (terminal.View, error) {
	command, err := adapter.TerminalLaunch(base, profile, pi...)
	if err != nil {
		return terminal.View{}, err
	}
	command.History = history
	command.AdmitWorkspace, command.AdmitModel = admit, r.admitTerminal
	return r.profiles.terminals.Open(ctx, connection, session, workspace, command)
}

// admitTerminal 在原生进程存活期间持有额度，因为用户可在同一终端随时直接发起 CLI 轮次。
func (r *Runtime) admitTerminal() (func(), error) {
	release, ok := r.budget.TryAcquireTerminal()
	if !ok {
		return nil, conversation.ErrBusy
	}
	return release, nil
}

// terminalHistory 只将已解析的厂商和命名连接交给终端，不允许请求指定文件或解析策略。
func terminalHistory(save terminalhistory.SaveHistory, workspaceID string, provider ai.Provider, connectionID string, pi bool, resume ...terminalhistory.ResumeHistory) *terminalhistory.HistoryCapture {
	if save == nil {
		return nil
	}
	var format terminalhistory.HistoryFormat
	switch {
	case pi:
		format = terminalhistory.HistoryPi
	case provider == ai.ProviderClaude:
		format = terminalhistory.HistoryClaude
	case provider == ai.ProviderCodex:
		format = terminalhistory.HistoryCodex
	case provider == ai.ProviderGoogle:
		format = terminalhistory.HistoryAntigravity
	}
	history := &terminalhistory.HistoryCapture{
		Format:  format,
		Session: terminalhistory.HistorySession{WorkspaceID: workspaceID, Provider: provider, ConnectionID: connectionID},
		Save:    save,
	}
	if len(resume) != 0 {
		history.Resume = &resume[0]
	}
	return history
}
