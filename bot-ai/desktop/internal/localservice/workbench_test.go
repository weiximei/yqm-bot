package localservice

import (
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestCheckDiscoversActualPort 验证实际端口优先于旧提示，并拒绝错误目录的健康响应。
func TestCheckDiscoversActualPort(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	unrelated := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(unrelated.Close)
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(dir)))
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Yqm-Desktop-Protocol", desktopProtocol)
		w.Header().Set("X-Yqm-Desktop-Data-Id", id)
		_, _ = fmt.Fprint(w, `{"status":"ready"}`)
	}))
	t.Cleanup(service.Close)
	actual := service.Listener.Addr().(*net.TCPAddr).Port
	path := filepath.Join(dir, "server.port")
	if err := os.WriteFile(path, []byte(strconv.Itoa(actual)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hint := unrelated.Listener.Addr().(*net.TCPAddr).Port
	target, err := Check(t.Context(), hint, dir)
	if err != nil || target.Origin != service.URL || target.DataID != id {
		t.Fatalf("无效的桌面服务或目录: %+v (%v)", target, err)
	}
	if reused, err := Ensure(t.Context(), Options{DataDir: dir, Port: hint, ServerBin: filepath.Join(dir, "missing-server")}); err != nil || reused != target {
		t.Fatalf("就绪服务应优先复用，且无需读取随附二进制: %+v (%v)", reused, err)
	}
	otherDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(otherDir, "server.port"), []byte(strconv.Itoa(actual)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(t.Context(), hint, otherDir); err == nil {
		t.Fatal("不同目录的服务应该被拒绝")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if target, err := Check(t.Context(), actual, dir); err != nil || target.Origin != service.URL {
		t.Fatalf("旧服务端口提示应在没有端口文件时可用: %+v (%v)", target, err)
	}
	if err := os.WriteFile(path, []byte("https://example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(t.Context(), actual, dir); err == nil {
		t.Fatal("不合法的端口文件不能回退至未经公布的服务")
	}
}
