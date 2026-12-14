package desktopapp

import (
	"errors"
	"testing"
)

// TestPackagedInstanceLock 验证用户锁拒绝并发实例，原实例退出后可再次启动。
func TestPackagedInstanceLock(t *testing.T) {
	home := t.TempDir()
	first, err := lockPackagedInstance(home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })
	second, err := lockPackagedInstance(home)
	if second != nil {
		_ = second.Close()
	}
	if !errors.Is(err, errDesktopRunning) {
		t.Fatalf("第二个进程应看到正在运行的实例: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	third, err := lockPackagedInstance(home)
	if err != nil {
		t.Fatal(err)
	}
	_ = third.Close()
}
