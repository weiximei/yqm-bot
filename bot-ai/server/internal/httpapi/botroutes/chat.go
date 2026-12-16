package botroutes

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/orchestration"
)

// registerChat 通过同源 JSON POST 受理对话及单条回复的停止请求。终态沿原 NDJSON 流返回。
func registerChat(mux *http.ServeMux, chat *botchat.ChatService, streams *conversation.TurnStreams, engine *orchestration.Service) {
	registerChatImages(mux, chat)
	sendTurn := func(w http.ResponseWriter, r *http.Request) {
		var input botchat.TurnInput
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		start := transport.FeedbackTime(r)
		owner := r.PathValue("id")
		key := conversation.StreamKey{Scope: conversation.StreamBot, Owner: owner, ID: input.ID}
		transport.WriteTurnStream(w, r, streams, key, func(ctx context.Context, emit func(conversation.TurnEvent) error) error {
			return engine.Native(conversation.WithFeedback(ctx, start), key, func(execution context.Context, deliver func(conversation.TurnEvent) error) error {
				return chat.Send(execution, owner, input, deliver)
			}, emit)
		}, finishBotError)
	}
	mux.HandleFunc("POST /api/v1/bots/{id}/chat", sendTurn)
	mux.HandleFunc("POST /api/v2/bots/{id}/chat", sendTurn)
	mux.HandleFunc("POST /api/v1/bots/{id}/chat/replies/{reply}/native", transport.ControlNative(chat.Control))
	mux.HandleFunc("POST /api/v1/bots/{id}/chat/turns/{turn}/stop", func(w http.ResponseWriter, r *http.Request) {
		if !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		err := chat.StopGroup(r.PathValue("id"), r.PathValue("turn"))
		if finishBotError(w, err) {
			engine.WithdrawFeedback(r.PathValue("turn"))
			w.WriteHeader(http.StatusAccepted)
		}
	})
	mux.HandleFunc("POST /api/v1/bots/{id}/chat/replies/{reply}/stop", func(w http.ResponseWriter, r *http.Request) {
		if !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		err := chat.StopReply(r.PathValue("id"), r.PathValue("reply"))
		if errors.Is(err, bot.ErrMissing) {
			transport.WriteError(w, http.StatusNotFound, "该回复当前无法停止")
			return
		}
		if finishBotError(w, err) {
			if id, ok := strings.CutSuffix(r.PathValue("reply"), ":assistant"); ok {
				engine.WithdrawFeedback(id)
			}
			w.WriteHeader(http.StatusAccepted)
		}
	})
}

// registerChatImages 使用受控上传和同 Bot 的读回地址，不公开本地文件路径。
func registerChatImages(mux *http.ServeMux, chat *botchat.ChatService) {
	mux.HandleFunc("POST /api/v1/bots/{id}/images/{image}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/octet-stream" {
			transport.WriteError(w, http.StatusUnsupportedMediaType, "图片上传须使用原始二进制请求")
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, botchat.MaxBotImageBytes))
		if err != nil {
			transport.WriteError(w, http.StatusBadRequest, "图片读取失败，每张最多 2 MB")
			return
		}
		item, err := chat.StageImage(r.Context(), r.PathValue("id"), r.PathValue("image"), r.URL.Query().Get("name"), data)
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusCreated, item)
		}
	})
	mux.HandleFunc("DELETE /api/v1/bots/{id}/images/{image}", func(w http.ResponseWriter, r *http.Request) {
		if finishBotError(w, chat.DiscardImage(r.Context(), r.PathValue("id"), r.PathValue("image"))) {
			w.WriteHeader(http.StatusNoContent)
		}
	})
	mux.HandleFunc("GET /api/v1/bots/{id}/images/{image}", func(w http.ResponseWriter, r *http.Request) {
		item, data, err := chat.ReadImage(r.Context(), r.PathValue("id"), r.PathValue("image"))
		if !finishBotError(w, err) {
			return
		}
		disposition := "inline"
		if r.URL.Query().Get("download") == "1" {
			disposition = "attachment"
		}
		w.Header().Set("Content-Type", item.MediaType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": item.Name}))
		_, _ = w.Write(data)
	})
}
