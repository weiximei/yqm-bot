package toolrelease

import (
	"context"
	"errors"
	"path"
	"runtime"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// copilotRelease 读取 GitHub 在 npm 发布的平台专包，直接使用其预编译程序。
func (service *ToolReleases) copilotRelease(ctx context.Context) (nativeRelease, error) {
	platform, arch := runtime.GOOS, distributionArch(runtime.GOARCH)
	if (platform != "darwin" && platform != "linux" && platform != "windows") || (arch != "x64" && arch != "arm64") {
		return nativeRelease{}, errors.New("当前平台没有 Copilot CLI 官方安装包")
	}
	executable := "copilot"
	if platform == "windows" {
		platform, executable = "win32", "copilot.exe"
	}
	const base = "@github/copilot"
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return service.npmNativeRelease(ctx, base, base+"-"+platform+"-"+arch, "", executable)
}

// isNativeCopilot 区分原生发布文件与旧版 npm 的 JS 启动入口。
func isNativeCopilot(entry string) bool {
	return path.Base(entry) == "copilot" || path.Base(entry) == "copilot.exe"
}

// installCopilot 沿用原生安装的完整性和版本检查，旧 npm 入口可保留至更新完成。
func (service *ToolReleases) installCopilot(ctx context.Context, tool ai.CatalogTool, expected string) (string, error) {
	release, err := service.copilotRelease(ctx)
	if err != nil {
		return "", err
	}
	if release.version != expected {
		return "", ErrReleaseChanged
	}
	base := service.catalogPackageRoot(tool)
	if installed := readManagedRelease(base); isNativeCopilot(installed.Entry) && installed.Version == expected {
		return expected, nil
	}
	return service.installNativeRelease(ctx, ai.ProviderExternal, base, release)
}
