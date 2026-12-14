// Package mcproutes 装配公共 MCP 服务器设置与主动检查接口。
package mcproutes

import (
	"errors"
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers"
)

// path 是 MCP 设置资源同源路径。
const path = "/api/v1/settings/mcp-servers"

// Register 建立设置读写、无副作用导入预览及显式连接检查路由。
//
//	mcproutes.Register(mux, mcpservers.New(db, dataDir))
func Register(mux *http.ServeMux, service *mcpservers.Service) {
	if service == nil {
		return
	}
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		items, err := service.List(r.Context())
		respond(w, http.StatusOK, items, err)
	})
	mux.HandleFunc("GET "+path+"/overview", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		overview, err := service.Overview(r.Context())
		respond(w, http.StatusOK, overview, err)
	})
	mux.HandleFunc("POST "+path+"/parse", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// Text 是用户粘贴且尚未保存的配置。
			Text string `json:"text"`
		}
		if !read(w, r, &input) {
			return
		}
		items, err := service.Parse(r.Context(), input.Text)
		respond(w, http.StatusOK, items, err)
	})
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// Drafts 为同一批已经确认的服务器。
			Drafts []mcpservers.Draft `json:"drafts"`
			// Enabled 指定是否开启本批服务器。
			Enabled bool `json:"enabled"`
		}
		if !read(w, r, &input) {
			return
		}
		items, err := service.Create(r.Context(), input.Drafts, input.Enabled)
		respond(w, http.StatusCreated, items, err)
	})
	mux.HandleFunc("PUT "+path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// Draft 是修改后完整配置，省略秘密保留原凭据。
			Draft mcpservers.Draft `json:"draft"`
			// Enabled 是更新后的全局启用状态。
			Enabled bool `json:"enabled"`
			// Revision 是用户编辑所基于的修订。
			Revision int64 `json:"revision"`
		}
		if !read(w, r, &input) {
			return
		}
		item, err := service.Update(r.Context(), r.PathValue("id"), input.Revision, input.Draft, input.Enabled)
		respond(w, http.StatusOK, item, err)
	})
	mux.HandleFunc("DELETE "+path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		var input revision
		if !read(w, r, &input) {
			return
		}
		respond(w, http.StatusNoContent, nil, service.Remove(r.Context(), r.PathValue("id"), input.Value))
	})
	mux.HandleFunc("POST "+path+"/{id}/check", func(w http.ResponseWriter, r *http.Request) {
		var input revision
		if !read(w, r, &input) {
			return
		}
		item, err := service.Probe(r.Context(), r.PathValue("id"), input.Value)
		respond(w, http.StatusOK, item, err)
	})
}

// revision 绑定删除或检查请求所针对的已保存配置版本。
type revision struct {
	// Value 是读取时取得的十进制修订号。
	Value int64 `json:"revision"`
}

// read 复用工作台本机工具接口的同源及 JSON 限制。
func read(w http.ResponseWriter, r *http.Request, input any) bool {
	return transport.RequireToolOrigin(w, r) && transport.ReadJSON(w, r, input)
}

// respond 输出稳定的业务错误，避免将加密、数据库或上游细节暴露给客户端。
func respond(w http.ResponseWriter, success int, value any, err error) {
	switch {
	case err == nil && success == http.StatusNoContent:
		w.WriteHeader(success)
	case err == nil:
		transport.WriteJSON(w, success, value)
	case errors.Is(err, mcpservers.ErrInput):
		transport.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, mcpservers.ErrMissing):
		transport.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, mcpservers.ErrConflict), errors.Is(err, mcpservers.ErrBusy):
		transport.WriteError(w, http.StatusConflict, err.Error())
	default:
		transport.WriteError(w, http.StatusInternalServerError, "无法访问本机 MCP 设置")
	}
}
