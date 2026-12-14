package botroutes

import (
	"net/http"
	"strconv"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/templates"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
)

// registerBots 装配列表查询、配置和已读动作，只由本机通用入口调用。
func registerBots(mux *http.ServeMux, library *catalog.Service) {
	mux.HandleFunc("GET /api/v1/bot-templates", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		items, err := templates.List(query.Get("q"), templates.Category(query.Get("category")))
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, items)
		}
	})
	mux.HandleFunc("GET /api/v1/bots", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		var unread bool
		if values, ok := query["unread"]; ok {
			if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
				transport.WriteError(w, http.StatusBadRequest, "未读筛选必须是 true 或 false")
				return
			}
			unread, _ = strconv.ParseBool(values[0])
		}
		view, err := library.List(r.Context(), catalog.Query{
			Search: query.Get("q"), Kind: bot.Kind(query.Get("kind")), Provider: bot.Provider(query.Get("provider")), Unread: unread,
		})
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, view)
		}
	})
	mux.HandleFunc("GET /api/v1/bots/{id}", func(w http.ResponseWriter, r *http.Request) {
		form, err := library.Detail(r.Context(), r.PathValue("id"))
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, form)
		}
	})
	mux.HandleFunc("POST /api/v1/bots", func(w http.ResponseWriter, r *http.Request) {
		saveBot(w, r, library, "")
	})
	mux.HandleFunc("PUT /api/v1/bots/{id}", func(w http.ResponseWriter, r *http.Request) {
		saveBot(w, r, library, r.PathValue("id"))
	})
	mux.HandleFunc("POST /api/v1/bots/{id}/selection", func(w http.ResponseWriter, r *http.Request) {
		if transport.ReadJSON(w, r, &struct{}{}) && finishBotError(w, library.Select(r.Context(), r.PathValue("id"))) {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("PUT /api/v1/bots/{id}/unread", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			// Unread 是显式提供的目标已读状态。
			Unread *bool `json:"unread"`
		}
		if !transport.ReadJSON(w, r, &body) {
			return
		}
		if body.Unread == nil {
			transport.WriteError(w, http.StatusBadRequest, "请提供未读状态")
			return
		}
		if finishBotError(w, library.SetUnread(r.Context(), r.PathValue("id"), *body.Unread)) {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("DELETE /api/v1/bots/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			// Version 是打开删除确认时的平台配置修订。
			Version int `json:"version"`
		}
		if transport.ReadJSON(w, r, &body) && finishBotError(w, library.Remove(r.Context(), r.PathValue("id"), body.Version)) {
			w.WriteHeader(http.StatusNoContent)
		}
	})
}

// saveBot 解析保存请求；空 id 表示新建。
func saveBot(w http.ResponseWriter, r *http.Request, library *catalog.Service, id string) {
	var form catalog.Form
	if transport.ReadJSON(w, r, &form) && finishBotError(w, library.Save(r.Context(), id, form)) {
		w.WriteHeader(http.StatusNoContent)
	}
}
