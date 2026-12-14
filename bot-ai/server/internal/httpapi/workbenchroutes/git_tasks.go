package workbenchroutes

import (
	"errors"
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/gittool"
)

// RegisterTaskWorktrees 提供基准选择、独立工作区创建和已登记目录的本机交接。
func RegisterTaskWorktrees(mux *http.ServeMux, projects *workspace.Service, git *gittool.Service, dataDir string, budget *conversation.Budget, agents *agent.Service) {
	if projects == nil || git == nil || dataDir == "" {
		return
	}
	mux.HandleFunc("GET /api/v1/settings/workspaces/{id}/git/bases", func(w http.ResponseWriter, r *http.Request) {
		item, err := projects.Find(r.Context(), r.PathValue("id"))
		if !transport.FinishError(w, err) {
			return
		}
		items, err := git.Bases(r.Context(), item.Root)
		if err != nil {
			transport.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		transport.WriteJSON(w, http.StatusOK, items)
	})
	mux.HandleFunc("POST /api/v1/settings/workspaces/{id}/git/worktrees", func(w http.ResponseWriter, r *http.Request) {
		var input workspace.WorktreeInput
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &input, 4096) {
			return
		}
		item, err := projects.CreateTaskWorktree(r.Context(), git, dataDir, r.PathValue("id"), input)
		switch {
		case errors.Is(err, gittool.ErrReviewInvalid), errors.Is(err, gittool.ErrReviewBusy), errors.Is(err, gittool.ErrReviewFailed):
			transport.WriteError(w, http.StatusConflict, err.Error())
		case transport.FinishError(w, err):
			transport.WriteJSON(w, http.StatusOK, item)
		}
	})
	mux.HandleFunc("POST /api/v1/settings/workspaces/{id}/reveal", func(w http.ResponseWriter, r *http.Request) {
		var input struct{}
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &input, 1024) {
			return
		}
		item, err := projects.Find(r.Context(), r.PathValue("id"))
		if !transport.FinishError(w, err) {
			return
		}
		if err := workspace.ValidateTaskWorkspace(r.Context(), item); err != nil {
			writeGitReview(w, gittool.Review{}, err)
			return
		}
		if err := gittool.RevealDirectory(r.Context(), item.Root); err != nil {
			transport.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if budget != nil {
		mux.HandleFunc("POST /api/v1/settings/workspaces/{id}/git/remove", func(w http.ResponseWriter, r *http.Request) {
			var input struct{}
			if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &input, 1024) {
				return
			}
			release := budget.TryWorkspaceMaintenance()
			if release == nil {
				writeGitReview(w, gittool.Review{}, gittool.ErrReviewBusy)
				return
			}
			defer release()
			err := projects.RemoveTaskWorktree(r.Context(), git, r.PathValue("id"), func(item workspace.Workspace) bool {
				return reviewWorktreeInUse(budget, agents, []workspace.Workspace{item}, item.Root, item.Root)
			})
			if err != nil {
				writeGitReview(w, gittool.Review{}, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}
}
