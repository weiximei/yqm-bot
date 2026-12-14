package toolrelease

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
)

const (
	// terminalModuleVersion 固定含 Windows、macOS、Linux 预编译文件的 Microsoft 发行版。
	terminalModuleVersion = "1.2.0-beta.19"
	// terminalModuleEntry 是已安装模块供终端宿主加载的 CommonJS 入口。
	terminalModuleEntry = "lib/index.js"
	// terminalModuleSHA256 来自 npm 官方同版本归档，镜像必须通过相同校验。
	terminalModuleSHA256 = "f0b9389d043f9419d6891b863738cc1bb74978e8eadf20a4af60b0fc510ffc8c"
)

// terminalRuntimeRoot 隔离工作台安装的终端模块，独立部署不需要 Desktop 工程。
func (service *ToolReleases) terminalRuntimeRoot() string {
	return filepath.Join(service.root, "runtime-pty")
}

// installedTerminalModule 只读取本版本经校验发布的预编译模块入口。
func (service *ToolReleases) installedTerminalModule() string {
	base := service.terminalRuntimeRoot()
	release := readPublishedRelease(base, terminalModuleVersion)
	if release.Entry != terminalModuleEntry {
		return ""
	}
	return filepath.Join(base, release.Directory, filepath.FromSlash(release.Entry))
}

// installedTerminalRuntime 优先选用已校验的私有 Node.js，再使用当前可发现的本机 Node.js。
func (service *ToolReleases) installedTerminalRuntime() terminal.Runtime {
	module := service.installedTerminalModule()
	node := service.managedNode()
	if node == "" {
		node, _ = localprogram.Find("node")
	}
	if module == "" || !filepath.IsAbs(node) {
		return terminal.Runtime{}
	}
	return terminal.Runtime{Node: node, Module: module}
}

