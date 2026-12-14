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

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

// workbenchNodeVersion 是工作台托管的 Node.js LTS 发行版。
const workbenchNodeVersion = "24.23.0"

// minimumCatalogNodeVersion 是复用本机 Node.js 的最低版本，npm 仍校验各包自己的 engines。
const minimumCatalogNodeVersion = "22.12.0"

// workbenchNPMVersion 仅在本机 Node.js 可用且没有兼容 npm 时单独安装。
const workbenchNPMVersion = "11.6.0"

// nodeArchiveChecksums 来自 https://nodejs.org/en/blog/release/v24.23.0/#shasums 。
var nodeArchiveChecksums = map[string]string{
	"darwin-arm64": "fceeebf57c1f4f18aa6aa92114e60e3a55fa8a31210fffac52a2886b24a957c6",
	"darwin-x64":   "fea7684ed898b204119a840a8283e7062eb61c5a185c1965996d2ebfc36ef666",
	"linux-arm64":  "bf65da170e4379961830989f2ae8e56cc537797ff836568da955ea66a267a7fd",
	"linux-x64":    "87245483164e626bcc267117435d5642609c53df37a26cc51d9545cc9956b49a",
	"win-arm64":    "aae1d7736df4a9ba8d29aa4e15690b067f3444d19c1988ffddc9edfa7e9fc348",
	"win-x64":      "7f8cb5585b380e593928948c25f94dedea987f5f5a8d51fbbf3b2a1511cc8772",
}

// nodeRuntime 绑定同一安装任务实际使用的 Node.js 和 npm 入口。
type nodeRuntime struct {
	node string
	npm  string
}

// nodeRuntimeRoot 是工作台独立维护的 Node.js 目录。
func (service *ToolReleases) nodeRuntimeRoot() string {
	return filepath.Join(service.root, "runtime-node")
}

// npmRuntimeRoot 隔离可与任意已验证解释器配合使用的 npm。
func (service *ToolReleases) npmRuntimeRoot() string {
	return filepath.Join(service.root, "runtime-npm")
}

// managedNode 返回已发布的 Node.js 入口，不读取或修改全局环境配置。
func (service *ToolReleases) managedNode() string {
	return componentEntry(service.nodeRuntimeRoot())
}

// nodeRuntimeEntries 返回官方归档内 Node 和 npm 的启动文件。
func nodeRuntimeEntries() (node, npm string) {
	if runtime.GOOS == "windows" {
		return "node.exe", "node_modules/npm/bin/npm-cli.js"
	}
	return "bin/node", "lib/node_modules/npm/bin/npm-cli.js"
}

// distributionArch 转换 Go 架构名称为发行包所用命名。
func distributionArch(arch string) string {
	if arch == "amd64" {
		return "x64"
	}
	return arch
}

// nodeAsset 返回当前平台固定的官方 LTS 文件及镜像地址。
func nodeAsset() (runtimeAsset, string, error) {
	platform, extension := runtime.GOOS, ".tar.gz"
	if platform == "windows" {
		platform, extension = "win", ".zip"
	}
	target := platform + "-" + distributionArch(runtime.GOARCH)
	sum := nodeArchiveChecksums[target]
	if sum == "" {
		return runtimeAsset{}, "", errors.New("当前平台没有工作台托管的 Node.js 安装包")
	}
	directory := "node-v" + workbenchNodeVersion + "-" + target
	relative := "v" + workbenchNodeVersion + "/" + directory + extension
	return runtimeAsset{
		version: workbenchNodeVersion,
		urls: []string{
			"https://cdn.npmmirror.com/binaries/node/" + relative,
			"https://nodejs.org/dist/" + relative,
		},
		sum:           sum,
		zip:           extension == ".zip",
		mirrorTimeout: 2 * time.Minute,
	}, directory, nil
}

// nodeAt 由官方 Node 入口解析同一目录中的 npm 脚本。
func nodeAt(node string) nodeRuntime {
	entry, npm := nodeRuntimeEntries()
	root := filepath.Dir(node)
	if strings.Contains(entry, "/") {
		root = filepath.Dir(root)
	}
	return nodeRuntime{node: node, npm: filepath.Join(root, filepath.FromSlash(npm))}
}

