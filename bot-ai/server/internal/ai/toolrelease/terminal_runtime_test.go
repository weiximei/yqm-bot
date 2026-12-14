package toolrelease

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// TestTerminalReusesLocalModule 验证自动准备优先使用本机已安装且通过 PTY 探测的组件。
func TestTerminalReusesLocalModule(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("夹具使用 POSIX 可执行脚本")
	}
	t.Chdir(t.TempDir())
	t.Setenv("YQM_NODE_PTY_MODULE", "")
	prefix := t.TempDir()
	bin := filepath.Join(prefix, "bin")
	t.Setenv("PATH", bin)
	module := filepath.Join(prefix, "lib", "node_modules", "node-pty", "lib", "index.js")
	node := filepath.Join(bin, "node")
	for path, content := range map[string]string{node: "#!/bin/sh\n[ \"$1\" = '-e' ]\n", module: "fixture"} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	service := New(t.TempDir())
	service.client.Transport = releaseFixture(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("可复用本机 PTY 时不应下载: %s", r.URL)
		return nil, nil
	})
	ready, err := service.PrepareTerminalRuntime(t.Context())
	if err != nil || ready.Node != node || ready.Module != module {
		t.Fatalf("应使用本机 Node 和 PTY 模块，得到 %+v，%v", ready, err)
	}
}

// TestTerminalReusesPublishedRuntime 验证没有配置和系统 Node 时可以直接使用已发布依赖。
func TestTerminalReusesPublishedRuntime(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("YQM_NODE_PTY_MODULE", "")
	service := New(t.TempDir())
	nodeEntry, _ := nodeRuntimeEntries()
	node := publishTerminalFixture(t, service.nodeRuntimeRoot(), workbenchNodeVersion, nodeEntry)
	module := publishTerminalFixture(t, service.terminalRuntimeRoot(), terminalModuleVersion, terminalModuleEntry)
	service.client.Transport = releaseFixture(func(request *http.Request) (*http.Response, error) {
		t.Fatalf("已发布依赖可用时不应下载：%s", request.URL.Host)
		return nil, nil
	})
	installed, err := service.PrepareTerminalRuntime(t.Context())
	if err != nil || installed.Node != node || installed.Module != module {
		t.Fatalf("终端依赖应从工作台目录恢复，得到 %+v，%v", installed, err)
	}
	if componentEntry(service.terminalRuntimeRoot()) != "" {
		t.Fatal("一般工具发行入口不得将固定的预发行 PTY 视为稳定版")
	}
}

// TestTerminalRuntimeCanCancelWaiting 验证另一个安装持有互斥时关闭页面不会启动组件下载。
func TestTerminalRuntimeCanCancelWaiting(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("YQM_NODE_PTY_MODULE", "")
	service := New(t.TempDir())
	service.installing <- struct{}{}
	defer func() { <-service.installing }()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := service.PrepareTerminalRuntime(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("应立即取消等待，得到 %v", err)
	}
}

// TestTerminalPreparationSharesAutomaticTask 验证终端自动准备与设置重复触发共用身份和同一进度。
func TestTerminalPreparationSharesAutomaticTask(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("YQM_NODE_PTY_MODULE", "")
	service := New(t.TempDir())
	service.installing <- struct{}{}
	defer func() { <-service.installing }()
	defer service.CloseTerminalPreparation()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := service.PrepareTerminalRuntime(ctx)
		result <- err
	}()
	var automatic *TerminalPreparationView
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for automatic == nil {
		select {
		case <-ctx.Done():
			t.Fatal("终端启动没有公开自动准备任务")
		case <-tick.C:
			automatic = service.TerminalPreparation()
		}
	}
	for range 2 {
		manual, err := service.StartTerminalPreparation(ctx)
		if err != nil || manual.ID != automatic.ID || manual.Phase != TerminalPreparing {
			t.Fatalf("设置应加入自动发起的同一笔任务：%+v，%v", manual, err)
		}
	}
	service.CloseTerminalPreparation()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("服务退出应取消等待中的同一任务：%v", err)
	}
	if final := service.TerminalPreparation(); final.ID != automatic.ID || final.Phase != TerminalFailed {
		t.Fatalf("关闭服务后应收敛为原任务的失败快照：%+v", final)
	}
}

// publishTerminalFixture 生成用于路径查找的已发布占位文件，不执行占位内容。
func publishTerminalFixture(t *testing.T, base, version, entry string) string {
	t.Helper()
	directory := version + "-test"
	file := filepath.Join(base, directory, filepath.FromSlash(entry))
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if err := publishRelease(base, installedRelease{Version: version, Directory: directory, Entry: entry}); err != nil {
		t.Fatal(err)
	}
	return file
}
