package botroutes

import (
	"errors"
	"net/http"
	"strconv"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/mainbot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
)

// RegisterMainBot 装配本机主对话读写与后台任务操作。
func RegisterMainBot(mux *http.ServeMux, service *mainbot.Service) {
	if service == nil {
		return
	}
	const base = "/api/v1/main-bot"
	mux.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		profile, err := service.Profile(r.Context())
		if finishMainBot(w, err) {
			transport.WriteJSON(w, http.StatusOK, profile)
		}
	})
	mux.HandleFunc("PUT "+base+"/name", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Name     string `json:"displayName"`
			Revision int    `json:"nameRevision"`
		}
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		profile, err := service.Rename(r.Context(), input.Name, input.Revision)
		if finishMainBot(w, err) {
			transport.WriteJSON(w, http.StatusOK, profile)
		}
	})
	mux.HandleFunc("GET "+base+"/messages", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		var before int64
		if value := r.URL.Query().Get("before"); value != "" {
			var err error
			before, err = strconv.ParseInt(value, 10, 64)
			if err != nil || before <= 0 {
				finishMainBot(w, mainbot.ErrInput)
				return
			}
		}
		turns, cursor, err := service.History(r.Context(), before)
		if finishMainBot(w, err) {
			transport.WriteJSON(w, http.StatusOK, struct {
				Turns  []mainbot.Turn `json:"turns"`
				Before int64          `json:"before"`
			}{turns, cursor})
		}
	})
	mux.HandleFunc("POST "+base+"/messages", func(w http.ResponseWriter, r *http.Request) {
		var input mainbot.Input
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		if finishMainBot(w, service.Submit(r.Context(), input)) {
			transport.WriteJSON(w, http.StatusAccepted, struct {
				ID string `json:"messageId"`
			}{input.ID})
		}
	})
	mux.HandleFunc("POST "+base+"/tasks/{id}/stop", func(w http.ResponseWriter, r *http.Request) {
		if !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		if finishMainBot(w, service.Stop(r.PathValue("id"))) {
			transport.WriteJSON(w, http.StatusAccepted, struct{}{})
		}
	})
}

// finishMainBot 映射可纠正的输入与并发错误，其他错误交给共享处理。
func finishMainBot(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, mainbot.ErrInput):
		transport.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, mainbot.ErrConflict), errors.Is(err, conversation.ErrBusy):
		transport.WriteError(w, http.StatusConflict, err.Error())
	default:
		return finishBotError(w, err)
	}
	return false
}
