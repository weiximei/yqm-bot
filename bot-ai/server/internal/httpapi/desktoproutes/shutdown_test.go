package desktoproutes

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestShutdownRequiresDesktopControl 验证只有持有效凭据的原生客户端可请求退出服务。
func TestShutdownRequiresDesktopControl(t *testing.T) {
	mux := http.NewServeMux()
	called := 0
	RegisterShutdown(mux, "local-control-token", func() { called++ })
	for _, test := range []struct {
		name, auth, origin, site string
		status                   int
	}{
		{name: "未授权", status: http.StatusForbidden},
		{name: "旧凭据", auth: "Bearer previous-token", status: http.StatusForbidden},
		{name: "网页请求", auth: "Bearer local-control-token", origin: "http://127.0.0.1:8080", status: http.StatusForbidden},
		{name: "网页元数据", auth: "Bearer local-control-token", site: "same-origin", status: http.StatusForbidden},
		{name: "桌面请求", auth: "Bearer local-control-token", status: http.StatusAccepted},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/v1/desktop/shutdown", nil)
			request.Header.Set("Authorization", test.auth)
			request.Header.Set("Origin", test.origin)
			request.Header.Set("Sec-Fetch-Site", test.site)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("HTTP %d，预期 %d", response.Code, test.status)
			}
		})
	}
	if called != 1 {
		t.Fatalf("预期一次关闭请求，实际 %d", called)
	}
}
