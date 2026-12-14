// Package toolrelease 管理工作台工具的官方发行、托管安装与运行时准备。
package toolrelease

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

// ErrReleaseChanged 表示浏览器确认的版本或安装范围已变更，需要重新查询。
var ErrReleaseChanged = errors.New("工具版本或本机安装状态已变更，请重新检查")

// ErrInstalling 表示这台 Go 服务正在安装一个 AI 工具。
var ErrInstalling = errors.New("已有 AI 工具正在安装")

// InstallComponent 表示确认页授权准备的组件，旧请求省略时使用完整安装。
type InstallComponent string

const (
	// InstallComplete 按需准备 CLI 及其依赖。
	InstallComplete InstallComponent = ""
	// InstallAdapter 复用已有 CLI，仅准备缺少的适配器和它的运行环境。
	InstallAdapter InstallComponent = "adapter"
	// InstallRuntime 复用已安装的工具或适配器，仅准备缺少的运行环境。
	InstallRuntime InstallComponent = "runtime"
	// InstallExisting 表示发现可直接使用的本机入口，无需提交安装请求。
	InstallExisting InstallComponent = "existing"
)

// ValidInstallComponent 检查安装请求中的组件。已有可用入口时由调用方直接复用。
//
//	valid := toolrelease.ValidInstallComponent(toolrelease.InstallAdapter)
func ValidInstallComponent(component InstallComponent) bool {
	return component == InstallComplete || component == InstallAdapter || component == InstallRuntime
}

// ReleaseView 是公开的工具更新信息，包含已确认的稳定版本与本地运行版本。
type ReleaseView struct {
	// Latest 是待安装组件的稳定版本，已有可用入口时为空。
	Latest string `json:"latest"`
	// Installed 是当前工具版本，未能确定时为空。
	Installed string `json:"installed"`
	// UpdateAvailable 表示当前工具低于最新稳定版本。
	UpdateAvailable bool `json:"updateAvailable"`
	// Managed 是已安装在本工作台目录的版本，重启后可用于 Go。
	Managed string `json:"managed"`
	// Component 是需要补齐的组件，省略表示完整安装。
	Component InstallComponent `json:"component,omitempty"`
}

// ToolReleases 仅管理应用目录以内的固定官方发行版。
type ToolReleases struct {
	// root 是和运行平台绑定的工作台工具目录。
	root string
	// client 只访问核对过的 HTTPS 发行源，不跟随重定向。
	client *http.Client
	// installing 对同一个本机服务的安装操作作全局互斥。
	installing chan struct{}
	// terminalPreparation 是自动启动终端和设置页共用的运行时准备任务。
	terminalPreparation terminalPreparation
}

// New 将安装目录绑定到当前数据根。查询不会创建目录或改变运行配置。
//
//	releases := toolrelease.New(dataDir)
func New(dataDir string) *ToolReleases {
	return &ToolReleases{
		root:       filepath.Join(dataDir, "web-agent-tools", runtime.GOOS+"-"+runtime.GOARCH),
		client:     &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		installing: make(chan struct{}, 1),
	}
}

// nativeRelease 是经发行源确认的工具归档，npm 主包可复用地址和摘要而不设置原生入口。
type nativeRelease struct {
	// version 是已校验的稳定版本。
	version string
	// asset 是从固定发行源解析的 HTTPS 安装包地址。
	asset string
	// digest 是发行清单的 SHA-512 原始字节。
	digest []byte
	// executable 是此品牌在当前平台的程序名。
	executable string
}

// installedRelease 保存单个品牌的待启用版本及该版本目录中的相对入口。
type installedRelease struct {
	// Version 是已发布、可供下次启动使用的版本。
	Version string `json:"version"`
	// Directory 是本次安装独占的目录名，失败重试不覆盖仍可能被使用的版本目录。
	Directory string `json:"directory"`
	// Entry 是版本目录内使用斜杠分隔的相对启动位置。
	Entry string `json:"entry"`
}

// registry 是 Go 固定使用的 npm 公共源，不继承用户的 npm 配置。
const registry = "https://registry.npmjs.org/"

// npmMirror 用于下载已用官方摘要锁定的归档，不用于解析依赖元数据。
const npmMirror = "https://registry.npmmirror.com/"

