package botroutes

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/mainbot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/orchestration"
)

// RegisterMainBot 装配本机主对话读写与后台任务操作。
//
// botroutes.RegisterMainBot(mux, mainBot, engine)
func RegisterMainBot(mux *http.ServeMux, service *mainbot.Service, engine *orchestration.Service) {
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
		if engine == nil || input.TargetID == "" && (input.NewConversation || input.ConversationID != "") {
			finishMainBot(w, mainbot.ErrInput)
			return
		}
		req := task.Request{ID: input.ID, Text: input.Text, Model: input.Model}
		if input.TargetID != "" {
			req.Target = &task.Target{Kind: task.Bot, Owner: input.TargetID, Conversation: input.ConversationID, New: input.NewConversation}
		}
		_, err := engine.Submit(r.Context(), dialogue.Main, req)
		if finishMainBot(w, err) {
			transport.WriteJSON(w, http.StatusAccepted, struct {
				ID string `json:"messageId"`
			}{input.ID})
		}
	})
	mux.HandleFunc("POST "+base+"/tasks/{id}/stop", func(w http.ResponseWriter, r *http.Request) {
		if !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		if engine == nil {
			finishMainBot(w, mainbot.ErrInput)
			return
		}
		record, err := engine.Repo.Read(r.Context(), r.PathValue("id"))
		if err == nil && record.Scope != dialogue.Main {
			err = dialogue.ErrMissing
		}
		if err == nil {
			_, err = engine.Action(r.Context(), record.ID, task.Command{ID: uuid.NewString(), RunID: record.RunID, Version: record.Version, Action: task.Stop})
		}
		if finishMainBot(w, err) {
			transport.WriteJSON(w, http.StatusAccepted, struct{}{})
		}
	})
}

// finishMainBot 映射可纠正的输入与并发错误，其他错误交给共享处理。
func finishMainBot(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, mainbot.ErrInput):
		transport.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, dialogue.ErrMissing):
		transport.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, task.ErrConflict), errors.Is(err, mainbot.ErrConflict), errors.Is(err, conversation.ErrBusy):
		transport.WriteError(w, http.StatusConflict, err.Error())
	default:
		return finishBotError(w, err)
	}
	return false
}
