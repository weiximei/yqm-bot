package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// WriteTurnStream 受理后台轮次并将浏览器请求作为可独立取消的首个读者。
func WriteTurnStream(w http.ResponseWriter, r *http.Request, streams *conversation.TurnStreams, key conversation.StreamKey, send func(context.Context, func(conversation.TurnEvent) error) error, finish func(http.ResponseWriter, error) bool) {
	stream, err := StartTurnStream(streams, key, send)
	if err != nil {
		finish(w, err)
		return
	}
	serveTurnStream(w, r, stream, finish)
}

// StartTurnStream 将聊天和 worktree 批注交接登记到相同的可重连执行流。
func StartTurnStream(streams *conversation.TurnStreams, key conversation.StreamKey, send func(context.Context, func(conversation.TurnEvent) error) error) (*conversation.TurnStream, error) {
	return streams.Start(key, func(ctx context.Context, stream *conversation.TurnStream) error {
		return send(ctx, func(event conversation.TurnEvent) error {
			var frame bytes.Buffer
			encoder := json.NewEncoder(&frame)
			encoder.SetEscapeHTML(false)
			if err := encoder.Encode(event); err != nil {
				return err
			}
			stream.Push(frame.Bytes())
			return nil
		})
	})
}

// RegisterTurnStreams 装配只读发现及重连，避免重放发送请求。
func RegisterTurnStreams(mux *http.ServeMux, streams *conversation.TurnStreams) {
	const prefix = "/api/v1/live-turns/"
	mux.HandleFunc("GET "+prefix+"{scope}", func(w http.ResponseWriter, r *http.Request) {
		scope := conversation.StreamScope(r.PathValue("scope"))
		if !RequireLocalRead(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		WriteJSON(w, http.StatusOK, streams.Active(scope))
	})
	mux.HandleFunc("GET "+prefix+"{scope}/{owner}/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !RequireLocalRead(w, r) {
			return
		}
		key := conversation.StreamKey{Scope: conversation.StreamScope(r.PathValue("scope")), Owner: r.PathValue("owner"), ID: r.PathValue("id")}
		if stream := streams.Find(key); stream != nil {
			serveTurnStream(w, r, stream, FinishError)
		} else {
			WriteError(w, http.StatusNotFound, "轮次已结算，请查看会话历史")
		}
	})
}

// RequireLocalRead 拒绝来自其他网站的浏览器读取，保留本机客户端和测试入口。
func RequireLocalRead(w http.ResponseWriter, r *http.Request) bool {
	if !RequireToolOrigin(w, r) {
		return false
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		WriteError(w, http.StatusForbidden, "仅本机工作台可以读取进行中的任务")
		return false
	}
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	return true
}

// serveTurnStream 从首帧交付有序 NDJSON。读取和写入失败只结束本次订阅。
func serveTurnStream(w http.ResponseWriter, r *http.Request, stream *conversation.TurnStream, finish func(http.ResponseWriter, error) bool) {
	controller := http.NewResponseController(w)
	started := false
	var err error
	for cursor := 0; ; cursor++ {
		var frame []byte
		frame, err = stream.Read(r.Context(), cursor)
		if err != nil || frame == nil {
			break
		}
		if err = controller.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
			return
		}
		if !started {
			w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			started = true
		}
		if _, err := w.Write(frame); err != nil {
			return
		}
		if err := controller.Flush(); err != nil {
			return
		}
		if err := controller.SetWriteDeadline(time.Time{}); err != nil {
			return
		}
	}
	if err == nil || r.Context().Err() != nil {
		return
	}
	if started {
		log.Print("对话响应在终态确认前结束")
		return
	}
	if errors.Is(err, conversation.ErrReplayExpired) {
		WriteError(w, http.StatusConflict, err.Error())
		return
	}
	if errors.Is(err, ai.ErrUnavailable) {
		WriteError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	finish(w, err)
}
