package botroutes

import (
	"net/http"
	"strconv"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
)

// registerBotHistory 提供会话读写入口和已归档的消息分页。
func registerBotHistory(mux *http.ServeMux, historyService *history.Service) {
	mux.HandleFunc("GET /api/v1/bots/{id}/conversations", func(w http.ResponseWriter, r *http.Request) {
		items, err := historyService.Conversations(r.Context(), r.PathValue("id"))
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, items)
		}
	})
	mux.HandleFunc("POST /api/v1/bots/{id}/conversations", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// RequestID 是客户端生成的幂等 UUID v4。
			RequestID string `json:"requestId"`
		}
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		item, err := historyService.CreateConversation(r.Context(), r.PathValue("id"), input.RequestID)
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, item)
		}
	})
	mux.HandleFunc("POST /api/v1/bots/{id}/conversations/{conversation}/selection", func(w http.ResponseWriter, r *http.Request) {
		if transport.ReadJSON(w, r, &struct{}{}) &&
			finishBotError(w, historyService.SelectConversation(r.Context(), r.PathValue("id"), r.PathValue("conversation"))) {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("GET /api/v1/bots/{id}/conversations/{conversation}/messages", func(w http.ResponseWriter, r *http.Request) {
		var before int64
		if values, exists := r.URL.Query()["before"]; exists {
			if len(values) != 1 {
				transport.WriteError(w, http.StatusBadRequest, "消息游标无效")
				return
			}
			parsed, err := strconv.ParseInt(values[0], 10, 64)
			if err != nil || parsed < 1 {
				transport.WriteError(w, http.StatusBadRequest, "消息游标无效")
				return
			}
			before = parsed
		}
		page, err := historyService.Messages(r.Context(), r.PathValue("id"), r.PathValue("conversation"), before)
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, page)
		}
	})
	mux.HandleFunc("PUT /api/v1/bots/{id}/conversations/{conversation}/messages/{reply}/result", func(w http.ResponseWriter, r *http.Request) {
		if transport.ReadJSON(w, r, &struct{}{}) &&
			finishBotError(w, historyService.AcceptResult(r.Context(), r.PathValue("id"), r.PathValue("conversation"), r.PathValue("reply"))) {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("GET /api/v1/bots/{id}/conversations/{conversation}/messages/{reply}/followup", func(w http.ResponseWriter, r *http.Request) {
		draft, err := historyService.PrepareFollowup(r.Context(), r.PathValue("id"), r.PathValue("conversation"), r.PathValue("reply"))
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, draft)
		}
	})
}