// verify 检查 Node.js 版本，并在无用户 npm 配置的临时目录确认 npm 可运行。
func (current nodeRuntime) verify(ctx context.Context, directory, requiredVersion string) error {
	check, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := verifyNode(check, directory, current.node, requiredVersion); err != nil {
		return err
	}
	return current.verifyNPM(check, directory, "")
}

// verifyNPM 在已验证的 Node.js 上单独检查 npm 入口和可选固定版本。
func (current nodeRuntime) verifyNPM(ctx context.Context, directory, requiredVersion string) error {
	if current.npm == "" {
		return errors.New("未找到 npm 入口")
	}
	cmd := current.npmCommand("--version")
	cmd.Dir, cmd.Env = directory, installerEnvironment(directory, current.node)
	output, err := adapter.RunLocalProbe(ctx, cmd)
	version := localprogram.VersionFromOutput(output)
	if err != nil || version == "" || (requiredVersion != "" && version != requiredVersion) {
		return errors.New("npm 检查失败")
	}
	return nil
}

// verifyNode 单独检查现有 JavaScript 入口所需的解释器，不依赖 npm。
func verifyNode(ctx context.Context, directory, node, requiredVersion string) error {
	cmd := exec.Command(node, "--version")
	cmd.Dir, cmd.Env = directory, installerEnvironment(directory, node)
	output, err := adapter.RunLocalProbe(ctx, cmd)
	version := strings.TrimPrefix(strings.TrimSpace(output), "v")
	if err != nil || !localprogram.StableVersion(version) ||
		versionOlder(version, minimumCatalogNodeVersion) || (requiredVersion != "" && version != requiredVersion) {
		return errors.New("Node.js 版本检查失败或版本不兼容")
	}
	return nil
}

// npmCommand 始终让 JS 入口使用已核对的 Node，原生或 Unix 包装器使用固定绝对路径。
func (current nodeRuntime) npmCommand(args ...string) *exec.Cmd {
	if filepath.Ext(current.npm) == ".js" {
		return exec.Command(current.node, append([]string{current.npm}, args...)...)
	}
	return exec.Command(current.npm, args...)
}

// installerEnvironment 只给本次子进程使用选定的 Node 路径和私有配置目录。
func installerEnvironment(directory, node string) []string {
	path := append([]string{filepath.Dir(node)}, filepath.SplitList(os.Getenv("PATH"))...)
	return localprogram.WithPath([]string{"HOME=" + directory, "USERPROFILE=" + directory, "APPDATA=" + directory, "LOCALAPPDATA=" + directory,
		"XDG_CONFIG_HOME=" + directory, "PATH=" + strings.Join(path, string(os.PathListSeparator)), "SystemRoot=" + os.Getenv("SystemRoot"),
		"TMPDIR=" + directory, "TEMP=" + directory, "TMP=" + directory})
}

// localNPM 查找与解释器同目录或 PATH 上的 npm，Windows 使用 JS 入口。
func localNPM(node string) string {
	if filepath.IsAbs(node) {
		if bundled := nodeAt(node).npm; isNodeRuntimeFile(bundled) {
			return bundled
		}
	}
	npm, _ := localprogram.Find("npm")
	if !filepath.IsAbs(npm) {
		return ""
	}
	if runtime.GOOS == "windows" {
		npm = filepath.Join(filepath.Dir(npm), "node_modules", "npm", "bin", "npm-cli.js")
	} else if path, err := filepath.EvalSymlinks(npm); err == nil {
		npm = path
	}
	return npm
}

// isNodeRuntimeFile 判断 Node 发行包的 JavaScript 入口是否仍存在。
func isNodeRuntimeFile(path string) bool {
	file, err := os.Stat(path)
	return err == nil && file.Mode().IsRegular()
}

