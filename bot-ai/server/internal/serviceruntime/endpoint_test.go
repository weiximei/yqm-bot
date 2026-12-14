package serviceruntime

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestListenFallsBack 验证监听冲突后取得已持有的回环端口，原监听器继续生效。
func TestListenFallsBack(t *testing.T) {
	occupied, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = occupied.Close() })
	preferred := occupied.Addr().(*net.TCPAddr).Port
	listener, err := Listen(preferred)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	actual := listener.Addr().(*net.TCPAddr)
	if actual.Port == preferred || !actual.IP.Equal(net.IPv4(127, 0, 0, 1)) {
		t.Fatalf("应分配其他回环端口，首选 %d，实际 %v", preferred, actual)
	}
	if _, err := Listen(-1); err == nil {
		t.Fatal("非法端口应直接失败")
	}
}

// TestLeaseKeepsSingleOwner 验证旧地址回收、活跃实例公告保护与退出后重新获取。
func TestLeaseKeepsSingleOwner(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, endpointFile)
	if err := os.WriteFile(path, []byte("9999\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lease, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if lease != nil {
			_ = lease.Close()
		}
	})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("获取锁后应清理旧地址: %v", err)
	}
	listener, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	if err := lease.Publish(listener); err != nil {
		t.Fatal(err)
	}
	control, err := lease.PublishControl()
	if err != nil {
		t.Fatal(err)
	}
	controlPath := filepath.Join(dir, controlFile)
	if data, err := os.ReadFile(controlPath); err != nil || string(data) != control+"\n" || control == "" {
		t.Fatalf("关闭凭据应完整发布到运行文件: %v", err)
	}
	if second, err := Acquire(dir); err == nil {
		_ = second.Close()
		t.Fatal("同一数据目录不能同时由两个实例持有")
	}
	data, err := os.ReadFile(path)
	expected := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port) + "\n"
	if err != nil || string(data) != expected {
		t.Fatalf("原运行实例的地址被改变: %q, %v", data, err)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	lease = nil
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("退出后应撤销端口记录: %v", err)
	}
	if _, err := os.Stat(controlPath); !os.IsNotExist(err) {
		t.Fatalf("退出后应撤销关闭凭据: %v", err)
	}
	lease, err = Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
}