// archiveLimit 是单个压缩安装包的字节上限。
const archiveLimit = 768 << 20

// ToolInstallTimeout 限制原生工具及依赖的完整下载和发布，覆盖慢速下载的大型平台包。
const ToolInstallTimeout = 8 * time.Minute

// Active 返回已完整发布的合法入口。下一次受理使用新的发布指针，旧运行继续使用原快照。
//
//	program := releases.Active(ai.ProviderCodex)
func (service *ToolReleases) Active(provider ai.Provider) string {
	current := service.managed(provider)
	if current.Version == "" {
		return ""
	}
	return filepath.Join(service.root, string(provider), current.Directory, filepath.FromSlash(current.Entry))
}

// managed 读取有界本地指针，并确认入口仍在该版本目录。
func (service *ToolReleases) managed(provider ai.Provider) (release installedRelease) {
	if !ai.ValidProvider(provider) {
		return
	}
	return readManagedRelease(filepath.Join(service.root, string(provider)))
}

// readManagedRelease 检查已发布安装指针和实际入口。
func readManagedRelease(base string) installedRelease {
	return readPublishedRelease(base, "")
}

// readPublishedRelease 按稳定版本规则或调用方固定版本读取并校验已发布入口。
func readPublishedRelease(base, fixedVersion string) (release installedRelease) {
	file, err := os.Open(filepath.Join(base, "active.json"))
	if err != nil {
		return
	}
	defer file.Close()
	if json.NewDecoder(io.LimitReader(file, 4096)).Decode(&release) != nil {
		return installedRelease{}
	}
	versionAllowed := localprogram.StableVersion(release.Version)
	if fixedVersion != "" {
		versionAllowed = release.Version == fixedVersion
	}
	if !versionAllowed || !strings.HasPrefix(release.Directory, release.Version+"-") ||
		filepath.Base(release.Directory) != release.Directory || !filepath.IsLocal(release.Directory) || !filepath.IsLocal(filepath.FromSlash(release.Entry)) {
		return installedRelease{}
	}
	root, err := os.OpenRoot(filepath.Join(base, release.Directory))
	if err != nil {
		return installedRelease{}
	}
	defer root.Close()
	info, err := root.Stat(filepath.FromSlash(release.Entry))
	if err != nil || !info.Mode().IsRegular() {
		return installedRelease{}
	}
	return
}

