package toolrelease

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

// 固定适配器版本与当前仓库的 ACP v1 接入相匹配。
const (
	// managedCodexACPVersion 是托管的 Codex ACP npm 版本。
	managedCodexACPVersion = "2.13.0"
	// managedClaudeACPVersion 是托管的 Claude ACP npm 包与独立发行包共用的版本。
	managedClaudeACPVersion = "0.115.1"
)

// claudeArchiveChecksums 采用官方 GitHub 发行资产标明的 SHA-256。
var claudeArchiveChecksums = map[string]string{
	"darwin-arm64":  "7f2e4e0ab0a6aebccf1a1cf361b32ebc57a98c9f5098e2966beedebca55451b1",
	"darwin-x64":    "284fd393a93d295890e07daa4264e8a1efb285cad73ba158674fe314f14f8c5e",
	"linux-arm64":   "d3592c8a45222e90e6e9f906761cbaf8a803b7eab3cc6840017af912c8cfcf77",
	"linux-x64":     "a0b1b4e23c3472643cd0bd82097ec19ff3e83296e46cd09fa46cd8be0a9c2436",
	"windows-arm64": "b0b1c58fb342ade76fc1c134c44acdb952358b6f8d4426e3f734265a4a222c0e",
	"windows-x64":   "82ea45790c7d20e744714a43a9ca4434c8e8cb6be2bf68cdf71d15a558c60f39",
}

// acpRoot 隔离应用管理的品牌适配器及其版本，独立于用户安装。
func (service *ToolReleases) acpRoot(provider ai.Provider) string {
	return filepath.Join(service.root, "acp-"+string(provider))
}

// adapterVersion 返回本工作台使用的适配器版本，其他品牌没有单独适配器。
func adapterVersion(provider ai.Provider) string {
	switch provider {
	case ai.ProviderCodex:
		return managedCodexACPVersion
	case ai.ProviderClaude:
		return managedClaudeACPVersion
	default:
		return ""
	}
}

// preparedACP 在安装持锁期间复用本机适配器，必要时安装工作台自己的依赖。
func (service *ToolReleases) preparedACP(ctx context.Context, provider ai.Provider) error {
	if adapterVersion(provider) == "" {
		return nil
	}
	base := service.acpRoot(provider)
	adapter, command, explicit := adapter.ResolveACPAdapter(provider, componentEntry(base))
	if adapter != "" {
		if !localprogram.IsJavaScript(adapter) {
			if _, err := exec.LookPath(adapter); err == nil && (runtime.GOOS != "windows" || strings.EqualFold(filepath.Ext(adapter), ".exe")) {
				return nil
			}
		} else {
			if err := os.MkdirAll(base, 0700); err != nil {
				return err
			}
			stage, err := os.MkdirTemp(base, ".probe-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(stage)
			_, err = service.executionNode(ctx, stage, false)
			return err
		}
	}
	if explicit {
		return errors.New("请检查已指定的本机适配器路径")
	}
	if provider == ai.ProviderClaude {
		return service.prepareClaudeACP(ctx, base, command)
	}
	// Codex ACP 使用已选的本机或托管 CLI，省去 npm 附带的可选平台二进制。
	tool := ai.CatalogTool{Package: "@agentclientprotocol/codex-acp", Bin: command}
	return service.installACPFromNPM(ctx, base, tool, managedCodexACPVersion)
}

// installACPFromNPM 从官方清单锁定适配器，下载阶段优先使用 npm 镜像。
func (service *ToolReleases) installACPFromNPM(ctx context.Context, root string, tool ai.CatalogTool, version string) error {
	release, err := service.catalogVersion(ctx, tool, version)
	if err != nil {
		return err
	}
	return service.installNPMPayload(ctx, root, tool, release, true)
}

// prepareClaudeACP 优先走国内 npm 镜像和官方 npm 回退，再尝试同版本的官方独立发行包。
func (service *ToolReleases) prepareClaudeACP(ctx context.Context, root, bin string) error {
	tool := ai.CatalogTool{Package: "@agentclientprotocol/claude-agent-acp", Bin: bin}
	// 为独立发行包和完整安装可能还需下载的 CLI 本体保留时间。
	npm, cancel := context.WithTimeout(ctx, 4*time.Minute)
	npmErr := service.installACPFromNPM(npm, root, tool, managedClaudeACPVersion)
	cancel()
	if npmErr == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	native, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := service.installClaudeACP(native, root); err != nil {
		return errors.Join(npmErr, err)
	}
	return nil
}

// installClaudeACP 读取固定官方资产，只落盘独立适配器，由已选择的 Claude CLI 提供本体。
func (service *ToolReleases) installClaudeACP(ctx context.Context, root string) error {
	target := runtime.GOOS + "-" + distributionArch(runtime.GOARCH)
	zipped := runtime.GOOS != "linux"
	suffix, entry := ".tar.gz", "claude-agent-acp"
	if zipped {
		suffix = ".zip"
	}
	if runtime.GOOS == "windows" {
		entry += ".exe"
	}
	sum := claudeArchiveChecksums[target]
	if sum == "" {
		return errors.New("当前平台没有 Claude ACP 独立安装包")
	}
	asset := runtimeAsset{
		version: managedClaudeACPVersion, sum: sum, zip: zipped,
		urls: []string{"https://github.com/agentclientprotocol/claude-agent-acp/releases/download/v" +
			managedClaudeACPVersion + "/claude-agent-acp-" + target + suffix},
	}
	return service.installRuntime(ctx, root, asset, entry, func(name string) string {
		if path.Base(name) == entry {
			return entry
		}
		return ""
	}, func(payload string) error {
		_, err := exec.LookPath(filepath.Join(payload, entry))
		return err
	})
}

// InstalledModel 为下一轮组装 CLI，本机程序优先于工作台托管本体。
// 适配器可来自本机或工作台目录，已受理的任务继续使用旧快照。
//
//	model := releases.InstalledModel(ai.ProviderCodex, startupModel)
func (service *ToolReleases) InstalledModel(provider ai.Provider, base ai.Model) ai.Model {
	managed := service.Active(provider)
	if managed == "" && adapter.LocalACPTool(provider) == "" {
		return base
	}
	if provider == ai.ProviderExternal {
		if base != nil && strings.TrimSpace(os.Getenv("YQM_EXTERNAL_ACP_BIN")) != "" {
			return base
		}
		return adapter.ExternalACPFromEnvironment(managed)
	}
	if model := adapter.ManagedACPModel(provider, componentEntry(service.acpRoot(provider)), service.managedNode(), managed); model != nil {
		return model
	}
	return base
}
