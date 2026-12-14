package toolrelease

import (
	"path/filepath"
	"runtime"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

const (
	// piPackage 是 Pi CLI 的官方 npm 包。
	piPackage = "@earendil-works/pi-coding-agent"
	// piRuntimeVersion 是缺少本机 Pi 时使用的托管版本。
	piRuntimeVersion = "1.8.0"
)

// piRuntimeRoot 将 Pi 本体与 ACP 适配器分别发布，以便只补齐缺失组件。
func (service *ToolReleases) piRuntimeRoot() string {
	return filepath.Join(service.root, "catalog-pi-runtime")
}

// localPi 通过官方包清单确认本机 Pi，返回启动包装器和实际脚本。
func localPi() (string, string) {
	program, err := localprogram.Find("pi")
	if err != nil || !filepath.IsAbs(program) {
		return "", ""
	}
	if entry, _ := localprogram.PackageEntry(filepath.Join(filepath.Dir(program), "node_modules", filepath.FromSlash(piPackage)), piPackage, "pi"); entry != "" {
		return program, entry
	}
	real, err := filepath.EvalSymlinks(program)
	if err != nil {
		return "", ""
	}
	for folder, depth := filepath.Dir(real), 0; depth < 4; folder, depth = filepath.Dir(folder), depth+1 {
		if filepath.Base(folder) == "pi-coding-agent" && filepath.Base(filepath.Dir(folder)) == "@earendil-works" {
			if entry, _ := localprogram.PackageEntry(folder, piPackage, "pi"); entry != "" {
				return program, entry
			}
		}
	}
	return "", ""
}

// piRuntimeCommand 读取单独发布的 Pi 包及其可执行包装器。
func (service *ToolReleases) piRuntimeCommand() string {
	base := service.piRuntimeRoot()
	active := readManagedRelease(base)
	if active.Entry == "" {
		return ""
	}
	return piWrapper(filepath.Join(base, active.Directory))
}

// piWrapper 验证 npm 的固定 Pi 包装器存在，Windows 使用当前 npm 生成的 CMD 入口。
func piWrapper(root string) string {
	command := filepath.Join(root, "node_modules", ".bin", "pi")
	if runtime.GOOS == "windows" {
		command += ".cmd"
	}
	path, _ := localprogram.Find(command)
	return path
}

// PiCommand 返回本机或托管的 Pi 命令，供目录连接的 ACP 适配器复用。
// 没有通过路径检查的入口时返回空字符串。
//
//	command := releases.PiCommand(adapterPath)
func (service *ToolReleases) PiCommand(adapterPath string) string {
	if command, _ := localPi(); command != "" {
		return command
	}
	if command := service.piRuntimeCommand(); command != "" {
		return command
	}
	return service.legacyPiCommand(adapterPath)
}

// ResolvePiRuntime 从本机或工作台托管的官方包解析供原生终端使用的 Pi 脚本。
// 无可用的 Pi 或 Node.js 时返回 false，调用方按终端不可用处理。
//
//	entry, ok := releases.ResolvePiRuntime(adapterPath)
func (service *ToolReleases) ResolvePiRuntime(adapterPath string) (ai.PiRuntime, bool) {
	command, entry := localPi()
	node, _ := localprogram.Find("node")
	if command == "" {
		command = service.PiCommand(adapterPath)
		if command == "" {
			return ai.PiRuntime{}, false
		}
		root := filepath.Dir(filepath.Dir(command))
		entry, _ = localprogram.PackageEntry(filepath.Join(root, filepath.FromSlash(piPackage)), piPackage, "pi")
	}
	if !filepath.IsAbs(node) {
		node = service.managedNode()
	}
	return ai.PiRuntime{Node: node, Entry: entry}, filepath.IsAbs(node) && entry != ""
}
