// Package visualizationroutes 提供聊天产物的同源只读接口。
package visualizationroutes

import (
	"encoding/json"
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation/visualization"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
)

// payload 将片段作为 JSON 数据交付给工作台，直接访问接口不会执行 HTML。
type payload struct {
	// HTML 是已归档的不可信 UTF-8 片段，只能在隔离容器内执行。
	HTML string `json:"html"`
}

// Register 绑定仅接受随机产物 ID 的读取接口。
//
//	visualizationroutes.Register(mux, visualization.New(dataDir))
func Register(mux *http.ServeMux, store *visualization.Store) {
	if store == nil {
		return
	}
	mux.HandleFunc("GET /api/v1/chat-visualizations/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		html, err := store.Read(r.Context(), r.PathValue("id"))
		if err != nil {
			transport.WriteError(w, http.StatusNotFound, "可视化结果不可用")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(payload{HTML: html})
	})
}
