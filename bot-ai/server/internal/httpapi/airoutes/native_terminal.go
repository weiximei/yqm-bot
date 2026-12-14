package airoutes

import (
	"errors"
	"net/http"
	"strconv"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
)

// registerNativeTerminal 提供固定品牌和命名连接所属的原生终端，客户端无执行程序选项。
func registerNativeTerminal(mux *http.ServeMux, chat *botchat.ChatService, saveHistory terminalhistory.SaveHistory) {
	const path = "/api/v1/settings/ai/profiles/{connection}/terminal/{session}"
	terminals := chat.Profiles().Terminals()
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// WorkspaceID 是显式选择的已登记项目，空值继续使用临时目录。
			WorkspaceID string `json:"workspaceId"`
			// RecordHistory 仅 Agent 原生终端请求归档结构化会话。
			RecordHistory bool `json:"recordHistory"`
		}
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &input) {
			return
		}
		var save terminalhistory.SaveHistory
		if input.RecordHistory {
			save = saveHistory
		}
		view, err := chat.OpenNativeTerminal(r.Context(), r.PathValue("connection"), r.PathValue("session"), input.WorkspaceID, save)
		writeTerminal(w, view, err)
	})
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		cursor, err := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		if err != nil || cursor < 0 {
			transport.WriteError(w, http.StatusBadRequest, "终端输出游标无效")
			return
		}
		view, err := terminals.Read(r.Context(), r.PathValue("connection"), r.PathValue("session"), cursor)
		writeTerminal(w, view, err)
	})
	mux.HandleFunc("POST "+path+"/input", func(w http.ResponseWriter, r *http.Request) {
		var input terminal.Command
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &input) {
			return
		}
		err := terminals.Send(r.Context(), r.PathValue("connection"), r.PathValue("session"), input)
		if err != nil {
			writeTerminal(w, terminal.View{}, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST "+path+"/stop", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		view, err := terminals.Stop(r.PathValue("connection"), r.PathValue("session"))
		writeTerminal(w, view, err)
	})
}

// writeTerminal 返回当前公开状态或安全的业务错误。
func writeTerminal(w http.ResponseWriter, view terminal.View, err error) {
	if transport.WriteWorkspaceConflict(w, err) {
		return
	}
	switch {
	case err == nil:
		transport.WriteJSON(w, http.StatusOK, view)
	case errors.Is(err, terminal.ErrTerminalBusy), errors.Is(err, conversation.ErrBusy):
		transport.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ai.ErrUnsupportedOption):
		transport.WriteError(w, http.StatusBadRequest, "原生 CLI 不支持此思考等级，请调整连接设置")
	case errors.Is(err, ai.ErrWorkspaceUnavailable):
		transport.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, terminal.ErrTerminalMissing):
		transport.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, terminal.ErrTerminalRuntime):
		transport.WriteError(w, http.StatusServiceUnavailable, terminal.ErrTerminalRuntime.Error())
	default:
		transport.WriteError(w, http.StatusServiceUnavailable, "无法运行原生 CLI，请检查已安装的工具和终端运行时")
	}
}
