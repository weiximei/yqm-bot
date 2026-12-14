package toolrelease

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

// catalogPackageRoot 把 npm 发行版与原生安装器隔离，目录 ID 来自固定注册表。
func (service *ToolReleases) catalogPackageRoot(tool ai.CatalogTool) string {
	return filepath.Join(service.root, "catalog-"+string(tool.ID))
}

// CatalogLatest 查询目录工具的稳定版，仍使用固定发行源和本机管理目录。
//
//	release, err := releases.CatalogLatest(ctx, tool, program.Version)
func (service *ToolReleases) CatalogLatest(ctx context.Context, tool ai.CatalogTool, installed string) (ReleaseView, error) {
	if tool.Provider == ai.ProviderExternal {
		view := service.catalogPlan(tool)
		switch view.Component {
		case InstallExisting, InstallRuntime:
			view.Installed = installed
			return view, nil
		case InstallAdapter:
			archive, err := service.catalogPackageRelease(ctx, tool)
			view.Latest, view.Installed = archive.version, installed
			return view, err
		}
	}
	if tool.ID == ai.CatalogCopilot {
		asset, err := service.copilotRelease(ctx)
		if err != nil {
			return ReleaseView{}, err
		}
		return ReleaseView{Latest: asset.version, Installed: installed,
			Managed: readManagedRelease(service.catalogPackageRoot(tool)).Version, UpdateAvailable: versionOlder(installed, asset.version)}, nil
	}
	if tool.Package == "" {
		return service.Latest(ctx, tool.Provider, installed)
	}
	archive, err := service.catalogPackageRelease(ctx, tool)
	if err != nil {
		return ReleaseView{}, err
	}
	return ReleaseView{Latest: archive.version, Installed: installed,
		Managed: readManagedRelease(service.catalogPackageRoot(tool)).Version, UpdateAvailable: versionOlder(installed, archive.version)}, nil
}

// catalogPlan 根据当前本机入口选择最小安装范围，安装开始前再次调用。
func (service *ToolReleases) catalogPlan(tool ai.CatalogTool) ReleaseView {
	entry := service.catalogEntry(tool)
	if tool.ID == ai.CatalogPi {
		pi := service.PiCommand(catalogScript(entry))
		if pi != "" && !entry.Installed {
			return ReleaseView{Component: InstallAdapter}
		}
		if pi == "" && (entry.Command != "" || entry.NeedsNode) {
			return ReleaseView{Component: InstallRuntime, Latest: piRuntimeVersion}
		}
	}
	if entry.NeedsNode {
		return ReleaseView{Component: InstallRuntime, Latest: workbenchNodeVersion}
	}
	if service.localCatalogEntry(tool).Command != "" {
		return ReleaseView{Component: InstallExisting}
	}
	return ReleaseView{}
}

// catalogPackageRelease 从 npm 官方元数据绑定目录包的稳定版本、归档地址与摘要。
func (service *ToolReleases) catalogPackageRelease(ctx context.Context, tool ai.CatalogTool) (nativeRelease, error) {
	return service.catalogVersion(ctx, tool, "latest")
}

// catalogVersion 校验指定 npm 版本的官方清单；latest 仅用于目录展示的稳定版。
func (service *ToolReleases) catalogVersion(ctx context.Context, tool ai.CatalogTool, version string) (nativeRelease, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var release struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Dist    struct {
			Integrity string `json:"integrity"`
		} `json:"dist"`
	}
	if err := service.metadata(ctx, registry+tool.Package+"/"+version, &release); err != nil ||
		release.Name != tool.Package || !localprogram.StableVersion(release.Version) ||
		(version != "latest" && version != release.Version) {
		return nativeRelease{}, errors.New("无法确认工具的稳定版本")
	}
	digest, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(release.Dist.Integrity, "sha512-"))
	if err != nil || !strings.HasPrefix(release.Dist.Integrity, "sha512-") || len(digest) != sha512.Size {
		return nativeRelease{}, errors.New("稳定版缺少完整性校验")
	}
	asset := registry + tool.Package + "/-/" + path.Base(tool.Package) + "-" + release.Version + ".tgz"
	return nativeRelease{version: release.Version, asset: asset, digest: digest}, nil
}

// InstallCatalog 按用户确认的范围安装目录工具或补齐适配器，将新增组件发布到工作台私有目录。
// Copilot 使用官方原生归档，其他目录包通过 npm 校验完整性，安装期禁用包脚本和全局写入。
//
//	version, err := releases.InstallCatalog(ctx, tool, view.Latest, view.Component)
func (service *ToolReleases) InstallCatalog(ctx context.Context, tool ai.CatalogTool, expected string, component InstallComponent) (string, error) {
	if tool.Package == "" && !(tool.Provider == ai.ProviderExternal && component == InstallRuntime) {
		if tool.Provider == ai.ProviderExternal && service.localCatalogEntry(tool).Command != "" {
			return "", ErrReleaseChanged
		}
		return service.Install(ctx, tool.Provider, expected, component)
	}
	select {
	case service.installing <- struct{}{}:
		defer func() { <-service.installing }()
	default:
		return "", ErrInstalling
	}
	ctx, cancel := context.WithTimeout(ctx, ToolInstallTimeout)
	defer cancel()
	plan := service.catalogPlan(tool)
	if component != plan.Component || component == InstallExisting {
		return "", ErrReleaseChanged
	}
	if component == InstallRuntime {
		if expected != plan.Latest {
			return "", ErrReleaseChanged
		}
		return expected, service.prepareCatalogRuntime(ctx, tool)
	}
	if tool.ID == ai.CatalogCopilot {
		return service.installCopilot(ctx, tool, expected)
	}
	release, err := service.catalogPackageRelease(ctx, tool)
	if err != nil {
		return "", err
	}
	if release.version != expected || service.catalogPlan(tool).Component != component {
		return "", ErrReleaseChanged
	}
	base := service.catalogPackageRoot(tool)
	if tool.ID == ai.CatalogPi && component == InstallComplete && service.PiCommand(catalogScript(service.catalogEntry(tool))) == "" {
		if err := service.preparePiRuntime(ctx); err != nil {
			return "", err
		}
	}
	if readManagedRelease(base).Version == expected {
		return expected, nil
	}
	if err := service.installNPMPayload(ctx, base, tool, release, false); err != nil {
		return "", err
	}
	return expected, nil
}

