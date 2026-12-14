package localservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Frontend 持有源码开发服务或静态页面代理，两者在回环地址提供页面及同源 API。
type Frontend struct {
	// source 是已验证的上游 Go Server 来源。
	source string
	// origin 是 WebView 加载页面及调用同源 API 的地址。
	origin string
	// server 托管静态页面并代理 API。开发模式由 Vite 提供页面，此字段为空。
	server *http.Server
	// stopDev 关闭 Vite 并等待进程退出。静态模式下为空。
	stopDev func()
	// done 在页面进程退出时关闭。静态页面代理随应用上下文释放，此字段为空。
	done <-chan struct{}
}

// FrontendFor 为已验证的 Go Server 选择页面实现。源码入口使用 Vite。发行版或显式指定目录时使用静态资源，服务托管同一构建时可直接复用。
// 启动失败会返回错误。返回的 Frontend 可在重开窗口时复用，ctx 取消或显式关闭时释放页面进程或代理。
//
//	view, frontend, err := localservice.FrontendFor(ctx, target, nil, "")
func FrontendFor(ctx context.Context, target Workbench, previous *Frontend, webDir string) (Workbench, *Frontend, error) {
	if previous != nil && previous.source == target.Origin {
		select {
		case <-previous.done:
			// 开发服务异常退出后，重开窗口应重新启动它。
		default:
			target.Origin = previous.origin
			return target, previous, nil
		}
	}
	if webDir == "" {
		if source := sourceWorkspace(); source != "" {
			frontend, err := serveSourceWeb(ctx, target.Origin, filepath.Join(source, "web"))
			if err != nil {
				return Workbench{}, nil, err
			}
			target.Origin = frontend.origin
			return target, frontend, nil
		}
	}
	assets, err := resolveWebDir(webDir)
	if err != nil {
		// 兼容旧桌面壳只连接已经托管页面的服务的用法。显式指定的资源必须有效。
		if target.HasWeb && webDir == "" && errors.Is(err, os.ErrNotExist) {
			return target, nil, nil
		}
		return Workbench{}, nil, err
	}
	if target.HasWeb && servesSamePage(ctx, target.Origin, assets) {
		return target, nil, nil
	}
	frontend, err := serveFrontend(ctx, target.Origin, assets)
	if err != nil {
		return Workbench{}, nil, err
	}
	target.Origin = frontend.origin
	return target, frontend, nil
}

// servesSamePage 比对构建入口中的哈希资源引用。读取失败或服务托管其他版本时，调用方使用桌面自己的页面。
func servesSamePage(ctx context.Context, origin, assets string) bool {
	index, err := os.ReadFile(filepath.Join(assets, "index.html"))
	if err != nil {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/", nil)
	if err != nil {
		return false
	}
	client := http.Client{
		Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	hosted, err := io.ReadAll(io.LimitReader(res.Body, int64(len(index))+1))
	return err == nil && bytes.Equal(index, hosted)
}

// Close 回收桌面的页面进程或 HTTP 代理。上游 Go Server 的生命周期独立。
func (frontend *Frontend) Close() error {
	if frontend.stopDev != nil {
		frontend.stopDev()
		return nil
	}
	return frontend.server.Close()
}

// serveFrontend 同源提供随附页面和固定上游的 API。保留非同源请求的 Origin 供 Go Server 拒绝。
func serveFrontend(ctx context.Context, source, assets string) (*Frontend, error) {
	upstream, err := url.Parse(source)
	if err != nil || upstream.Scheme != "http" || upstream.Hostname() != "127.0.0.1" ||
		upstream.Port() == "" || upstream.User != nil || upstream.Path != "" || upstream.RawQuery != "" || upstream.Fragment != "" {
		return nil, errors.New("Go Server 地址必须是本机回环 HTTP 来源")
	}
	root, err := os.OpenRoot(assets)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("启动桌面前端: %w", err)
	}
	host := listener.Addr().String()
	origin := "http://" + host
	transport := &http.Transport{}
	proxy := &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(upstream)
			if req.In.Header.Get("Origin") == origin {
				req.Out.Header.Set("Origin", source)
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			// WebView 取消请求或关闭连接后，上游转发随请求上下文结束。
			if errors.Is(err, context.Canceled) && errors.Is(r.Context().Err(), context.Canceled) {
				return
			}
			log.Printf("http: proxy error: %v", err)
			w.WriteHeader(http.StatusBadGateway)
		},
	}
	files := http.FileServerFS(root.FS())
	server := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != host {
				http.Error(w, "无效的本机 Host", http.StatusForbidden)
				return
			}
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if strings.HasPrefix(r.URL.Path, "/api/") {
				proxy.ServeHTTP(w, r)
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "不支持此方法", http.StatusMethodNotAllowed)
				return
			}
			files.ServeHTTP(w, r)
		}),
	}
	frontend := &Frontend{source: source, origin: origin, server: server}
	stop := context.AfterFunc(ctx, func() { _ = frontend.Close() })
	go func() {
		defer stop()
		defer transport.CloseIdleConnections()
		defer root.Close()
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("桌面前端停止服务: %v", err)
		}
	}()
	return frontend, nil
}