// Latest 返回可确认的安装版本。可复用本体时只查询本机状态，其他情况查询固定发行源。
//
//	view, err := releases.Latest(ctx, provider, installedVersion)
func (service *ToolReleases) Latest(ctx context.Context, provider ai.Provider, installed string) (ReleaseView, error) {
	if version := adapterVersion(provider); version != "" {
		local := adapter.LocalACPTool(provider) != ""
		if local || service.Active(provider) != "" {
			if service.InstalledModel(provider, nil) == nil {
				return ReleaseView{Latest: version, Installed: installed, Component: InstallAdapter}, nil
			}
			if local {
				return ReleaseView{Installed: installed, Component: InstallExisting}, nil
			}
		}
	}
	if provider == ai.ProviderGoogle && adapter.LocalACPTool(provider) != "" {
		return ReleaseView{Installed: installed, Component: InstallExisting}, nil
	}
	if provider == ai.ProviderExternal && service.localOpenCode() {
		return ReleaseView{Installed: installed, Component: InstallExisting}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	release, err := service.resolve(ctx, provider)
	if err != nil {
		return ReleaseView{}, err
	}
	return ReleaseView{Latest: release.version, Installed: installed,
		Managed: service.managed(provider).Version, UpdateAvailable: versionOlder(installed, release.version)}, nil
}

// versionOlder 比较公开版本号中的三段数字，未确认的本地版本不标作可更新。
func versionOlder(a, b string) bool {
	if !localprogram.StableVersion(a) || !localprogram.StableVersion(b) {
		return false
	}
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range x {
		n, _ := strconv.Atoi(x[i])
		m, _ := strconv.Atoi(y[i])
		if n != m {
			return n < m
		}
	}
	return false
}

// resolve 选择当前平台的官方发行源，下载地址由固定注册表构造。
func (service *ToolReleases) resolve(ctx context.Context, provider ai.Provider) (nativeRelease, error) {
	platform, arch := runtime.GOOS, runtime.GOARCH
	if (platform != "darwin" && platform != "linux" && platform != "windows") || (arch != "arm64" && arch != "amd64") {
		return nativeRelease{}, errors.New("当前平台没有应用内安装包")
	}
	if provider == ai.ProviderGoogle {
		return service.googleRelease(ctx, platform, arch)
	}
	if arch == "amd64" {
		arch = "x64"
	}
	npmPlatform := platform
	if platform == "windows" && provider != ai.ProviderExternal {
		npmPlatform = "win32"
	}
	target := npmPlatform + "-" + arch
	var base, pkg, bin, suffix string
	switch provider {
	case ai.ProviderCodex:
		base, pkg, bin = "@openai/codex", "@openai/codex", "codex"
		suffix = "-" + target
	case ai.ProviderClaude:
		base, pkg, bin = "@anthropic-ai/claude-code", "@anthropic-ai/claude-code-"+target, "claude"
	case ai.ProviderExternal:
		base, pkg, bin = "opencode-ai", "opencode-"+target, "opencode"
	default:
		return nativeRelease{}, errors.New("该品牌没有应用内安装来源")
	}
	if platform == "windows" {
		bin += ".exe"
	}
	return service.npmNativeRelease(ctx, base, pkg, suffix, bin)
}

// npmNativeRelease 从固定 npm 包名、稳定版和平台发行清单取得原生归档与官方摘要。
func (service *ToolReleases) npmNativeRelease(ctx context.Context, base, pkg, suffix, bin string) (nativeRelease, error) {
	type document struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Dist    struct {
			Integrity string `json:"integrity"`
		} `json:"dist"`
	}
	var latest, info document
	if err := service.metadata(ctx, registry+base+"/latest", &latest); err != nil || latest.Name != base || !localprogram.StableVersion(latest.Version) {
		return nativeRelease{}, errors.New("无法确认官方稳定版本")
	}
	tag := latest.Version + suffix
	if err := service.metadata(ctx, registry+pkg+"/"+tag, &info); err != nil || info.Name != pkg || info.Version != tag {
		return nativeRelease{}, errors.New("当前平台的官方安装包不可用")
	}
	digest, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(info.Dist.Integrity, "sha512-"))
	if !strings.HasPrefix(info.Dist.Integrity, "sha512-") || err != nil || len(digest) != sha512.Size {
		return nativeRelease{}, errors.New("官方安装包缺少完整性校验")
	}
	return nativeRelease{latest.Version, registry + pkg + "/-/" + path.Base(pkg) + "-" + tag + ".tgz", digest, bin}, nil
}

// googleRelease 仅读取 Google 官方平台清单及其限定的存储桶。
func (service *ToolReleases) googleRelease(ctx context.Context, platform, arch string) (nativeRelease, error) {
	const manifest = "https://antigravity-cli-auto-updater-974169037036.us-central1.run.app/manifests/"
	var info struct {
		Version string `json:"version"`
		URL     string `json:"url"`
		SHA512  string `json:"sha512"`
	}
	err := service.metadata(ctx, manifest+platform+"_"+arch+".json", &info)
	link, parseErr := url.Parse(info.URL)
	digest, digestErr := hex.DecodeString(info.SHA512)
	if err != nil || parseErr != nil || link.Scheme != "https" || link.Host != "storage.googleapis.com" || link.User != nil ||
		!strings.HasPrefix(link.Path, "/antigravity-public/antigravity-cli/") ||
		!localprogram.StableVersion(info.Version) || digestErr != nil || len(digest) != sha512.Size {
		return nativeRelease{}, errors.New("无法确认 Google Antigravity 官方安装包")
	}
	bin := "agy"
	if platform == "windows" {
		bin += ".exe"
	}
	return nativeRelease{info.Version, link.String(), digest, bin}, nil
}

// metadata 取得有限大小的稳定版元数据，不跟随重定向。
func (service *ToolReleases) metadata(ctx context.Context, address string, result any) error {
	body, err := service.get(ctx, address)
	if err != nil {
		return err
	}
	defer body.Close()
	return json.NewDecoder(io.LimitReader(body, 2<<20)).Decode(result)
}

// get 只供已验证发行源和从固定包名拼接的请求使用。
func (service *ToolReleases) get(ctx context.Context, address string) (io.ReadCloser, error) {
	return releaseBody(ctx, service.client, address)
}

