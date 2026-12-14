package localservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// desktopControlFile 由 Go Server 持锁发布，并在服务资源释放后撤销。
const desktopControlFile = "server.control"

// Stop 不会启动服务。它只向相同数据目录中通过兼容检查的实例发送关闭请求，并等待该进程撤销凭据。
// ctx 应有截止时间。旧服务仍在线、身份不匹配、请求被拒绝或等待超时时返回错误，调用方可保留桌面窗口。
//
//	if err := localservice.Stop(ctx, opts); err != nil {
//	    return err
//	}
func Stop(ctx context.Context, opts Options) error {
	path := filepath.Join(opts.DataDir, desktopControlFile)
	control, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if _, portErr := os.Stat(filepath.Join(opts.DataDir, endpointFile)); errors.Is(portErr, os.ErrNotExist) {
			// 更早的兼容服务可以仅使用首选端口，关闭凭据和端口文件都可能缺失。
			if _, checkErr := Check(ctx, opts.Port, opts.DataDir); checkErr != nil {
				return ctx.Err()
			}
		} else if portErr != nil {
			return fmt.Errorf("读取后台服务状态: %w", portErr)
		}
		return errors.New("后台服务尚未提供关闭凭据。请确认服务已就绪，或更新正在运行的后台服务。")
	}
	if err != nil {
		return fmt.Errorf("读取后台服务关闭凭据: %w", err)
	}
	token := strings.TrimSpace(string(control))
	if len(token) < 26 || len(token) > 128 || strings.Trim(token, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
		return errors.New("后台服务关闭凭据无效")
	}
	target, err := Check(ctx, opts.Port, opts.DataDir)
	if err != nil {
		return fmt.Errorf("核对待关闭的后台服务: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.Origin+"/api/v1/desktop/shutdown", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := http.Client{
		Transport: &http.Transport{DisableKeepAlives: true},
		Timeout:   5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求关闭后台服务: %w", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusAccepted {
		return fmt.Errorf("后台服务未接受关闭请求（HTTP %d）", res.StatusCode)
	}
	return waitForStop(ctx, path, string(control))
}

// waitForStop 等待原服务撤销运行文件。若后续有另一实例接管，只确认本次请求指向的实例已使用完凭据。
func waitForStop(ctx context.Context, path, control string) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) || err == nil && string(data) != control {
			return nil
		}
		if err != nil {
			return fmt.Errorf("确认后台服务退出: %w", err)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("等待后台服务结束: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}
