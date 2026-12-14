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
)

// sdkPackage 是 Google 在 PyPI 发布并在官方文档指定的 Python 包。
const sdkPackage = "google-antigravity"

// sdkPyPI 是此功能的固定官方版本查询地址。
const sdkPyPI = "https://pypi.org/pypi/google-antigravity/json"

// sdkVersion 获取 PyPI 当前稳定版，未使用预览或被替换的包名。
func (service *ToolReleases) sdkVersion(ctx context.Context) (string, error) {
	var data struct {
		Info struct {
			// Name 是发行记录对应的包名。
			Name string `json:"name"`
			// Version 是 PyPI 公布的当前版本。
			Version string `json:"version"`
		} `json:"info"`
	}
	if err := service.metadata(ctx, sdkPyPI, &data); err != nil || data.Info.Name != sdkPackage || !localprogram.StableVersion(data.Info.Version) {
		return "", errors.New("无法确认 Antigravity SDK 官方稳定版本")
	}
	return data.Info.Version, nil
}

// AntigravitySDK 返回校验过的工作台专用 Python 解释器路径，空串表示未安装。
func (service *ToolReleases) AntigravitySDK() string {
	base := filepath.Join(service.root, sdkPackage)
	release := readManagedRelease(base)
	if release.Version == "" {
		return ""
	}
	return filepath.Join(base, release.Directory, filepath.FromSlash(release.Entry))
}

// LatestAntigravitySDK 查询 SDK 版本和本工作台专用 Python 环境的安装记录。
func (service *ToolReleases) LatestAntigravitySDK(ctx context.Context) (ReleaseView, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	version, err := service.sdkVersion(ctx)
	if err != nil {
		return ReleaseView{}, err
	}
	installed := readManagedRelease(filepath.Join(service.root, sdkPackage)).Version
	return ReleaseView{Latest: version, Managed: installed, Installed: installed, UpdateAvailable: versionOlder(installed, version)}, nil
}

// InstallAntigravitySDK 安装确认的官方版本，在独立 venv 导入并验证包后原子发布。
func (service *ToolReleases) InstallAntigravitySDK(ctx context.Context, expected string) error {
	select {
	case service.installing <- struct{}{}:
		defer func() { <-service.installing }()
	default:
		return ErrInstalling
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Minute)
	defer cancel()
	version, err := service.sdkVersion(ctx)
	if err != nil {
		return err
	}
	if version != expected {
		return ErrReleaseChanged
	}
	base := filepath.Join(service.root, sdkPackage)
	if readManagedRelease(base).Version == version {
		return nil
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		return err
	}
	directory, err := os.MkdirTemp(base, version+"-")
	if err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(directory)
		}
	}()
	environment := sdkInstallEnvironment(directory)
	python, err := installedPython(ctx, directory, environment)
	if err != nil {
		return err
	}
	if err := sdkCommand(ctx, directory, environment, python, "-I", "-m", "venv", "--copies", filepath.Join(directory, "venv")); err != nil {
		return errors.New("创建 Python 环境失败，请确认当前 Python 自带 venv 和 pip")
	}
	relative := "venv/bin/python"
	if runtime.GOOS == "windows" {
		relative = "venv/Scripts/python.exe"
	}
	interpreter := filepath.Join(directory, filepath.FromSlash(relative))
	if err := sdkCommand(ctx, directory, environment, interpreter, "-I", "-m", "pip", "--isolated",
		"--disable-pip-version-check", "install", "--no-input", "--no-cache-dir", "--only-binary=:all:",
		"--index-url", "https://pypi.org/simple", sdkPackage+"=="+version); err != nil {
		return errors.New("安装 Antigravity SDK 失败，请确认当前平台有兼容的 PyPI 安装包")
	}
	if err := sdkCommand(ctx, directory, environment, interpreter, "-I", "-c",
		"import sys; from importlib.metadata import version; from google import antigravity; raise SystemExit(version('google-antigravity') != sys.argv[1])", version); err != nil {
		return errors.New("未能验证已安装的 Antigravity SDK")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// venv 包含绝对路径，在版本目录内原位构建，只原子替换公开的激活指针。
	if err := publishRelease(base, installedRelease{Version: version, Directory: filepath.Base(directory), Entry: relative}); err != nil {
		return err
	}
	published = true
	return nil
}

// sdkInstallEnvironment 使用固定 Python/PyPI 配置，过程不传入用户的模型密钥或 Python 注入参数。
func sdkInstallEnvironment(directory string) []string {
	return []string{
		"HOME=" + directory, "USERPROFILE=" + directory, "APPDATA=" + directory,
		"LOCALAPPDATA=" + directory, "XDG_CONFIG_HOME=" + directory, "XDG_CACHE_HOME=" + directory,
		"SystemRoot=" + os.Getenv("SystemRoot"), "PATH=" + os.Getenv("PATH"), "PIP_CONFIG_FILE=" + os.DevNull,
	}
}

// installedPython 选择本机已安装且通过版本探测的原生 Python。
func installedPython(ctx context.Context, directory string, env []string) (string, error) {
	for _, command := range []string{"python3", "python3.14", "python3.13", "python3.12", "python3.11", "python3.10", "python"} {
		file, err := localprogram.Find(command)
		if err != nil || (runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(file), ".exe")) {
			continue
		}
		probe, cancel := context.WithTimeout(ctx, 4*time.Second)
		err = sdkCommand(probe, directory, env, file, "-I", "-c", "import sys; raise SystemExit(sys.version_info < (3, 10))")
		cancel()
		if err == nil {
			return file, nil
		}
	}
	return "", errors.New("安装 Antigravity SDK 需要 Python 3.10 或以上版本")
}

// sdkCommand 执行固定安装／验证动作，复用原生进程组和有界输出。
func sdkCommand(ctx context.Context, directory string, environment []string, file string, args ...string) error {
	command := exec.Command(file, args...)
	command.Dir, command.Env = directory, environment
	_, err := adapter.RunLocalProbe(ctx, command)
	return err
}
