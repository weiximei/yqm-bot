package httpapi

import (
	"log"
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/serverconfig"
)

// registerServerSettings 装配本机配置和服务重启路由。重启只使用启动方提供的入口。
func registerServerSettings(mux *http.ServeMux, config *serverconfig.Store, restart func()) {
	const path = "/api/v1/settings/server"
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		if transport.RequireToolOrigin(w, r) {
			transport.WriteJSON(w, http.StatusOK, config.Snapshot())
		}
	})
	mux.HandleFunc("PUT "+path, func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// Backend 是用户为新终端保存的选择。
			Backend terminal.Backend `json:"ptyBackend"`
		}
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &input) {
			return
		}
		if !input.Backend.Valid() {
			transport.WriteError(w, http.StatusBadRequest, "请选择有效的原生终端后端")
			return
		}
		if err := config.SetBackend(input.Backend); err != nil {
			log.Print(err)
			transport.WriteError(w, http.StatusInternalServerError, "本机服务设置保存失败")
			return
		}
		transport.WriteJSON(w, http.StatusOK, config.Snapshot())
	})
	mux.HandleFunc("POST "+path+"/restart", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// InstanceID 防止重复请求重启后续已经就绪的实例。
			InstanceID string `json:"instanceId"`
		}
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &input) {
			return
		}
		if restart == nil || input.InstanceID != config.Snapshot().InstanceID {
			transport.WriteError(w, http.StatusConflict, "本机服务实例已变更，请刷新设置后重试")
			return
		}
		transport.WriteJSON(w, http.StatusAccepted, config.Snapshot())
		restart()
	})
}
