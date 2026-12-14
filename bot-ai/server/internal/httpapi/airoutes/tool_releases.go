package airoutes

import (
	"context"
	"errors"
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/toolrelease"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/toolinstall"
)

// toolInstallInput 保留旧同步安装请求，Web 通过 Background 查询后台任务。
type toolInstallInput struct {
	// Version 是用户确认的 CLI 或适配器版本。
	Version string `json:"version"`
	// Component 是确认页授权的组件，缺省为完整安装。
	Component toolrelease.InstallComponent `json:"component"`
	// Background 为真时由 Go 保存任务并立即返回阶段。
	Background bool `json:"background"`
	// Update 控制安装和更新的公开文案。
	Update bool `json:"update"`
}

// registerToolReleases 仅接收品牌和已选版本，发行地址与文件路径由 Go 固定。
func registerToolReleases(mux *http.ServeMux, chat *botchat.ChatService, releases *toolrelease.ToolReleases, operations *toolinstall.ToolOperations) {
	registerTerminalPreparation(mux, releases)
	mux.HandleFunc("GET /api/v1/settings/ai/operation", func(w http.ResponseWriter, r *http.Request) {
		if transport.RequireToolOrigin(w, r) {
			transport.WriteJSON(w, http.StatusOK, operations.Current())
		}
	})
	mux.HandleFunc("POST /api/v1/settings/ai/release", func(w http.ResponseWriter, r *http.Request) {
		if !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		provider := settingsProvider(r)
		if !ai.ValidProvider(provider) {
			transport.WriteError(w, http.StatusBadRequest, "未知 AI 品牌")
			return
		}
		installed := chat.CheckAI(r.Context(), provider).Version
		view, err := releases.Latest(r.Context(), provider, installed)
		if err != nil {
			transport.WriteError(w, http.StatusBadGateway, err.Error())
			return
		}
		transport.WriteJSON(w, http.StatusOK, view)
	})
	mux.HandleFunc("POST /api/v1/settings/ai/install", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		var input toolInstallInput
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		provider := settingsProvider(r)
		if !ai.ValidProvider(provider) || input.Version == "" || !toolrelease.ValidInstallComponent(input.Component) {
			transport.WriteError(w, http.StatusBadRequest, "请选择要安装的工具版本")
			return
		}
		if input.Background {
			startToolOperation(w, operations, toolinstall.ToolOperationTarget{
				Provider: provider, Version: input.Version, Update: input.Update, Component: input.Component,
			}, func(ctx context.Context) (toolinstall.ToolOperationResult, error) {
				_, err := releases.Install(ctx, provider, input.Version, input.Component)
				if err != nil && !errors.Is(err, toolrelease.ErrInstalling) && !errors.Is(err, toolrelease.ErrReleaseChanged) {
					err = errors.New("工具或依赖未安装完成，请检查本机程序、网络及平台后重试")
				}
				return toolinstall.ToolOperationResult{}, err
			})
			return
		}
		_, err := releases.Install(r.Context(), provider, input.Version, input.Component)
		switch {
		case errors.Is(err, toolrelease.ErrInstalling), errors.Is(err, toolrelease.ErrReleaseChanged):
			transport.WriteError(w, http.StatusConflict, err.Error())
		case err != nil:
			transport.WriteError(w, http.StatusBadGateway, "工具或依赖未安装完成，请检查本机程序、网络及平台后重试")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
}

// registerTerminalPreparation 读取终端自动准备的共享状态或受理用户明确触发的准备。
func registerTerminalPreparation(mux *http.ServeMux, releases *toolrelease.ToolReleases) {
	const path = "/api/v1/settings/terminal-preparation"
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		if transport.RequireToolOrigin(w, r) {
			transport.WriteJSON(w, http.StatusOK, releases.TerminalPreparation())
		}
	})
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		view, err := releases.StartTerminalPreparation(r.Context())
		if err != nil {
			transport.WriteError(w, http.StatusConflict, "本机服务当前无法准备终端依赖")
			return
		}
		transport.WriteJSON(w, http.StatusAccepted, view)
	})
}

// startToolOperation 登记已经校验的安装请求并返回可恢复的任务状态。
func startToolOperation(w http.ResponseWriter, operations *toolinstall.ToolOperations, target toolinstall.ToolOperationTarget, install func(context.Context) (toolinstall.ToolOperationResult, error)) {
	view, err := operations.Start(target, install)
	if err != nil {
		transport.WriteError(w, http.StatusConflict, err.Error())
		return
	}
	transport.WriteJSON(w, http.StatusAccepted, view)
}
