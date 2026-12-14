// Package localservice 发现、启动并校验 Desktop 要复用的本机工作台实例。
package localservice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// desktopProtocol 由同版本 Go Server 在健康响应中提供。
const desktopProtocol = "yqm-workbench-v1"

// endpointFile 是数据目录中 Go Server 公布实际监听端口的文件名。
const endpointFile = "server.port"

// legacyPort 用于没有端口文件的旧版兼容服务。
const legacyPort = 8080

// webAvailability 是 Go Server 通过健康响应声明的页面提供能力。
type webAvailability string

const (
	// webServed 表示同源提供已构建的页面。
	webServed webAvailability = "served"
	// webAbsent 表示服务只提供 API，由桌面壳提供前端文件。
	webAbsent webAvailability = "absent"
)

// Workbench 包含桌面窗口启动所需的同源地址和数据目录身份。
type Workbench struct {
	// Origin 固定为 HTTP IPv4 回环地址和显式端口，无路径。
	Origin string
	// DataID 是实际数据目录绝对路径的 SHA-256 十六进制摘要。
	DataID string
	// HasWeb 表示兼容服务本身提供工作台页面。
	HasWeb bool
}

// Check 优先读取数据目录下的实际监听端口，再核对服务就绪、协议和目录归属。
// fallbackPort 仅在端口文件不存在时使用，传 0 时采用旧版默认端口。
//
//	target, err := localservice.Check(ctx, 0, dataDir)
func Check(ctx context.Context, fallbackPort int, dataDir string) (Workbench, error) {
	if fallbackPort < 0 || fallbackPort > 65535 {
		return Workbench{}, errors.New("服务端口必须在 0 到 65535 之间")
	}
	root, err := filepath.Abs(dataDir)
	if err != nil {
		return Workbench{}, fmt.Errorf("定位数据目录: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return Workbench{}, fmt.Errorf("读取数据目录: %w", err)
	}
	port, err := discoverPort(root, fallbackPort)
	if err != nil {
		return Workbench{}, err
	}
	hash := sha256.Sum256([]byte(root))
	target := Workbench{
		Origin: "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port)),
		DataID: hex.EncodeToString(hash[:]),
	}
	client := http.Client{
		Transport: &http.Transport{DisableKeepAlives: true},
		Timeout:   3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.Origin+"/api/v1/health", nil)
	if err != nil {
		return Workbench{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return Workbench{}, fmt.Errorf("连接 Go Server: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Workbench{}, fmt.Errorf("Go Server 尚未就绪，健康检查返回 %d", res.StatusCode)
	}
	if res.Header.Get("X-Yqm-Desktop-Protocol") != desktopProtocol {
		return Workbench{}, errors.New("Go Server 的 Desktop 协议版本不匹配")
	}
	if res.Header.Get("X-Yqm-Desktop-Data-Id") != target.DataID {
		return Workbench{}, errors.New("运行中的 Go Server 使用了其他数据目录")
	}
	var health struct {
		// Status 是当前回环服务报告的数据库就绪状态。
		Status string `json:"status"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&health); err != nil || health.Status != "ready" {
		return Workbench{}, errors.New("Go Server 健康检查响应无效")
	}
	switch webAvailability(res.Header.Get("X-Yqm-Desktop-Web")) {
	case "", webServed:
		// 旧版只在实际提供页面时才声明 Desktop 协议。
		target.HasWeb = true
	case webAbsent:
	default:
		return Workbench{}, errors.New("Go Server 的 Web 资源状态无效")
	}
	return target, nil
}

// discoverPort 读取有界的服务端口记录。只有文件缺失时才回退到兼容端口。
func discoverPort(root string, fallback int) (int, error) {
	path := filepath.Join(root, endpointFile)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if fallback == 0 {
			return legacyPort, nil
		}
		return fallback, nil
	}
	if err != nil {
		return 0, fmt.Errorf("读取本机服务端口: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() < 2 || info.Size() > 6 {
		return 0, errors.New("本机服务端口文件内容无效")
	}
	file, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("读取本机服务端口: %w", err)
	}
	defer file.Close()
	// 最大合法记录为五位端口加换行。多读一字节可拒绝长度超出协议的文件。
	data, err := io.ReadAll(io.LimitReader(file, 7))
	if err != nil {
		return 0, fmt.Errorf("读取本机服务端口: %w", err)
	}
	text := string(data)
	if len(text) < 2 || len(text) > 6 {
		return 0, errors.New("本机服务端口文件内容无效")
	}
	port, err := strconv.Atoi(text[:len(text)-1])
	if err != nil || port < 1 || port > 65535 || text != strconv.Itoa(port)+"\n" {
		return 0, errors.New("本机服务端口文件内容无效")
	}
	return port, nil
}