// releaseBody 使用调用方选定的重定向策略取得固定发行源的成功响应。
func releaseBody(ctx context.Context, client *http.Client, address string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, errors.New("发行源请求失败")
	}
	return response.Body, nil
}

// Install 按用户确认的范围准备组件或安装 CLI 稳定版本，操作期间重新确认本机状态。
//
//	version, err := releases.Install(ctx, provider, view.Latest, view.Component)
func (service *ToolReleases) Install(ctx context.Context, provider ai.Provider, expected string, component InstallComponent) (string, error) {
	select {
	case service.installing <- struct{}{}:
		defer func() { <-service.installing }()
	default:
		return "", ErrInstalling
	}
	ctx, cancel := context.WithTimeout(ctx, ToolInstallTimeout)
	defer cancel()
	local := adapter.LocalACPTool(provider)
	if component == InstallAdapter {
		version := adapterVersion(provider)
		if version == "" || version != expected || (local == "" && service.Active(provider) == "") {
			return "", ErrReleaseChanged
		}
		if err := service.preparedACP(ctx, provider); err != nil {
			return "", fmt.Errorf("准备 ACP 适配器失败：%w", err)
		}
		if service.InstalledModel(provider, nil) == nil {
			return "", ErrReleaseChanged
		}
		return version, nil
	}
	if component != InstallComplete || local != "" || (provider == ai.ProviderExternal && service.localOpenCode()) {
		return "", ErrReleaseChanged
	}
	release, err := service.resolve(ctx, provider)
	if err != nil {
		return "", err
	}
	if expected != release.version {
		return "", ErrReleaseChanged
	}
	if err := service.preparedACP(ctx, provider); err != nil {
		return "", fmt.Errorf("准备 ACP 适配器失败：%w", err)
	}
	if adapter.LocalACPTool(provider) != "" || (provider == ai.ProviderExternal && service.localOpenCode()) {
		return "", ErrReleaseChanged
	}
	if service.managed(provider).Version == release.version {
		return release.version, nil
	}
	base := filepath.Join(service.root, string(provider))
	return service.installNativeRelease(ctx, provider, base, release)
}

