package browser

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	process "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
	test "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
)

// installedMarker 仅在 Playwright 安装完成后写入清单指纹，旧版本和部分下载均不可用。
const installedMarker = ".installed"

// node 检查已登记的 Playwright 和本机 Node.js，返回可公开的执行依赖错误。
func (d *Driver) node() (string, error) {
	if d.module == "" {
		return "", &test.BrowserFailure{Issue: test.BrowserIssueRuntime, Message: "未安装浏览器执行依赖：配置 Playwright 目录并重启本机服务"}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		return "", &test.BrowserFailure{Issue: test.BrowserIssueRuntime, Message: "无法找到 Node.js，请安装 Node.js 后重启本机服务"}
	}
	return node, nil
}

// installedCache 只给已发布的专用缓存发放只读租约；维护期间继续允许使用部署原有缓存。
func (d *Driver) installedCache() (string, func()) {
	if d.cache != "" && len(d.cacheStamp) != 0 && d.cacheMu.TryRLock() {
		if stamp, err := os.ReadFile(filepath.Join(d.cache, installedMarker)); err == nil && bytes.Equal(stamp, d.cacheStamp) {
			return d.cache, d.cacheMu.RUnlock
		}
		d.cacheMu.RUnlock()
	}
	return "", func() {}
}

// InstallChromium 使用本机已登记的 Playwright CLI 修复工作台专用缓存。
// onStart 在取得独占维护权后调用一次；取消会回收这次安装的进程树。
// 应随后通过 DetectBrowser 检查安装的浏览器能否启动。
//
//	err := driver.InstallChromium(ctx, func() { log.Print("正在下载并安装 Chromium") })
func (d *Driver) InstallChromium(ctx context.Context, onStart func()) error {
	node, err := d.node()
	if err != nil {
		return err
	}
	if len(d.cacheStamp) == 0 {
		return &test.BrowserFailure{Issue: test.BrowserIssueRuntime, Message: "无法读取 Playwright 安装清单，请检查本机安装"}
	}
	if d.cache == "" {
		return &test.BrowserFailure{Issue: test.BrowserIssuePermission, Message: "本机工作台的 Chromium 缓存目录不可用"}
	}
	wait := time.NewTicker(200 * time.Millisecond)
	defer wait.Stop()
	for !d.cacheMu.TryLock() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-wait.C:
		}
	}
	defer d.cacheMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	onStart()
	marker := filepath.Join(d.cache, installedMarker)
	if err := os.MkdirAll(d.cache, 0700); err != nil {
		return &test.BrowserFailure{Issue: test.BrowserIssuePermission, Message: "无法创建 Chromium 缓存，请检查工作台数据目录权限"}
	}
	if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
		return &test.BrowserFailure{Issue: test.BrowserIssuePermission, Message: "无法更新 Chromium 缓存，请检查工作台数据目录权限"}
	}
	cli := filepath.Join(d.module, "cli.js")
	if info, err := os.Stat(cli); err != nil || !info.Mode().IsRegular() {
		return &test.BrowserFailure{Issue: test.BrowserIssueRuntime, Message: "缺少当前 Playwright 的安装程序，请检查 Playwright 安装"}
	}
	cmd := exec.Command(node, cli, "install", "--force", "--no-remove", "chromium")
	cmd.Env = append(cmd.Environ(), "PLAYWRIGHT_BROWSERS_PATH="+d.cache)
	cmd.WaitDelay = 2 * time.Second
	diagnostic := &installDiagnostic{}
	cmd.Stdout, cmd.Stderr = diagnostic, diagnostic
	process.PrepareGroup(cmd)
	if err := cmd.Start(); err != nil {
		return &test.BrowserFailure{Issue: test.BrowserIssueDriver, Message: "无法启动 Playwright 的 Chromium 安装程序"}
	}
	reap, err := process.OwnGroup(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return &test.BrowserFailure{Issue: test.BrowserIssuePermission, Message: "无法取得 Chromium 安装进程的管理权限"}
	}
	stop := sync.OnceFunc(reap)
	finish := context.AfterFunc(ctx, stop)
	defer func() { finish(); stop() }()
	waitErr := cmd.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}
	if waitErr != nil {
		return diagnostic.failure()
	}
	if err := os.WriteFile(marker, d.cacheStamp, 0600); err != nil {
		return &test.BrowserFailure{Issue: test.BrowserIssuePermission, Message: "Chromium 已下载，无法登记工作台缓存，请检查目录权限"}
	}
	return nil
}

// installDiagnostic 仅保留安装输出最后 8 KiB，原文中的路径或代理信息不离开适配器。
type installDiagnostic struct {
	tail string // 候选安装诊断的有界末尾文本。
}

// Write 接收进程输出，只保留有界末尾；stdout 与 stderr 由 exec 串行写入同一实例。
func (d *installDiagnostic) Write(data []byte) (int, error) {
	const limit = 8 << 10
	d.tail += string(data[max(0, len(data)-limit):])
	d.tail = d.tail[max(0, len(d.tail)-limit):]
	return len(data), nil
}

// failure 将已知下载问题转成固定短诊断，完整错误留在子进程边界内。
func (d *installDiagnostic) failure() error {
	detail := strings.ToLower(d.tail)
	switch {
	case strings.Contains(detail, "enospc"):
		return &test.BrowserFailure{Issue: test.BrowserIssueDownload, Message: "安装 Chromium 时磁盘空间不足，请释放工作台数据盘空间后重试"}
	case strings.Contains(detail, "eacces") || strings.Contains(detail, "permission denied"):
		return &test.BrowserFailure{Issue: test.BrowserIssuePermission, Message: "无法写入 Chromium 安装文件，请检查工作台数据目录权限"}
	case strings.Contains(detail, "certificate") || strings.Contains(detail, "proxy"):
		return &test.BrowserFailure{Issue: test.BrowserIssueDownload, Message: "下载遇到代理或证书错误，请检查本机代理和可信证书后重试"}
	default:
		return &test.BrowserFailure{Issue: test.BrowserIssueDownload, Message: "Chromium 下载或安装失败，请检查网络连接后重试"}
	}
}

// DetectBrowser 在隔离进程中打开空白页，沿用运行时选择规则，不访问测试站点。
func (d *Driver) DetectBrowser(ctx context.Context, selection test.BrowserSelection, mode test.BrowserMode) (test.BrowserRuntime, error) {
	input := struct {
		Detect  bool                  `json:"detect"`                // 启用隔离空白页检测。
		Browser test.BrowserSelection `json:"browser,omitempty"`     // 渠道策略，空值兼容部署配置。
		Mode    test.BrowserMode      `json:"browserMode,omitempty"` // 显示模式，缺省为后台。
	}{true, selection, mode}
	var runtime *test.BrowserRuntime
	err := d.execute(ctx, input, "", func(event message, _ func(manualCommand) error) error {
		if event.Browser != nil {
			runtime = event.Browser
		}
		return nil
	})
	if err != nil {
		return test.BrowserRuntime{}, err
	}
	if runtime == nil || runtime.Version == "" {
		return test.BrowserRuntime{}, &test.BrowserFailure{Issue: test.BrowserIssueDriver, Message: "浏览器检测未返回版本，请重新检测"}
	}
	return *runtime, nil
}