// PrepareTerminalRuntime 在需要 Node PTY 时先探测已有模块和 Node，再补齐缺少的组件。
// 探测、安装及等待受当前请求和安装互斥约束。
//
//	runtime, err := releases.PrepareTerminalRuntime(ctx)
func (service *ToolReleases) PrepareTerminalRuntime(ctx context.Context) (terminal.Runtime, error) {
	const variable = "YQM_NODE_PTY_MODULE"
	node, _ := localprogram.Find("node")
	configured := strings.TrimSpace(os.Getenv(variable)) != ""
	module := localTerminalModule(variable, node)
	if service == nil || (configured && module == "") {
		return terminal.Runtime{}, terminal.ErrTerminalRuntime
	}
	if module == "" && filepath.IsAbs(node) {
		module = service.installedTerminalModule()
	}
	if ready := service.installedTerminalRuntime(); module == "" && ready.Node != "" {
		return ready, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	select {
	case service.installing <- struct{}{}:
		defer func() { <-service.installing }()
	case <-ctx.Done():
		return terminal.Runtime{}, ctx.Err()
	}
	if ready := service.installedTerminalRuntime(); module == "" && ready.Node != "" {
		return ready, nil
	}
	stage, err := os.MkdirTemp("", "yqm-pty-prepare-")
	if err != nil {
		return terminal.Runtime{}, err
	}
	defer os.RemoveAll(stage)
	if module != "" {
		for _, existing := range []string{node, service.managedNode()} {
			if filepath.IsAbs(existing) && probeTerminalModule(ctx, stage, existing, module) == nil {
				return terminal.Runtime{Node: existing, Module: module}, nil
			}
		}
		if filepath.IsAbs(node) && configured {
			return terminal.Runtime{}, terminal.ErrTerminalRuntime
		}
		if ready := service.installedTerminalRuntime(); !configured && ready.Node != "" && ready.Module != module &&
			probeTerminalModule(ctx, stage, ready.Node, ready.Module) == nil {
			return ready, nil
		}
	}
	current, err := service.executionNode(ctx, stage, false)
	if err != nil {
		return terminal.Runtime{}, err
	}
	if module != "" && probeTerminalModule(ctx, stage, current, module) == nil {
		return terminal.Runtime{Node: current, Module: module}, nil
	}
	if configured {
		return terminal.Runtime{}, terminal.ErrTerminalRuntime
	}
	if published := service.installedTerminalModule(); published != "" {
		if err := probeTerminalModule(ctx, stage, current, published); err != nil {
			return terminal.Runtime{}, errors.Join(terminal.ErrTerminalRuntime, err)
		}
		return terminal.Runtime{Node: current, Module: published}, nil
	}
	return service.installTerminalModule(ctx, stage, current)
}

// localTerminalModule 优先使用显式配置，未配置时检查已找到的 Node/npm 的全局安装位置。
func localTerminalModule(variable, node string) string {
	if strings.TrimSpace(os.Getenv(variable)) != "" {
		return localprogram.ConfiguredModule(variable)
	}
	var roots []string
	if filepath.IsAbs(node) {
		roots = append(roots, filepath.Join(filepath.Dir(filepath.Dir(node)), "lib", "node_modules"),
			filepath.Join(filepath.Dir(node), "node_modules"))
	}
	if runtime.GOOS == "windows" && filepath.IsAbs(os.Getenv("APPDATA")) {
		roots = append(roots, filepath.Join(os.Getenv("APPDATA"), "npm", "node_modules"))
	}
	for _, root := range roots {
		candidate := filepath.Join(root, "node-pty", filepath.FromSlash(terminalModuleEntry))
		if file, err := os.Stat(candidate); err == nil && file.Mode().IsRegular() {
			return candidate
		}
	}
	return ""
}

// installTerminalModule 解包本平台的预编译文件，用实际 PTY 验证 Node 兼容性后发布入口。
func (service *ToolReleases) installTerminalModule(ctx context.Context, stage, node string) (terminal.Runtime, error) {
	platform := runtime.GOOS
	if platform == "windows" {
		platform = "win32"
	}
	prefix := "prebuilds/" + platform + "-" + distributionArch(runtime.GOARCH) + "/"
	const archive = "node-pty/-/node-pty-" + terminalModuleVersion + ".tgz"
	asset := runtimeAsset{version: terminalModuleVersion, sum: terminalModuleSHA256,
		urls: []string{"https://registry.npmmirror.com/" + archive, registry + archive}}
	base := service.terminalRuntimeRoot()
	err := service.installRuntime(ctx, base, asset, terminalModuleEntry, func(name string) string {
		relative, ok := strings.CutPrefix(name, "package/")
		if ok && (relative == "LICENSE" || relative == "package.json" || strings.HasPrefix(relative, "lib/") ||
			(strings.HasPrefix(relative, prefix) && !strings.HasSuffix(relative, ".pdb"))) {
			return relative
		}
		return ""
	}, func(payload string) error {
		module := filepath.Join(payload, filepath.FromSlash(terminalModuleEntry))
		probeErr := probeTerminalModule(ctx, stage, node, module)
		if probeErr == nil || ctx.Err() != nil || node == service.managedNode() {
			return probeErr
		}
		// 本机 Node 能运行 npm，但可能与预编译终端模块不兼容。
		private, err := service.executionNode(ctx, stage, true)
		if err != nil {
			return errors.Join(probeErr, err)
		}
		node = private
		return probeTerminalModule(ctx, stage, node, module)
	})
	if err != nil {
		return terminal.Runtime{}, err
	}
	if module := service.installedTerminalModule(); module != "" {
		return terminal.Runtime{Node: node, Module: module}, nil
	}
	return terminal.Runtime{}, terminal.ErrTerminalRuntime
}

// probeTerminalModule 在空工作目录启动会立即退出的 Node 子进程，验证预编译模块、PTY 和辅助程序。
func probeTerminalModule(ctx context.Context, stage, node, module string) error {
	probe, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	const script = `
const { spawn } = require(process.argv[1]);
const child = spawn(process.execPath, ['-e', 'process.exit(0)'], {
  cwd: process.cwd(), name: 'xterm-256color', env: process.env, cols: 80, rows: 24
});
const deadline = setTimeout(() => { child.kill(); process.exit(1); }, 5000);
child.onExit(({ exitCode }) => { clearTimeout(deadline); process.exitCode = exitCode; });`
	cmd := exec.Command(node, "-e", script, "--", module)
	cmd.Dir, cmd.Env = stage, installerEnvironment(stage, node)
	_, err := adapter.RunLocalProbe(probe, cmd)
	return err
}
