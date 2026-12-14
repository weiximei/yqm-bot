package browser

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	workbench "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
)

// launchFixture 模拟三种启动结果，记录真实子进程的候选顺序及关闭行为，不依赖本机浏览器安装。
const launchFixture = `
const { appendFileSync } = require('node:fs')
const log = (event) => appendFileSync(process.env.YQM_LAUNCH_TEST_LOG, event + '\n')
exports.chromium = {
  async launch({ channel, headless }) {
    log('launch:' + (channel || 'chromium') + ':' + (headless ? 'background' : 'window'))
    if (!channel) throw new Error("Executable doesn't exist at /private/fixture")
    if (channel === 'chrome') return {
      newPage: async () => { throw new Error('Page crashed') },
      close: async () => log('close:chrome')
    }
    return {
      version: () => '159.0.4402.55',
      isConnected: () => true,
      newPage: async () => ({ close: async () => log('close:probe-page') }),
      newContext: async () => ({ route: async () => {}, newPage: async () => ({ once: () => {} }), close: async () => {} }),
      close: async () => log('close:' + channel)
    }
  }
}
`

// TestInstalledCacheRequiresCurrentPlaywright 核对旧安装留下的缓存不会覆盖现行部署缓存。
func TestInstalledCacheRequiresCurrentPlaywright(t *testing.T) {
	driver := &Driver{cache: t.TempDir(), cacheStamp: []byte("current")}
	marker := filepath.Join(driver.cache, installedMarker)
	if err := os.WriteFile(marker, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	path, release := driver.installedCache()
	release()
	if path != "" {
		t.Fatalf("不应覆盖已有部署缓存：%s", path)
	}
	if err := os.WriteFile(marker, driver.cacheStamp, 0600); err != nil {
		t.Fatal(err)
	}
	path, release = driver.installedCache()
	defer release()
	if path != driver.cache {
		t.Fatalf("修复后应复用当前 Playwright 的缓存，得到 %q", path)
	}
}

// TestLaunchBrowserSelection 经 Go 与 Node 的实际管道核对换用、锁定、窗口模式和版本回传。
func TestLaunchBrowserSelection(t *testing.T) {
	if _, err := exec.LookPath("node"); errors.Is(err, exec.ErrNotFound) {
		t.Skip("浏览器子进程验证需要 Node.js")
	}
	module := filepath.Join(t.TempDir(), "playwright.cjs")
	if err := os.WriteFile(module, []byte(launchFixture), 0600); err != nil {
		t.Fatal(err)
	}
	driver := &Driver{module: module}
	for _, scenario := range []struct {
		name      string                     // 验证场景。
		selection workbench.BrowserSelection // 运行请求中选择的浏览器。
		mode      workbench.BrowserMode      // 本轮显示方式。
		log       string                     // 预期的实际启动、探测和关闭顺序。
		errorText string                     // 启动受阻时应展示的诊断，成功时为空。
	}{
		{
			name: "自动选择处理缺失和空白页崩溃", selection: workbench.BrowserAuto,
			log: "launch:chromium:background\nlaunch:chrome:background\nclose:chrome\nlaunch:msedge:background\nclose:probe-page\nclose:msedge\n",
		},
		{
			name: "显式选择保持有界面模式和渠道", selection: workbench.BrowserChrome, mode: workbench.BrowserModeHeaded,
			log: "launch:chrome:window\nclose:chrome\n", errorText: "Google Chrome：启动失败",
		},
		{
			name: "缺少指定安装时提供明确提示", selection: workbench.BrowserChromium,
			log: "launch:chromium:background\n", errorText: "Playwright Chromium：未安装",
		},
		{
			name: "省略选择时使用部署渠道", log: "launch:msedge:background\nclose:probe-page\nclose:msedge\n",
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			logFile := filepath.Join(t.TempDir(), "launch.log")
			t.Setenv("YQM_LAUNCH_TEST_LOG", logFile)
			t.Setenv("YQM_TESTING_BROWSER_CHANNEL", string(workbench.BrowserEdge))
			ctx, stop := context.WithTimeout(t.Context(), 8*time.Second)
			defer stop()
			var actual []*workbench.BrowserRuntime
			err := driver.execute(ctx, workbench.Run{
				Start:       workbench.Start{Browser: scenario.selection, BrowserMode: scenario.mode},
				Environment: workbench.Environment{URL: "http://127.0.0.1:1"},
				Batches:     []workbench.Batch{{Steps: []workbench.Step{}}, {Reset: true, Steps: []workbench.Step{}}},
			}, "", func(update message, _ func(manualCommand) error) error {
				if update.Browser != nil {
					actual = append(actual, update.Browser)
				}
				return nil
			})
			if scenario.errorText != "" {
				if err == nil || !strings.Contains(err.Error(), scenario.errorText) || strings.Contains(err.Error(), "/private/fixture") || len(actual) != 0 {
					t.Fatalf("应只返回指定浏览器的诊断：%v，%+v", err, actual)
				}
			} else if err != nil || len(actual) != 1 || *actual[0] != (workbench.BrowserRuntime{Kind: workbench.BrowserEdge, Version: "159.0.4402.55"}) {
				t.Fatalf("整轮只应确认一次实际 Edge 和版本：%v，%+v", err, actual)
			}
			log, err := os.ReadFile(logFile)
			if err != nil || string(log) != scenario.log {
				t.Fatalf("启动或关闭顺序有误：%q，%v", log, err)
			}
		})
	}
}
