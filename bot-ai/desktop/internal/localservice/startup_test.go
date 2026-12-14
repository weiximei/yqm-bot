package localservice

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestWorkspaceFor 区分源码入口和发行包，避免发行包从开发环境读取资源或运行源码。
func TestWorkspaceFor(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "源码 checkout", "bot-ai")
	source := filepath.Join(workspace, "desktop", "internal", "localservice", "startup.go")
	temporary := filepath.Join(root, "go-build1792161512", "b001", "exe", "yqm-desktop")
	if got := workspaceFor(temporary, source); got != workspace {
		t.Fatalf("源码启动目录 = %q，期望 %q", got, workspace)
	}
	hash := strings.Repeat("de", 32)
	cached := filepath.Join(root, "自定义缓存", "de", hash+"-d", "yqm-desktop")
	if got := workspaceFor(cached, source); got != workspace {
		t.Fatalf("缓存启动目录 = %q，期望 %q", got, workspace)
	}
	debug := filepath.Join(workspace, "desktop", "cmd", "yqm-desktop", "__debug_bin")
	if got := workspaceFor(debug, source); got != workspace {
		t.Fatalf("调试程序启动目录 = %q，期望 %q", got, workspace)
	}
	dev := filepath.Join(workspace, "desktop", ".mygo", "dev", "darwin-arm64", "YQM Bot Dev.app", "Contents", "MacOS", "yqm-desktop")
	if got := workspaceFor(dev, source); got != workspace {
		t.Fatalf("MyGo 开发包启动目录 = %q，期望 %q", got, workspace)
	}
	installed := filepath.Join(root, "YQM Bot.app", "Contents", "MacOS", "yqm-desktop")
	if got := workspaceFor(installed, source); got != "" {
		t.Fatalf("发行包使用了源码目录 %q", got)
	}
	if got := workspaceFor(temporary, "desktop/internal/localservice/startup.go"); got != "" {
		t.Fatalf("从裁剪过的源码路径推断了开发目录 %q", got)
	}
}