// prepareNode 复用兼容的本机 Node.js 及 npm。只缺 npm 时单独准备该组件。
// managedOnly 由 ABI 或包版本兼容失败后的回退调用使用。
func (service *ToolReleases) prepareNode(ctx context.Context, stage string, managedOnly bool) (nodeRuntime, error) {
	node := service.existingNode(ctx, stage, managedOnly)
	npm := localNPM(node)
	if node == "" {
		if npm == "" {
			npm = componentEntry(service.npmRuntimeRoot())
		}
		if npm == "" {
			npm = localNPM(service.managedNode())
		}
		var err error
		node, err = service.installNode(ctx, stage, npm == "")
		if err != nil {
			return nodeRuntime{}, err
		}
		if npm == "" {
			return nodeAt(node), nil
		}
	}
	return service.prepareNPM(ctx, stage, nodeRuntime{node: node, npm: npm})
}

// installNode 校验平台发行包；只有调用方还需要 npm 时才解包 npm。
func (service *ToolReleases) installNode(ctx context.Context, stage string, withNPM bool) (string, error) {
	asset, directory, err := nodeAsset()
	if err != nil {
		return "", err
	}
	node, npm := nodeRuntimeEntries()
	selectFile := func(name string) string {
		relative, ok := strings.CutPrefix(name, directory+"/")
		if ok && (relative == node || (withNPM && strings.HasPrefix(relative, strings.TrimSuffix(npm, "bin/npm-cli.js")))) {
			return relative
		}
		return ""
	}
	err = service.installRuntime(ctx, service.nodeRuntimeRoot(), asset, node, selectFile, func(payload string) error {
		candidate := filepath.Join(payload, filepath.FromSlash(node))
		if withNPM {
			return nodeAt(candidate).verify(ctx, stage, asset.version)
		}
		probe, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		return verifyNode(probe, stage, candidate, asset.version)
	})
	if err != nil {
		return "", err
	}
	return service.managedNode(), nil
}

// executionNode 为已有 JS 工具或原生模块准备兼容解释器，无需检查 npm。
func (service *ToolReleases) executionNode(ctx context.Context, stage string, managedOnly bool) (string, error) {
	if node := service.existingNode(ctx, stage, managedOnly); node != "" {
		return node, nil
	}
	return service.installNode(ctx, stage, false)
}

// existingNode 优先探测本机解释器，随后探测已托管版本，最多各启动一次版本检查。
func (service *ToolReleases) existingNode(ctx context.Context, stage string, managedOnly bool) string {
	var local string
	if !managedOnly {
		local, _ = localprogram.Find("node")
	}
	for _, node := range []string{local, service.managedNode()} {
		if !filepath.IsAbs(node) {
			continue
		}
		probe, cancel := context.WithTimeout(ctx, 8*time.Second)
		err := verifyNode(probe, stage, node, "")
		cancel()
		if err == nil {
			return node
		}
	}
	return ""
}

// prepareNPM 依次探测现有 npm、已托管 npm 和已有 Node 发行包附带的 npm。
// 仅在这些入口均不可用时校验并发布独立的官方 npm 包。
func (service *ToolReleases) prepareNPM(ctx context.Context, stage string, current nodeRuntime) (nodeRuntime, error) {
	const entry = "bin/npm-cli.js"
	base := service.npmRuntimeRoot()
	var bundled string
	if node := service.managedNode(); node != "" {
		bundled = nodeAt(node).npm
	}
	for _, candidate := range []string{current.npm, componentEntry(base), bundled} {
		current.npm = candidate
		probe, cancel := context.WithTimeout(ctx, 8*time.Second)
		err := current.verifyNPM(probe, stage, "")
		cancel()
		if err == nil {
			return current, nil
		}
	}
	release, err := service.catalogVersion(ctx, ai.CatalogTool{Package: "npm"}, workbenchNPMVersion)
	if err != nil {
		return nodeRuntime{}, err
	}
	err = publishRuntimeArchive(ctx, base, release.version, entry, false, func(name string) string {
		relative, _ := strings.CutPrefix(name, "package/")
		if relative == name {
			return ""
		}
		return relative
	}, func(payload string) error {
		probe, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		return (nodeRuntime{node: current.node, npm: filepath.Join(payload, filepath.FromSlash(entry))}).verifyNPM(probe, stage, release.version)
	}, func(archive string) error { return service.download(ctx, release, archive) })
	if err != nil {
		return nodeRuntime{}, err
	}
	return nodeRuntime{node: current.node, npm: componentEntry(base)}, nil
}
