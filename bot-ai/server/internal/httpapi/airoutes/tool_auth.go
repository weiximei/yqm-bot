package airoutes

import (
	"errors"
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
)

// registerToolAuth 提供固定原生 CLI 登录和已确认的退出动作。
func registerToolAuth(mux *http.ServeMux, chat *botchat.ChatService) {
	const path = "/api/v1/settings/ai/auth"
	mux.HandleFunc("POST "+path+"/claude/system-terminal", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		if err := chat.OpenClaudeLoginTerminal(r.Context(), r.URL.Query().Get("profile")); err != nil {
			writeToolAuth(w, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST "+path+"/login", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// ID 是本次操作唯一的随机标识，重复提交可读同一等待任务。
			ID string `json:"id"`
		}
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &input) {
			return
		}
		view, err := chat.StartToolLogin(r.Context(), settingsProvider(r), input.ID, r.URL.Query().Get("profile"))
		writeToolAuth(w, view, err)
	})
	mux.HandleFunc("GET "+path+"/login/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		view, err := chat.ToolLogin(settingsProvider(r), r.PathValue("id"), r.URL.Query().Get("profile"))
		writeToolAuth(w, view, err)
	})
	mux.HandleFunc("POST "+path+"/login/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		view, err := chat.CancelToolLogin(settingsProvider(r), r.PathValue("id"), r.URL.Query().Get("profile"))
		writeToolAuth(w, view, err)
	})
	mux.HandleFunc("POST "+path+"/logout", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// Confirmed 表示用户主动确认会影响该工具的本机共享账号。
			Confirmed bool `json:"confirmed"`
		}
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &input) {
			return
		}
		if !input.Confirmed {
			transport.WriteError(w, http.StatusBadRequest, "需要确认退出本机共享账号")
			return
		}
		view, err := chat.LogoutTool(r.Context(), settingsProvider(r), r.URL.Query().Get("profile"))
		writeToolAuth(w, view, err)
	})
}

// writeToolAuth 只返回公开业务状态，认证命令原始输出不进入 HTTP。
func writeToolAuth(w http.ResponseWriter, view any, err error) {
	switch {
	case err == nil:
		transport.WriteJSON(w, http.StatusOK, view)
	case errors.Is(err, adapter.ErrToolAuthBusy):
		transport.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, adapter.ErrToolAuthMissing), errors.Is(err, ai.ErrUnavailable):
		transport.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, adapter.ErrToolAuthUnsupported):
		transport.WriteError(w, http.StatusBadRequest, err.Error())
	default:
		transport.WriteError(w, http.StatusBadGateway, err.Error())
	}
}