// prepareCatalogRuntime 补齐已安装目录工具所缺的运行时，保留原工具入口。
func (service *ToolReleases) prepareCatalogRuntime(ctx context.Context, tool ai.CatalogTool) error {
	entry := service.catalogEntry(tool)
	if tool.ID == ai.CatalogPi && service.PiCommand(catalogScript(entry)) == "" {
		return service.preparePiRuntime(ctx)
	}
	stage, err := os.MkdirTemp("", "yqm-agent-runtime-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	_, err = service.executionNode(ctx, stage, false)
	return err
}

// preparePiRuntime 单独发布 Pi 本体，旧版同目录的本体由调用方优先复用。
func (service *ToolReleases) preparePiRuntime(ctx context.Context) error {
	if service.PiCommand("") != "" {
		return nil
	}
	tool := ai.CatalogTool{Package: piPackage, Bin: "pi"}
	release, err := service.catalogVersion(ctx, tool, piRuntimeVersion)
	if err != nil {
		return err
	}
	return service.installNPMPayload(ctx, service.piRuntimeRoot(), tool, release, false)
}

// installNPMPayload 暂存并发布 npm 工具。先校验主包，再锁定依赖及其下载地址。
func (service *ToolReleases) installNPMPayload(ctx context.Context, base string, tool ai.CatalogTool, release nativeRelease, omitOptional bool) error {
	if err := os.MkdirAll(base, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(base, ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	payload := filepath.Join(stage, "payload")
	if err := os.Mkdir(payload, 0700); err != nil {
		return err
	}
	primary := filepath.Join(stage, "catalog-package.tgz")
	if err := service.download(ctx, release, primary); err != nil {
		return err
	}
	if err := service.installCatalogPackage(ctx, stage, payload, []string{primary}, omitOptional); err != nil {
		return err
	}
	entry, version := localprogram.PackageEntry(filepath.Join(payload, "node_modules", filepath.FromSlash(tool.Package)), tool.Package, tool.Bin)
	if entry == "" || version != release.version {
		return errors.New("安装包入口与确认的版本不一致")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	relative, err := filepath.Rel(payload, entry)
	if err != nil || !filepath.IsLocal(relative) {
		return errors.New("安装包入口不在工作台工具目录")
	}
	directory := release.version + "-" + strings.TrimPrefix(filepath.Base(stage), ".install-")
	destination := filepath.Join(base, directory)
	if err := os.Rename(payload, destination); err != nil {
		return err
	}
	if err := publishRelease(base, installedRelease{Version: release.version, Directory: directory, Entry: filepath.ToSlash(relative)}); err != nil {
		return errors.Join(err, os.RemoveAll(destination))
	}
	return nil
}

// installCatalogPackage 用兼容的本机或工作台 Node.js 启动 npm。遇到 engines 不兼容时换用托管版重试一次。
func (service *ToolReleases) installCatalogPackage(ctx context.Context, stage, payload string, packages []string, omitOptional bool) error {
	current, err := service.prepareNode(ctx, stage, false)
	if err != nil {
		return errors.New("安装所需的 Node.js 未准备完成：" + err.Error())
	}
	options := []string{"--registry", registry, "--cache", filepath.Join(stage, "cache"),
		"--userconfig", filepath.Join(stage, "npmrc"), "--globalconfig", filepath.Join(stage, "npmrc-global"),
		"--ignore-scripts", "--no-audit", "--no-fund", "--engine-strict"}
	if omitOptional {
		options = append(options, "--omit=optional")
	}
	install := func(runtime nodeRuntime) (string, error) {
		run := func(job context.Context, action string, args ...string) (string, error) {
			command := append([]string{action}, options...)
			cmd := runtime.npmCommand(append(command, args...)...)
			cmd.Dir, cmd.Env = payload, installerEnvironment(stage, runtime.node)
			return adapter.RunLocalProbe(job, cmd)
		}
		return installLockedCatalog(ctx, payload, packages, run)
	}
	output, err := install(current)
	if err != nil && ctx.Err() == nil && strings.Contains(output, "EBADENGINE") && current.node != service.managedNode() {
		current, err = service.prepareNode(ctx, stage, true)
		if err != nil {
			return errors.New("本机 Node.js 版本不兼容，且未能准备工作台 Node.js：" + err.Error())
		}
		if err := os.RemoveAll(payload); err != nil {
			return err
		}
		if err := os.Mkdir(payload, 0700); err != nil {
			return err
		}
		_, err = install(current)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return errors.New("工具安装未完成，请检查网络与工具所需的 Node.js 版本")
	}
	return nil
}
