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

// registerAICatalog 将只读发现、确认版本和显式连接动作分开；请求中不接受路径、包名或 argv。
func registerAICatalog(mux *http.ServeMux, chat *botchat.ChatService, releases *toolrelease.ToolReleases, operations *toolinstall.ToolOperations) {
	const path = "/api/v1/settings/ai/directory"
	profiles := chat.Profiles()
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		roster, err := chat.AIConnections(r.Context())
		if !transport.FinishError(w, err) {
			return
		}
		configured := make(map[ai.Provider]bool, len(roster.Connections))
		for _, entry := range roster.Connections {
			configured[entry.Provider] = entry.Mode != ""
		}
		view, err := profiles.Catalog(r.Context(), configured)
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, view)
		}
	})
	mux.HandleFunc("GET "+path+"/{tool}/draft", func(w http.ResponseWriter, r *http.Request) {
		if tool, ok := catalogToolRequest(w, r); ok {
			transport.WriteJSON(w, http.StatusOK, profiles.CatalogDraft(tool))
		}
	})
	mux.HandleFunc("POST "+path+"/{tool}/release", func(w http.ResponseWriter, r *http.Request) {
		tool, ok := catalogToolRequest(w, r)
		if !ok || !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		version := releases.CatalogProgram(tool).Version
		if tool.Provider != ai.ProviderExternal {
			version = chat.CheckAI(r.Context(), tool.Provider).Version
		}
		view, err := releases.CatalogLatest(r.Context(), tool, version)
		if err != nil {
			transport.WriteError(w, http.StatusBadGateway, err.Error())
			return
		}
		transport.WriteJSON(w, http.StatusOK, view)
	})
	mux.HandleFunc("POST "+path+"/{tool}/add", func(w http.ResponseWriter, r *http.Request) {
		tool, ok := catalogToolRequest(w, r)
		if !ok || !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		id, err := profiles.AddCatalog(r.Context(), tool, false)
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, catalogMutation{ProfileID: id})
		}
	})
	mux.HandleFunc("POST "+path+"/{tool}/install", func(w http.ResponseWriter, r *http.Request) {
		tool, ok := catalogToolRequest(w, r)
		var input toolInstallInput
		if !ok || !transport.ReadJSON(w, r, &input) {
			return
		}
		if input.Version == "" || !toolrelease.ValidInstallComponent(input.Component) {
			transport.WriteError(w, http.StatusBadRequest, "请先选择安装版本")
			return
		}
		// 目录发行的发布和连接保存使用同一个已确认目标。
		install := func(ctx context.Context) (toolinstall.ToolOperationResult, error) {
			var result toolinstall.ToolOperationResult
			_, err := releases.InstallCatalog(ctx, tool, input.Version, input.Component)
			if err != nil {
				return result, err
			}
			if tool.Provider == ai.ProviderExternal {
				result.ProfileID, err = profiles.AddCatalog(ctx, tool, true)
				if err != nil {
					result.Notice = "工具已安装，暂未加入工作台。请释放连接名额或检查本机运行时后，点击「添加」。"
				}
			}
			return result, nil
		}
		if input.Background {
			startToolOperation(w, operations, toolinstall.ToolOperationTarget{
				Provider: tool.Provider, Agent: tool.ID, Name: tool.Name, Guide: tool.Guide,
				Version: input.Version, Update: input.Update, Component: input.Component,
			}, install)
			return
		}
		result, err := install(r.Context())
		if errors.Is(err, toolrelease.ErrReleaseChanged) || errors.Is(err, toolrelease.ErrInstalling) {
			transport.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		if err != nil {
			transport.WriteError(w, http.StatusBadGateway, err.Error())
			return
		}
		transport.WriteJSON(w, http.StatusOK, result)
	})
}

// catalogMutation 返回已建立的连接身份，以及安装成功但添加待完成的提示。
type catalogMutation struct {
	// ProfileID 是已保存的命名连接。空值表示尚未添加。
	ProfileID string `json:"profileId"`
	// Notice 说明安装成功但连接待配置的原因。正常完成时为空。
	Notice string `json:"notice,omitempty"`
}

// catalogToolRequest 校验同源及目录项，避免后续操作接受任意程序。
func catalogToolRequest(w http.ResponseWriter, r *http.Request) (ai.CatalogTool, bool) {
	if !transport.RequireToolOrigin(w, r) {
		return ai.CatalogTool{}, false
	}
	tool, ok := ai.FindCatalogTool(ai.CatalogID(r.PathValue("tool")))
	if !ok {
		transport.WriteError(w, http.StatusNotFound, "未知的 Agent 目录项")
	}
	return tool, ok
}
