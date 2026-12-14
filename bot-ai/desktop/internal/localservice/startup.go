package localservice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// executableCacheDirectory 是 Go 在编译缓存中存放可执行文件的 SHA-256 输出目录名。
var executableCacheDirectory = regexp.MustCompile(`^[0-9a-f]{64}-d$`)

const (
	// directoryInUseExitCode 识别同一数据目录的另一个 Go Server 已经启动的竞态。
	directoryInUseExitCode = 73
	// startupLimit 为数据库初始化和首次旧库导入留出时间。
	startupLimit = 135 * time.Second
)

// Options 指定应复用的数据目录和可选开发资源路径。
type Options struct {
	// DataDir 是业务数据根目录。调用者在此之前解析空值对应的用户默认目录。
	DataDir string
	// Port 是优先使用的本机端口，0 使用应用默认值并按数据目录发现实际地址。
	Port int
	// ServerBin 是显式的 Go Server 可执行文件。空时优先使用随附程序，源码模式可直接启动源码。
	ServerBin string
	// WebDir 是 Web 构建目录。空时优先使用随附资源，源码模式可使用同仓库的 web/dist。
	WebDir string
}

// Ensure 复用已就绪的兼容服务，或者启动随附的 Go Server 并等待真实健康检查。
// Desktop 退出时只取消等待，已启动的服务继续持有数据目录和运行中的任务。
//
//	target, err := localservice.Ensure(ctx, localservice.Options{DataDir: dataDir})
func Ensure(ctx context.Context, opts Options) (Workbench, error) {
	if opts.Port < 0 || opts.Port > 65535 {
		return Workbench{}, errors.New("服务端口必须在 0 到 65535 之间")
	}
	target, probeErr := Check(ctx, opts.Port, opts.DataDir)
	if probeErr == nil {
		return target, nil
	}
	if ctx.Err() != nil {
		return Workbench{}, ctx.Err()
	}
	finished, logPath, err := launch(opts)
	if err != nil {
		return Workbench{}, fmt.Errorf("无法启动 Go Server: %w（连接检查：%v）", err, probeErr)
	}
	wait, cancel := context.WithTimeout(ctx, startupLimit)
	defer cancel()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-wait.Done():
			if ctx.Err() != nil {
				return Workbench{}, ctx.Err()
			}
			return Workbench{}, fmt.Errorf("等待 Go Server 就绪超时，请查看 %s: %w", logPath, probeErr)
		case err := <-finished:
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != directoryInUseExitCode {
				// go run 包装器不会转交服务的原始退出码，先核对是否已有兼容实例接管目录。
				if target, checkErr := Check(wait, opts.Port, opts.DataDir); checkErr == nil {
					return target, nil
				}
				if err == nil {
					err = errors.New("服务在就绪前退出")
				}
				return Workbench{}, fmt.Errorf("Go Server 未就绪，请查看 %s: %w", logPath, err)
			}
			// 另一进程在初次检查与启动之间获得目录锁，等待它的健康接口。
			finished = nil
		case <-ticker.C:
			target, probeErr = Check(wait, opts.Port, opts.DataDir)
			if probeErr == nil {
				return target, nil
			}
		}
	}
}

// launch 用绝对路径和结构化参数启动独立进程。完成通道可以在 Desktop 退出后无人读取。
func launch(opts Options) (<-chan error, string, error) {
	webDir, err := resolveWebDir(opts.WebDir)
	// 源码热更新无需先生成 dist。如果已有构建产物，Go Server 仍可独立托管该版本。
	if err != nil && !(opts.WebDir == "" && sourceWorkspace() != "" && errors.Is(err, os.ErrNotExist)) {
		return nil, "", err
	}
	root, err := filepath.Abs(opts.DataDir)
	if err != nil {
		return nil, "", err
	}
	args := []string{"-data-dir", root}
	if webDir != "" {
		args = append(args, "-web-dir", webDir)
	}
	if opts.Port != 0 {
		args = append(args, "-port", strconv.Itoa(opts.Port))
	}
	server, err := serverCommand(opts.ServerBin, args)
	if err != nil {
		return nil, "", err
	}
	logs := filepath.Join(root, "logs")
	if err := os.MkdirAll(logs, 0o700); err != nil {
		return nil, "", fmt.Errorf("准备 Go Server 日志目录: %w", err)
	}
	logPath := filepath.Join(logs, "desktop-server.log")
	logFile, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, "", fmt.Errorf("打开 Go Server 日志: %w", err)
	}
	defer logFile.Close()
	server.Stdout, server.Stderr = logFile, logFile
	detach(server)
	if err := server.Start(); err != nil {
		return nil, "", err
	}
	finished := make(chan error, 1)
	go func() { finished <- server.Wait() }()
	return finished, logPath, nil
}

