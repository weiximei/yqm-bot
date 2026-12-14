package desktoproutes

import (
	"crypto/subtle"
	"net/http"
)

// RegisterShutdown 为原生 Desktop 注册带进程级凭据的关闭请求。缺少凭据或退出回调时不启用路由。
// 通过原生请求身份和凭据核验后，先返回 202 再通知命令入口关闭。回调应可重复调用并立即返回。
//
//	desktoproutes.RegisterShutdown(mux, controlToken, cancelService)
func RegisterShutdown(mux *http.ServeMux, token string, shutdown func()) {
	if token == "" || shutdown == nil {
		return
	}
	mux.HandleFunc("POST /api/v1/desktop/shutdown", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		// WebView 和普通 Web 页面只能访问业务接口，关闭凭据只通过原生 Go 客户端发送。
		if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" ||
			subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "无法验证桌面关闭请求", http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		shutdown()
	})
}
