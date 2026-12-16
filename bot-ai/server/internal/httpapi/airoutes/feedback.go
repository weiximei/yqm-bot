package airoutes

import (
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
)

// registerFeedback 注册仅本机同源的独立表达设置，目录探测由服务异步完成。
func registerFeedback(mux *http.ServeMux, service *aiprofile.Feedback) {
	const path = "/api/v2/settings/ai/feedback-model"
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		q := r.URL.Query()
		s := aiprofile.Selection{Provider: ai.Provider(q.Get("provider")), ID: q.Get("connectionId")}
		if !aiprofile.ValidFeedbackTarget(s) || len(q) != 1 || len(q["provider"])+len(q["connectionId"]) != 1 {
			transport.WriteError(w, 400, "请选择一个已启用的连接")
			return
		}
		view, err := service.Get(r.Context(), s)
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, 200, view)
		}
	})
	mux.HandleFunc("PUT "+path, func(w http.ResponseWriter, r *http.Request) {
		var in aiprofile.FeedbackUpdate
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &in) {
			return
		}
		view, err := service.Save(r.Context(), in)
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, 200, view)
		}
	})
}
