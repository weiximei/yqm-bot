package workbenchroutes

import (
	"errors"
	"net/http"
	"path/filepath"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/gittool"
)

// RegisterWorktreeReview 装配已登记 Git 工作区的审查和显式确认入口。
func RegisterWorktreeReview(mux *http.ServeMux, projects *workspace.Service, git *gittool.Service, budget *conversation.Budget, agents *agent.Service) {
	if projects == nil || git == nil || budget == nil {
		return
	}
	mux.HandleFunc("GET /api/v1/settings/workspaces/{id}/git/targets", func(w http.ResponseWriter, r *http.Request) {
		source, err := projects.Find(r.Context(), r.PathValue("id"))
		if !transport.FinishError(w, err) {
			return
		}
		if err := workspace.ValidateTaskWorkspace(r.Context(), source); err != nil {
			writeGitReview(w, gittool.Review{}, err)
			return
		}
		items, err := projects.Workspaces(r.Context())
		if !transport.FinishError(w, err) {
			return
		}
		// 若原检出有多个子目录登记，原项目身份优先用于默认选择。
		ordered := make([]gittool.TargetCandidate, 0, len(items))
		if source.Worktree != nil {
			for _, item := range items {
				if item.ID == source.Worktree.ProjectID {
					ordered = append(ordered, gittool.TargetCandidate{ID: item.ID, Directory: item.Root})
					break
				}
			}
		}
		for _, item := range items {
			if item.ID != source.ID && (source.Worktree == nil || item.ID != source.Worktree.ProjectID) {
				ordered = append(ordered, gittool.TargetCandidate{ID: item.ID, Directory: item.Root})
			}
		}
		targets, err := git.ReviewTargets(r.Context(), source.Root, ordered)
		if err != nil {
			writeGitReview(w, gittool.Review{}, err)
			return
		}
		transport.WriteJSON(w, http.StatusOK, targets)
	})
	mux.HandleFunc("GET /api/v1/settings/workspaces/{id}/git/review", func(w http.ResponseWriter, r *http.Request) {
		source, target, items, ok := reviewWorkspaces(w, r, projects, r.URL.Query().Get("targetId"))
		if !ok {
			return
		}
		read := git.ReviewWorktree
		if r.URL.Query().Get("summary") == "true" {
			read = git.SummarizeWorktree
		}
		view, err := read(r.Context(), source, target)
		if err == nil && view.State == gittool.PendingReview &&
			reviewWorktreeInUse(budget, agents, items, view.Source.Directory, view.Target.Directory) {
			view.State = gittool.ReviewInUse
		}
		writeGitReview(w, view, err)
	})
	mux.HandleFunc("POST /api/v1/settings/workspaces/{id}/git/merge", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// TargetID 是另一个已登记的项目，路径从服务端读取。
			TargetID string `json:"targetId"`
			gittool.Confirmation
		}
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &input, 4096) {
			return
		}
		source, target, items, ok := reviewWorkspaces(w, r, projects, input.TargetID)
		if !ok {
			return
		}
		// 合并期间阻止新的模型轮次进入，Git 仍自行检查外部改动。
		release := budget.TryWorkspaceMaintenance()
		if release == nil {
			writeGitReview(w, gittool.Review{}, gittool.ErrReviewBusy)
			return
		}
		defer release()
		view, err := git.ConfirmWorktreeMerge(r.Context(), source, target, input.Confirmation, func(from, into string) bool {
			return reviewWorktreeInUse(budget, agents, items, from, into)
		})
		writeGitReview(w, view, err)
	})
}

// reviewWorktreeInUse 检查源或目标目录是否仍有本机模型轮次或可连接的原生终端。
func reviewWorktreeInUse(budget *conversation.Budget, agents *agent.Service, items []workspace.Workspace, from, into string) bool {
	left, right := budget.WorkspaceActivity(from), budget.WorkspaceActivity(into)
	if left.Agent+left.Bot+right.Agent+right.Bot != 0 {
		return true
	}
	if agents == nil {
		return false
	}
	for _, terminal := range agents.ActiveTerminals() {
		for _, item := range items {
			if item.ID == terminal.WorkspaceID &&
				(pathWithin(from, item.Root) || pathWithin(item.Root, from) || pathWithin(into, item.Root) || pathWithin(item.Root, into)) {
				return true
			}
		}
	}
	return false
}

// reviewWorkspaces 只从同一份登记快照解析源、目标和可能使用它们的终端。
func reviewWorkspaces(w http.ResponseWriter, r *http.Request, projects *workspace.Service, targetID string) (string, string, []workspace.Workspace, bool) {
	if targetID == "" || targetID == r.PathValue("id") {
		transport.WriteError(w, http.StatusBadRequest, "请选择另一个已登记的目标工作空间")
		return "", "", nil, false
	}
	items, err := projects.Workspaces(r.Context())
	if !transport.FinishError(w, err) {
		return "", "", nil, false
	}
	var source, target workspace.Workspace
	for _, item := range items {
		switch item.ID {
		case r.PathValue("id"):
			source = item
		case targetID:
			target = item
		}
	}
	if source.ID == "" || target.ID == "" {
		transport.WriteError(w, http.StatusNotFound, "找不到源或目标工作空间")
		return "", "", nil, false
	}
	for _, item := range []workspace.Workspace{source, target} {
		if err := workspace.ValidateTaskWorkspace(r.Context(), item); err != nil {
			writeGitReview(w, gittool.Review{}, err)
			return "", "", nil, false
		}
	}
	return source.Root, target.Root, items, true
}

// pathWithin 判断两个规范路径是否相同或有父子关系。
func pathWithin(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && filepath.IsLocal(relative)
}

// writeGitReview 保留业务冲突的结构化审查结果，失败只显示公开说明。
func writeGitReview(w http.ResponseWriter, view gittool.Review, err error) {
	switch {
	case err == nil:
		transport.WriteJSON(w, http.StatusOK, view)
	case errors.Is(err, gittool.ErrReviewInvalid):
		transport.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, gittool.ErrReviewChanged), errors.Is(err, gittool.ErrReviewBusy):
		transport.WriteError(w, http.StatusConflict, err.Error())
	default:
		transport.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	}
}
