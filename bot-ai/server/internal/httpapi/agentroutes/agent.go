// Package agentroutes 注册 Agent 会话、草稿、附件及模型流式接口。
package agentroutes

import (
	"context"
	"errors"
	"mime"
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/orchestration"
)

// Register 将 Agent 会话、草稿和流式任务接口装配到本机 mux。
//
//	agentroutes.Register(mux, agentService, streams, engine)
func Register(mux *http.ServeMux, service *agent.Service, streams *conversation.TurnStreams, engine *orchestration.Service) {
	if service == nil {
		return
	}
	mux.HandleFunc("GET /api/v1/agent/terminals", func(w http.ResponseWriter, r *http.Request) {
		if transport.RequireLocalRead(w, r) {
			w.Header().Set("Cache-Control", "no-store")
			transport.WriteJSON(w, http.StatusOK, service.ActiveTerminals())
		}
	})
	mux.HandleFunc("GET /api/v1/agent/providers", func(w http.ResponseWriter, r *http.Request) {
		items, err := service.Providers(r.Context())
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, items)
		}
	})
	mux.HandleFunc("GET /api/v1/agent/sessions", func(w http.ResponseWriter, r *http.Request) {
		items, err := service.SearchHistory(r.Context(), r.URL.Query().Get("query"))
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, items)
		}
	})
	mux.HandleFunc("POST /api/v1/agent/sessions", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// ID 是客户端分配的幂等 UUID。
			ID string `json:"id"`
			// WorkspaceID 是用户已登记的工作空间或空串。
			WorkspaceID string `json:"workspaceId"`
			// Provider 是本会话使用的 ACP 品牌。
			Provider ai.Provider `json:"provider"`
			// ConnectionID 选择命名连接，空值沿用品牌连接。
			ConnectionID string `json:"connectionId"`
			// Draft 是可选的已确认交接正文，与新会话在同一事务保存。
			Draft string `json:"draft"`
			// Attachments 为用户在交接预览中明确勾选的文件快照。
			Attachments []agent.Upload `json:"attachments"`
		}
		if !transport.ReadJSONLimit(w, r, &input, agent.AttachmentRequestLimit) {
			return
		}
		item, err := service.CreateSessionWithDraft(r.Context(), input.ID, input.WorkspaceID, input.Provider, input.ConnectionID, input.Draft, input.Attachments...)
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, item)
		}
	})
	mux.HandleFunc("GET /api/v1/agent/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		item, err := service.Session(r.Context(), r.PathValue("id"))
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, item)
		}
	})
	mux.HandleFunc("POST /api/v1/agent/sessions/{id}/terminal/resume", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		view, err := service.ResumeTerminal(r.Context(), r.PathValue("id"))
		switch {
		case errors.Is(err, terminalhistory.ErrTerminalResumeUnavailable), errors.Is(err, terminal.ErrTerminalBusy):
			transport.WriteError(w, http.StatusConflict, err.Error())
		case errors.Is(err, terminal.ErrTerminalMissing):
			transport.WriteError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, ai.ErrWorkspaceUnavailable):
			transport.WriteError(w, http.StatusBadRequest, err.Error())
		default:
			if transport.FinishError(w, err) {
				transport.WriteJSON(w, http.StatusOK, view)
			}
		}
	})
	mux.HandleFunc("DELETE /api/v1/agent/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		if transport.RequireToolOrigin(w, r) && transport.FinishError(w, service.DeleteSession(r.Context(), r.PathValue("id"))) {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("PUT /api/v1/agent/sessions/{id}/archive", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// Archived 是用户确认要保存的归档状态。
			Archived *bool `json:"archived"`
		}
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		if input.Archived == nil {
			transport.WriteError(w, http.StatusBadRequest, "请提供归档状态")
			return
		}
		item, err := service.Archive(r.Context(), r.PathValue("id"), *input.Archived)
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, item)
		}
	})
	mux.HandleFunc("PUT /api/v1/agent/sessions/{id}/turns/{reply}/accept", func(w http.ResponseWriter, r *http.Request) {
		if transport.ReadJSON(w, r, &struct{}{}) && transport.FinishError(w, service.AcceptResult(r.Context(), r.PathValue("id"), r.PathValue("reply"))) {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("GET /api/v1/agent/sessions/{id}/artifact", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		value, err := service.ReadArtifact(r.Context(), r.PathValue("id"), r.URL.Query().Get("path"))
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, value)
		}
	})
	mux.HandleFunc("POST /api/v1/agent/sessions/{id}/artifact/reveal", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// Path 限定为用户明确打开的项目相对文件。
			Path string `json:"path"`
		}
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &input) {
			return
		}
		err := service.RevealArtifact(r.Context(), r.PathValue("id"), input.Path)
		if errors.Is(err, ai.ErrWorkspaceUnavailable) {
			transport.WriteError(w, http.StatusServiceUnavailable, "当前系统未能打开项目文件夹")
		} else if transport.FinishError(w, err) {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("GET /api/v1/agent/sessions/{id}/attachments/{attachment}", func(w http.ResponseWriter, r *http.Request) {
		item, data, err := service.ReadAttachment(r.Context(), r.PathValue("id"), r.PathValue("attachment"))
		if !transport.FinishError(w, err) {
			return
		}
		disposition := "attachment"
		if item.MediaType != "text/plain" && r.URL.Query().Get("download") != "1" {
			disposition = "inline"
		}
		w.Header().Set("Content-Type", item.MediaType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": item.Name}))
		_, _ = w.Write(data)
	})
	mux.HandleFunc("GET /api/v1/agent/sessions/{id}/turns", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if r.URL.Query().Get("paged") == "true" {
			page, err := service.TurnPage(r.Context(), id, r.URL.Query().Get("before"))
			if transport.FinishError(w, err) {
				transport.WriteJSON(w, http.StatusOK, page)
			}
			return
		}
		var items []agent.Turn
		var err error
		if before := r.URL.Query().Get("before"); before != "" {
			items, err = service.EarlierTurns(r.Context(), id, before)
		} else {
			items, err = service.Turns(r.Context(), id)
		}
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, items)
		}
	})
	mux.HandleFunc("PUT /api/v1/agent/sessions/{id}/draft", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// Revision 是已读草稿的修订。
			Revision int64 `json:"revision"`
			// Draft 是用户明确保存的纯文本。
			Draft *string `json:"draft"`
		}
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		if input.Draft == nil {
			transport.WriteError(w, http.StatusBadRequest, "请提供保存的草稿")
			return
		}
		item, err := service.SaveDraft(r.Context(), r.PathValue("id"), input.Revision, *input.Draft)
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, item)
		}
	})
	sendTurn := func(w http.ResponseWriter, r *http.Request) {
		var input agent.Input
		if !transport.ReadJSONLimit(w, r, &input, agent.AttachmentRequestLimit) {
			return
		}
		start := transport.FeedbackTime(r)
		owner := r.PathValue("id")
		key := conversation.StreamKey{Scope: conversation.StreamAgent, Owner: owner, ID: input.ID}
		transport.WriteTurnStream(w, r, streams, key, func(ctx context.Context, emit func(conversation.TurnEvent) error) error {
			return engine.Native(conversation.WithFeedback(ctx, start), key, func(execution context.Context, deliver func(conversation.TurnEvent) error) error {
				return service.Send(execution, owner, input, deliver)
			}, emit)
		}, transport.FinishError)
	}
	mux.HandleFunc("POST /api/v1/agent/sessions/{id}/turns", sendTurn)
	mux.HandleFunc("POST /api/v2/agent/sessions/{id}/turns", sendTurn)
	mux.HandleFunc("POST /api/v1/agent/sessions/{id}/turns/{reply}/native", transport.ControlNative(service.Control))
	mux.HandleFunc("POST /api/v1/agent/turns/{id}/stop", func(w http.ResponseWriter, r *http.Request) {
		if transport.ReadJSON(w, r, &struct{}{}) && transport.FinishError(w, service.Stop(r.PathValue("id"))) {
			engine.WithdrawFeedback(r.PathValue("id"))
			w.WriteHeader(http.StatusAccepted)
		}
	})
}
