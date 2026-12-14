package botroutes

import (
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
)

// registerConversationHistory 提供历史抽屉的有界查询、只读预览及原会话定位。
func registerConversationHistory(mux *http.ServeMux, historyService *history.Service) {
	mux.HandleFunc("POST /api/v1/conversation-history/query", func(w http.ResponseWriter, r *http.Request) {
		var query history.HistoryQuery
		if !transport.ReadJSON(w, r, &query) {
			return
		}
		result, err := historyService.ConversationHistory(r.Context(), query)
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, result)
		}
	})
	mux.HandleFunc("GET /api/v1/conversation-history/{id}/preview", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var result history.HistoryPreview
		var err error
		if before := r.URL.Query().Get("before"); before != "" {
			result, err = historyService.EarlierHistory(r.Context(), id, before)
		} else {
			result, err = historyService.PreviewHistory(r.Context(), id)
		}
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, result)
		}
	})
	mux.HandleFunc("POST /api/v1/conversation-history/{id}/locate", func(w http.ResponseWriter, r *http.Request) {
		if !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		address, err := historyService.LocateHistory(r.Context(), r.PathValue("id"))
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, address)
		}
	})
}
