package workbenchroutes

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
)

// registerWorkspaces 提供本机目录浏览、登记和实时使用情况。
func registerWorkspaces(mux *http.ServeMux, workspaceService *workspace.Service, budget *conversation.Budget, testing *testingworkbench.Service) {
	if workspaceService == nil {
		return
	}
	mux.HandleFunc("POST /api/v1/settings/workspaces/browse-directory", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// Path 是本机绝对路径，空串从用户主目录开始。
			Path string `json:"path"`
		}
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &input, 16<<10) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
		defer cancel()
		view, err := workspaceService.BrowseDirectory(ctx, input.Path)
		switch {
		case r.Context().Err() != nil:
			return
		case errors.Is(err, workspace.ErrDirectoryBusy):
			transport.WriteError(w, http.StatusConflict, err.Error())
		case errors.Is(err, context.DeadlineExceeded):
			transport.WriteError(w, http.StatusGatewayTimeout, "读取目录超时，请重试")
		default:
			if transport.FinishError(w, err) {
				transport.WriteJSON(w, http.StatusOK, view)
			}
		}
	})
	mux.HandleFunc("GET /api/v1/settings/workspaces", func(w http.ResponseWriter, r *http.Request) {
		items, err := workspaceService.Workspaces(r.Context())
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, items)
		}
	})
	if budget != nil {
		mux.HandleFunc("GET /api/v1/settings/workspaces/{id}/activity", func(w http.ResponseWriter, r *http.Request) {
			expected := r.URL.Query().Get("version")
			items, err := workspaceService.Workspaces(r.Context())
			if !transport.FinishError(w, err) {
				return
			}
			for _, item := range items {
				if item.ID == r.PathValue("id") {
					if expected != "" && expected != strconv.FormatInt(item.Version, 10) {
						transport.WriteError(w, http.StatusConflict, "工作空间已在其他窗口更新，请取消当前编辑后重新读取。")
						return
					}
					transport.WriteJSON(w, http.StatusOK, budget.WorkspaceActivity(item.Root))
					return
				}
			}
			transport.WriteError(w, http.StatusNotFound, "找不到已保存的工作空间")
		})
	}
	mux.HandleFunc("POST /api/v1/settings/workspaces", saveWorkspace(workspaceService, testing, true))
	mux.HandleFunc("PUT /api/v1/settings/workspaces", saveWorkspace(workspaceService, testing, false))
}

// workspaceInput 携带公共登记及 Agent 新项目需要的测试工作台关联。
type workspaceInput struct {
	workspace.Workspace       // 项目 ID、名称、保存版本与本机路径。
	CreateTestingProject bool `json:"createTestingProject,omitempty"` // Agent 确认添加时启用。
}

// saveWorkspace 处理普通登记与 Agent 跨领域登记，由请求方法决定是否创建源码目录。
func saveWorkspace(projects *workspace.Service, testing *testingworkbench.Service, create bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input workspaceInput
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		if (create || input.CreateTestingProject) && !transport.RequireToolOrigin(w, r) {
			return
		}
		ctx := r.Context()
		var item workspace.Workspace
		var err error
		switch {
		case input.CreateTestingProject:
			if testing == nil {
				transport.WriteError(w, http.StatusServiceUnavailable, "AI 测试工作台未启用")
				return
			}
			item, err = testing.RegisterAgentWorkspace(ctx, projects, input.Workspace, create)
		case create:
			item, err = projects.CreateWorkspace(ctx, input.Workspace)
		default:
			item, err = projects.SaveWorkspace(ctx, input.Workspace)
		}
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, item)
		}
	}
}
