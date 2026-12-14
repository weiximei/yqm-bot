package workbenchroutes

import (
	"errors"
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/gittool"
)

// RegisterGit 提供本机 Git 状态和固定安装入口；项目查询只接受登记身份。
func RegisterGit(mux *http.ServeMux, projects *workspace.Service, git *gittool.Service) {
	if git == nil {
		return
	}
	mux.HandleFunc("GET /api/v1/settings/git", func(w http.ResponseWriter, r *http.Request) {
		transport.WriteJSON(w, http.StatusOK, git.Check(r.Context(), ""))
	})
	if projects != nil {
		mux.HandleFunc("GET /api/v1/settings/workspaces/{id}/git", workspaceGit(projects, git))
	}
	mux.HandleFunc("POST /api/v1/settings/git/install", func(w http.ResponseWriter, r *http.Request) {
		var input struct{}
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &input, 1024) {
			return
		}
		operation, err := git.StartInstall(r.Context())
		switch {
		case r.Context().Err() != nil:
			return
		case errors.Is(err, gittool.ErrInstallUnavailable):
			transport.WriteError(w, http.StatusConflict, err.Error())
		case err != nil:
			transport.WriteError(w, http.StatusServiceUnavailable, "本机服务正在关闭")
		default:
			transport.WriteJSON(w, http.StatusAccepted, operation)
		}
	})
}

// workspaceGit 从登记表解析项目，无权读取浏览器传来的任意路径。
func workspaceGit(projects *workspace.Service, git *gittool.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := projects.Workspaces(r.Context())
		if !transport.FinishError(w, err) {
			return
		}
		for _, item := range items {
			if item.ID == r.PathValue("id") {
				transport.WriteJSON(w, http.StatusOK, git.Check(r.Context(), item.Root))
				return
			}
		}
		transport.WriteError(w, http.StatusNotFound, "找不到已保存的工作空间")
	}
}
