// Package airoutes 注册 AI 连接、模型设置、工具管理及本机终端路由。
package airoutes

import (
	"net/http"

	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/toolrelease"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/toolinstall"
)

// Register 装配 AI 路由，后台安装使用与模型调用共用的维护队列。
//
//	airoutes.Register(mux, chat, releases, installations, agentService.SaveTerminalHistory)
func Register(mux *http.ServeMux, chat *botchat.ChatService, releases *toolrelease.ToolReleases, operations *toolinstall.ToolOperations, save terminalhistory.SaveHistory) {
	registerSettings(mux, chat)
	if chat == nil {
		return
	}
	registerFeedback(mux, chat.Feedback())
	registerToolAuth(mux, chat)
	if chat.Profiles() != nil {
		registerAIProfiles(mux, chat)
		registerNativeTerminal(mux, chat, save)
	}
	if releases != nil {
		registerToolReleases(mux, chat, releases, operations)
		if chat.Profiles() != nil {
			registerAICatalog(mux, chat, releases, operations)
		}
	}
}
