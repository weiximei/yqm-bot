package localservice

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestFrontendForReusesAPIServer 验证页面同源接入、代理复用和外部来源隔离。
func TestFrontendForReusesAPIServer(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://"+r.Host {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = fmt.Fprint(w, r.URL.RequestURI())
	}))
	t.Cleanup(backend.Close)
	assets := t.TempDir()
	if err := os.WriteFile(filepath.Join(assets, "index.html"), []byte("desktop bundle"), 0o600); err != nil {
		t.Fatal(err)
	}
	original := Workbench{Origin: backend.URL, DataID: strings.Repeat("a", 64)}
	view, frontend, err := FrontendFor(t.Context(), original, nil, assets)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = frontend.Close() })
	if view.Origin == original.Origin || view.DataID != original.DataID {
		t.Fatalf("无效的桌面接入信息: %+v", view)
	}
	next, reused, err := FrontendFor(t.Context(), original, frontend, "")
	if err != nil || next != view || reused != frontend {
		t.Fatalf("重开应复用同一前端来源: %+v, %v", next, err)
	}
	request := func(path, origin string) (int, string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, view.Origin+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", origin)
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(data)
	}
	if status, body := request("/", ""); status != http.StatusOK || body != "desktop bundle" {
		t.Fatalf("桌面资产未被提供：%d, %q", status, body)
	}
	if status, body := request("/api/v1/agent?active=1", view.Origin); status != http.StatusOK || body != "/api/v1/agent?active=1" {
		t.Fatalf("同源请求未带正确的上游身份：%d, %q", status, body)
	}
	if status, _ := request("/api/v1/agent", "http://example.invalid"); status != http.StatusForbidden {
		t.Fatalf("第三方来源不应被转换为同源：%d", status)
	}
}

// TestFrontendProxyCancellation 验证进行中的请求取消时不写错误响应，上游断开时仍返回 502。
func TestFrontendProxyCancellation(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	upstreamCanceled := make(chan struct{})
	backend := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		cancel()
		<-r.Context().Done()
		close(upstreamCanceled)
	}))
	t.Cleanup(backend.Close)
	frontend, err := serveFrontend(t.Context(), backend.URL, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = frontend.Close() })

	req := httptest.NewRequestWithContext(requestCtx, http.MethodGet, frontend.origin+"/api/test", nil)
	canceled := httptest.NewRecorder()
	canceled.Code = 0 // 用零值区分请求结束和实际写回状态码。
	frontend.server.Handler.ServeHTTP(canceled, req)
	select {
	case <-upstreamCanceled:
	case <-ctx.Done():
		t.Fatal("上游未收到请求取消")
	}
	if canceled.Code != 0 {
		t.Fatalf("已取消的请求写回了 HTTP %d", canceled.Code)
	}

	backend.Close()
	req = httptest.NewRequestWithContext(ctx, http.MethodGet, frontend.origin+"/api/test", nil)
	failed := httptest.NewRecorder()
	frontend.server.Handler.ServeHTTP(failed, req)
	if failed.Code != http.StatusBadGateway {
		t.Fatalf("上游不可达时应返回 HTTP 502，实际为 %d", failed.Code)
	}
}

// TestFrontendForPrefersCurrentBuild 确认服务提供旧页面时，Desktop 使用新资源并继续代理原服务。
func TestFrontendForPrefersCurrentBuild(t *testing.T) {
	const current = `<script type="module" src="/assets/current.js"></script>`
	assets := t.TempDir()
	if err := os.WriteFile(filepath.Join(assets, "index.html"), []byte(current), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, hosted string
		reuse        bool
	}{
		{name: "同一构建保留来源", hosted: current, reuse: true},
		{name: "旧构建改用桌面资源", hosted: `<script type="module" src="/assets/old.js"></script>`},
	} {
		t.Run(test.name, func(t *testing.T) {
			backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, test.hosted)
			}))
			t.Cleanup(backend.Close)
			original := Workbench{Origin: backend.URL, HasWeb: true}
			view, frontend, err := FrontendFor(t.Context(), original, nil, assets)
			if err != nil {
				t.Fatal(err)
			}
			if frontend != nil {
				t.Cleanup(func() { _ = frontend.Close() })
			}
			if (view.Origin == original.Origin) != test.reuse || (frontend == nil) != test.reuse {
				t.Fatalf("前端来源选择错误: %s (复用期望 = %v)", view.Origin, test.reuse)
			}
			res, err := http.Get(view.Origin + "/")
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if err != nil || res.StatusCode != http.StatusOK || string(body) != current {
				t.Fatalf("未读取到当次构建: %d %q %v", res.StatusCode, body, err)
			}
		})
	}
}
