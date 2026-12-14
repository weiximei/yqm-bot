package toolrelease

import (
	"path/filepath"
	"runtime"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

// CatalogProgram 只做本地文件探测。不会执行发现的 CLI，也不会访问网络。
//
//	program := releases.CatalogProgram(tool)
func (service *ToolReleases) CatalogProgram(tool ai.CatalogTool) ai.CatalogProgram {
	program := service.catalogEntry(tool)
	if tool.ID == ai.CatalogPi && service.PiCommand(catalogScript(program)) == "" {
		return ai.CatalogProgram{Installed: program.Installed}
	}
	if tool.ID == ai.CatalogPi {
		program.Installed = true
	}
	return program
}

// localOpenCode 检查旧品牌安装入口对应的本机 OpenCode。
func (service *ToolReleases) localOpenCode() bool {
	tool, _ := ai.FindCatalogTool(ai.CatalogOpenCode)
	return service.localCatalogEntry(tool).Command != ""
}

// catalogEntry 优先选择本机可执行入口，其次查找工作台托管工具；Pi 本体单独解析。
func (service *ToolReleases) catalogEntry(tool ai.CatalogTool) ai.CatalogProgram {
	local := service.localCatalogEntry(tool)
	if local.Command != "" {
		return local
	}
	if tool.Package == "" {
		if command := service.Active(tool.Provider); command != "" {
			return ai.CatalogProgram{Installed: true, Command: command, Args: tool.Args, Version: service.managed(tool.Provider).Version}
		}
		return local
	}
	base := service.catalogPackageRoot(tool)
	active := readManagedRelease(base)
	if active.Entry == "" {
		return local
	}
	entry := filepath.Join(base, active.Directory, filepath.FromSlash(active.Entry))
	if tool.ID == ai.CatalogCopilot && isNativeCopilot(active.Entry) {
		return ai.CatalogProgram{Installed: true, Command: entry, Args: tool.Args, Version: active.Version}
	}
	return service.catalogJavaScript(entry, tool.Args, active.Version, true)
}

// localCatalogEntry 探测工作台托管目录以外的本机安装，供添加和安装前复核共用。
func (service *ToolReleases) localCatalogEntry(tool ai.CatalogTool) ai.CatalogProgram {
	if adapterVersion(tool.Provider) != "" {
		command := adapter.LocalACPTool(tool.Provider)
		return ai.CatalogProgram{Installed: command != "", Command: command, Args: tool.Args}
	}
	bin := tool.Command
	if tool.Bin != "" {
		bin = tool.Bin
	}
	command, err := localprogram.Find(bin)
	if err == nil && filepath.IsAbs(command) {
		if tool.Package != "" {
			pkg := filepath.Join(filepath.Dir(command), "node_modules", filepath.FromSlash(tool.Package))
			if entry, version := localprogram.PackageEntry(pkg, tool.Package, tool.Bin); entry != "" {
				return service.catalogJavaScript(entry, tool.Args, version, false)
			}
		}
		real, err := filepath.EvalSymlinks(command)
		if err == nil {
			switch strings.ToLower(filepath.Ext(real)) {
			case ".js", ".mjs", ".cjs":
				_, version := localprogram.PackageEntry(filepath.Dir(filepath.Dir(real)), tool.Package, tool.Bin)
				return service.catalogJavaScript(real, tool.Args, version, false)
			default:
				if runtime.GOOS != "windows" || strings.EqualFold(filepath.Ext(real), ".exe") {
					return ai.CatalogProgram{Installed: true, Command: real, Args: tool.Args}
				}
			}
		}
		return ai.CatalogProgram{Installed: true}
	}
	return ai.CatalogProgram{}
}

// catalogJavaScript 为托管程序沿用其解释器，其他程序优先复用本机 Node.js。
func (service *ToolReleases) catalogJavaScript(entry string, args []string, version string, managed bool) ai.CatalogProgram {
	node := service.managedNode()
	if local, _ := localprogram.Find("node"); filepath.IsAbs(local) && (!managed || node == "") {
		node = local
	}
	out := ai.CatalogProgram{Installed: true, Version: version, Args: append([]string{entry}, args...)}
	if filepath.IsAbs(node) {
		out.Command = node
	} else {
		out.NeedsNode = true
	}
	return out
}

// legacyPiCommand 兼容旧安装中随适配器同目录发布的 Pi 本体。
func (service *ToolReleases) legacyPiCommand(adapter string) string {
	tool, _ := ai.FindCatalogTool(ai.CatalogPi)
	base := service.catalogPackageRoot(tool)
	rel, err := filepath.Rel(base, adapter)
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	dir, _, ok := strings.Cut(rel, string(filepath.Separator))
	if !ok {
		return ""
	}
	return piWrapper(filepath.Join(base, dir))
}

// catalogScript 返回目录解析出的 JavaScript 入口，供旧版 Pi 依赖定位使用。
func catalogScript(program ai.CatalogProgram) string {
	if len(program.Args) > 0 && localprogram.IsJavaScript(program.Args[0]) {
		return program.Args[0]
	}
	return ""
}

// CatalogPackageLabel 返回安装前展示的完整发行来源和所绑定的运行时。
func CatalogPackageLabel(tool ai.CatalogTool) string {
	if tool.ID == ai.CatalogCopilot {
		return ""
	}
	return tool.Package
}
