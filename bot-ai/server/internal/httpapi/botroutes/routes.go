// Package botroutes 注册 Bot 目录、历史和对话相关 HTTP 路由。
package botroutes

import (
	"errors"
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/orchestration"
)

// Register 将 Bot 路由装配到同一个本机 HTTP mux。
//
//	botroutes.Register(mux, library, historyService, chat, streams, engine)
func Register(mux *http.ServeMux, library *catalog.Service, historyService *history.Service, chat *botchat.ChatService, streams *conversation.TurnStreams, engine *orchestration.Service) {
	registerBots(mux, library)
	registerBotHistory(mux, historyService)
	registerConversationHistory(mux, historyService)
	registerChat(mux, chat, streams, engine)
	registerConversationSettings(mux, chat)
}

// finishBotError 映射 Bot 自有冲突，其余错误沿用共享响应。
func finishBotError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, catalog.ErrConflict), errors.Is(err, history.ErrConversationLimit), errors.Is(err, botchat.ErrChatRetry),
		errors.Is(err, history.ErrFollowupUnavailable), errors.Is(err, chatsettings.ErrConflict):
		transport.WriteError(w, http.StatusConflict, err.Error())
		return false
	default:
		return transport.FinishError(w, err)
	}
}
