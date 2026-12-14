package localservice

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestStopWaitsForServiceCleanup 验证收到 202 后仍等待当前实例释放资源，不会提前报告服务退出。
func TestStopWaitsForServiceCleanup(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, desktopControlFile)
	token := rand.Text()
	if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(dir))
	requestAccepted := make(chan struct{}, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/health":
			w.Header().Set("X-Yqm-Desktop-Protocol", desktopProtocol)
			w.Header().Set("X-Yqm-Desktop-Data-Id", hex.EncodeToString(digest[:]))
			_, _ = io.WriteString(w, `{"status":"ready"}`)
		case "/api/v1/desktop/shutdown":
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer "+token {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			requestAccepted <- struct{}{}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	opts := Options{DataDir: dir, Port: server.Listener.Addr().(*net.TCPAddr).Port}
	// 服务接受请求但仍在清理，Desktop 应报告等待超时。
	wait, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	err = Stop(wait, opts)
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) || len(requestAccepted) != 1 {
		t.Fatalf("预期在收到 202 后等待超时，实际 %v", err)
	}
	<-requestAccepted

	wait, cancel = context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- Stop(wait, opts) }()
	select {
	case <-requestAccepted:
	case <-wait.Done():
		t.Fatal("未发出关闭请求")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
}
