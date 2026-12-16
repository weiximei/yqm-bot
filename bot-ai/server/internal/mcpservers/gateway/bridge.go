package gateway

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// BridgeFlag 仅由受管 stdio 适配器启动同一二进制的转发模式。
const BridgeFlag = "--mcp-bridge"

// Bridge 将单行 JSON 转交本轮回环端口。拒绝所有其他目的地址和跳转。
func Bridge() error {
	endpoint, err := url.Parse(os.Getenv("YQM_MCP_URL"))
	if err != nil || endpoint.Scheme != "http" || endpoint.Hostname() != "127.0.0.1" || endpoint.Path != "/mcp" || endpoint.User != nil || endpoint.Port() == "" {
		return ErrRefused
	}
	client := http.Client{Timeout: 190 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		req, err := http.NewRequest(http.MethodPost, endpoint.String(), bytes.NewReader(scanner.Bytes()))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", os.Getenv("YQM_MCP_TOKEN"))
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, 9<<20))
		res.Body.Close()
		if err != nil || res.StatusCode >= 300 {
			return ErrRefused
		}
		if len(body) > 0 {
			if _, err = io.WriteString(os.Stdout, strings.TrimSpace(string(body))+"\n"); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}