// serverCommand 优先使用显式或随附的程序。用 go run 启动桌面时可从同一份源码启动服务。
func serverCommand(override string, args []string) (*exec.Cmd, error) {
	name := "yqm-bot"
	goName := "go"
	if runtime.GOOS == "windows" {
		name += ".exe"
		goName += ".exe"
	}
	executable, err := resourcePath(override, name)
	if err != nil {
		return nil, err
	}
	err = requireRegular(executable)
	if err == nil {
		return exec.Command(executable, args...), nil
	}
	if override == "" && errors.Is(err, os.ErrNotExist) {
		if source := sourceWorkspace(); source != "" {
			goTool := filepath.Join(runtime.GOROOT(), "bin", goName)
			if err := requireRegular(goTool); err != nil {
				return nil, fmt.Errorf("查找 Go 工具链: %w", err)
			}
			goArgs := []string{"-C", filepath.Join(source, "server"), "run", "./cmd/yqm-bot"}
			return exec.Command(goTool, append(goArgs, args...)...), nil
		}
	}
	return nil, fmt.Errorf("查找随附的 Go Server: %w", err)
}

// resolveWebDir 校验用于静态托管的资源。源码模式可使用已有的 dist，发行包使用随附资源。
func resolveWebDir(override string) (string, error) {
	if override == "" {
		if source := sourceWorkspace(); source != "" {
			path := filepath.Join(source, "web", "dist")
			if err := requireRegular(filepath.Join(path, "index.html")); err != nil {
				return "", fmt.Errorf("查找源码构建的桌面 Web 页面（%s）: %w", path, err)
			}
			return path, nil
		}
	}
	path, err := resourcePath(override, "web")
	if err != nil {
		return "", err
	}
	if err := requireRegular(filepath.Join(path, "index.html")); err != nil {
		return "", fmt.Errorf("查找桌面 Web 构建产物: %w", err)
	}
	return path, nil
}

// sourceWorkspace 为源码启动的可执行文件定位编译时工作区。
func sourceWorkspace() string {
	executable, err := desktopExecutable()
	if err != nil {
		return ""
	}
	_, source, _, _ := runtime.Caller(0)
	return workspaceFor(executable, source)
}

// workspaceFor 识别 Go 临时产物、模块内调试程序和 MyGo 开发包，由绝对源码路径定位 bot-ai。
func workspaceFor(executable, source string) string {
	if !filepath.IsAbs(source) {
		return ""
	}
	bin := filepath.Dir(executable)
	build := filepath.Dir(bin)
	temporary := filepath.Base(bin) == "exe" && strings.HasPrefix(filepath.Base(filepath.Dir(build)), "go-build")
	name := filepath.Base(bin)
	cached := executableCacheDirectory.MatchString(name) && filepath.Base(build) == name[:2]
	desktop := filepath.Join(filepath.Dir(source), "..", "..")
	local := bin == desktop || bin == filepath.Join(desktop, "cmd", "yqm-desktop")
	dev, err := filepath.Rel(filepath.Join(desktop, ".mygo", "dev"), bin)
	mygoDev := err == nil && dev != ".." && !strings.HasPrefix(dev, ".."+string(filepath.Separator))
	if temporary || cached || local || mygoDev {
		return filepath.Dir(desktop)
	}
	return ""
}

// resourcePath 从明确传入的路径或可执行文件位置解析资源，避免从 PATH 搜索程序。
func resourcePath(override, name string) (string, error) {
	if override != "" {
		return filepath.Abs(override)
	}
	executable, err := desktopExecutable()
	if err != nil {
		return "", err
	}
	bin := filepath.Dir(executable)
	contents := filepath.Dir(bin)
	if runtime.GOOS == "darwin" && filepath.Base(bin) == "MacOS" && filepath.Base(contents) == "Contents" {
		// MyGo 将资源和随附程序放入 Resources，旧开发包也可能把服务放在 MacOS 中。
		bundle := filepath.Join(contents, "Resources", name)
		if name == "web" || !errors.Is(requireRegular(bundle), os.ErrNotExist) {
			return bundle, nil
		}
	}
	return filepath.Join(bin, name), nil
}

// desktopExecutable 返回桌面程序的实际位置，包括 go run 从缓存创建的符号链接。
func desktopExecutable() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("定位桌面程序: %w", err)
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return "", fmt.Errorf("解析桌面程序位置: %w", err)
	}
	return executable, nil
}

// requireRegular 拒绝缺失或类型不符的程序与前端入口。
func requireRegular(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s 不是普通文件", path)
	}
	return nil
}