// installNativeRelease 校验归档并探测程序版本，在全部成功后原子发布启用入口。
func (service *ToolReleases) installNativeRelease(ctx context.Context, provider ai.Provider, base string, release nativeRelease) (string, error) {
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(base, ".install-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	archive := filepath.Join(stage, "download")
	if err := service.download(ctx, release, archive); err != nil {
		return "", err
	}
	payload := filepath.Join(stage, "payload")
	if err := os.Mkdir(payload, 0700); err != nil {
		return "", err
	}
	entry, err := unpackNative(ctx, provider, release, archive, payload)
	if err != nil {
		return "", err
	}
	probeDir := filepath.Join(stage, "probe")
	if err := os.Mkdir(probeDir, 0700); err != nil {
		return "", err
	}
	probe, finishProbe := context.WithTimeout(ctx, 10*time.Second)
	defer finishProbe()
	cmd := exec.Command(filepath.Join(payload, filepath.FromSlash(entry)), "--version")
	cmd.Dir = probeDir
	cmd.Env = []string{"HOME=" + probeDir, "USERPROFILE=" + probeDir, "APPDATA=" + probeDir, "LOCALAPPDATA=" + probeDir,
		"XDG_CONFIG_HOME=" + probeDir, "XDG_CACHE_HOME=" + probeDir, "XDG_DATA_HOME=" + probeDir,
		"SystemRoot=" + os.Getenv("SystemRoot"), "PATH=" + os.Getenv("PATH"),
		"DISABLE_AUTOUPDATER=1", "AGY_CLI_DISABLE_AUTO_UPDATE=true", "OPENCODE_DISABLE_AUTOUPDATE=true"}
	output, err := adapter.RunLocalProbe(probe, cmd)
	if err != nil || localprogram.VersionFromOutput(output) != release.version {
		return "", errors.New("安装包中的程序版本与发行清单不一致")
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	directoryName := release.version + "-" + strings.TrimPrefix(filepath.Base(stage), ".install-")
	destination := filepath.Join(base, directoryName)
	if err := os.Rename(payload, destination); err != nil {
		return "", err
	}
	if err := publishRelease(base, installedRelease{Version: release.version, Directory: directoryName, Entry: entry}); err != nil {
		return "", errors.Join(err, os.RemoveAll(destination))
	}
	return release.version, nil
}

// download 优先从 npm 国内镜像下载已由官方清单确认的归档。镜像失败或摘要不符时回退官方源。
func (service *ToolReleases) download(ctx context.Context, release nativeRelease, destination string) error {
	if relative, ok := strings.CutPrefix(release.asset, registry); ok {
		mirror := release
		mirror.asset = npmMirror + relative
		client := *service.client
		client.CheckRedirect = runtimeRedirect
		attempt, cancel := context.WithTimeout(ctx, 2*time.Minute)
		err := copyVerifiedNative(attempt, &client, mirror, destination)
		cancel()
		if err == nil {
			return nil
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return copyVerifiedNative(ctx, service.client, release, destination)
}

// publishRelease 以同目录原子替换发布完整安装，任何写入失败保留旧指针。
func publishRelease(base string, release installedRelease) error {
	record, err := json.Marshal(release)
	if err != nil {
		return err
	}
	pointer, err := os.CreateTemp(base, ".active-")
	if err != nil {
		return err
	}
	name := pointer.Name()
	defer os.Remove(name)
	_, err = pointer.Write(record)
	if err := errors.Join(err, pointer.Close()); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(base, "active.json"))
}

// copyVerifiedNative 用同一官方 SHA-512 校验镜像或原始地址提供的归档。
func copyVerifiedNative(ctx context.Context, client *http.Client, release nativeRelease, destination string) error {
	body, err := releaseBody(ctx, client, release.asset)
	if err != nil {
		return err
	}
	defer body.Close()
	file, err := os.Create(destination)
	if err != nil {
		return err
	}
	hash := sha512.New()
	n, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(body, archiveLimit+1))
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if n > archiveLimit || !bytes.Equal(hash.Sum(nil), release.digest) {
		return errors.New("安装包大小或校验值不匹配")
	}
	return nil
}

// unpackNative 只释放白名单普通文件，并用 os.Root 约束写入范围。
func unpackNative(ctx context.Context, provider ai.Provider, release nativeRelease, archive, destination string) (string, error) {
	if provider == ai.ProviderGoogle && strings.HasSuffix(release.asset, ".exe") {
		return release.executable, os.Rename(archive, filepath.Join(destination, release.executable))
	}
	file, err := os.Open(archive)
	if err != nil {
		return "", err
	}
	defer file.Close()
	stream, err := gzip.NewReader(file)
	if err != nil {
		return "", err
	}
	defer stream.Close()
	root, err := os.OpenRoot(destination)
	if err != nil {
		return "", err
	}
	defer root.Close()
	reader := tar.NewReader(io.LimitReader(stream, (1<<30)+1))
	var entry string
	for {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		name := header.Name
		if header.Typeflag != tar.TypeReg || !filepath.IsLocal(filepath.FromSlash(name)) || strings.Contains(name, "\\") || name != path.Clean(name) {
			continue
		}
		isTool := path.Base(name) == release.executable
		var accepted bool
		switch provider {
		case ai.ProviderCodex:
			accepted = strings.HasPrefix(name, "package/vendor/")
		case ai.ProviderGoogle:
			accepted = name == "antigravity" || name == release.executable
			isTool = accepted
		default:
			accepted = strings.HasPrefix(name, "package/") && isTool
		}
		if !accepted {
			continue
		}
		if isTool {
			if entry != "" {
				return "", errors.New("安装包包含多个启动程序")
			}
			if provider == ai.ProviderGoogle {
				name = release.executable
			}
			entry = name
		}
		local := filepath.FromSlash(name)
		if err := root.MkdirAll(filepath.Dir(local), 0700); err != nil {
			return "", err
		}
		mode := os.FileMode(0600)
		if isTool || header.Mode&0111 != 0 {
			mode = 0700
		}
		out, err := root.OpenFile(local, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return "", err
		}
		_, copyErr := io.CopyN(out, reader, header.Size)
		if err := errors.Join(copyErr, out.Close()); err != nil {
			return "", err
		}
	}
	if entry == "" {
		return "", fmt.Errorf("安装包未找到 %s", release.executable)
	}
	return entry, nil
}
