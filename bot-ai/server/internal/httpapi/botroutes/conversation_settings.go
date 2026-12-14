package botroutes

import (
	"net/http"

	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
)

// settingsRequest 保留请求字段是否存在，再转换成领域的完整设置。
type settingsRequest struct {
	// ConversationID 是可为空的首个会话标识。字段必须显式提供。
	ConversationID *string `json:"conversationId"`
	// Version 是打开面板时收到的会话设置版本，初始值为 0。
	Version *int64 `json:"version"`
	// Settings 包含本次要保存的全部设置。
	Settings struct {
		// Instructions 是补充指令，可显式提交空串。
		Instructions *string `json:"instructions"`
		// Style 是回复风格协议值。
		Style chatsettings.ReplyStyle `json:"style"`
		// Context 控制后续模型输入是否带历史，必须显式提供。
		Context *bool `json:"context"`
		// Directory 为空时跟随 Bot 默认。
		Directory *string `json:"directory"`
		// FileAccess 是文件访问设置，当前只接受只读。
		FileAccess chatsettings.FileAccess `json:"fileAccess"`
	} `json:"settings"`
}

// registerConversationSettings 装配只读查询和同源保存接口，路径下的会话归属由领域服务验证。
func registerConversationSettings(mux *http.ServeMux, chat *botchat.ChatService) {
	if chat == nil {
		return
	}
	mux.HandleFunc("GET /api/v1/bots/{id}/conversation-settings", func(w http.ResponseWriter, r *http.Request) {
		ids := r.URL.Query()["conversationId"]
		if len(ids) > 1 || len(r.URL.Query().Get("conversationId")) > 128 {
			transport.WriteError(w, http.StatusBadRequest, "会话标识无效")
			return
		}
		view, err := chat.ConversationSettings(r.Context(), r.PathValue("id"), r.URL.Query().Get("conversationId"))
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, view)
		}
	})
	mux.HandleFunc("PUT /api/v1/bots/{id}/conversation-settings", func(w http.ResponseWriter, r *http.Request) {
		var input settingsRequest
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		fields := input.Settings
		if input.ConversationID == nil || input.Version == nil || fields.Instructions == nil ||
			fields.Context == nil || fields.Directory == nil {
			transport.WriteError(w, http.StatusBadRequest, "请提供完整的对话设置")
			return
		}
		view, err := chat.SaveSettings(r.Context(), r.PathValue("id"), chatsettings.SaveConversationSettings{
			ConversationID: *input.ConversationID, Version: *input.Version,
			Settings: chatsettings.ConversationSettings{Instructions: *fields.Instructions, Style: fields.Style,
				Context: *fields.Context, Directory: *fields.Directory, FileAccess: fields.FileAccess},
		})
		if finishBotError(w, err) {
			transport.WriteJSON(w, http.StatusOK, view)
		}
	})
}
