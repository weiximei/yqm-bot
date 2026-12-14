// Package gittool 提供公共设置和任务工作区共用的本机 Git 检测及安装。
package gittool

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

// Availability 表示本机服务实际探测到的 Git 状态。
type Availability string

const (
	// Available 表示本机 Git 可以运行并报告版本。
	Available Availability = "available"
	// Missing 表示未找到已准备好的 Git。
	Missing Availability = "missing"
	// CheckFailed 表示探测超时、无法运行或版本无法识别。
	CheckFailed Availability = "check-failed"
)

// RepositoryState 表示已登记目录的 Git 工作区准备情况。
type RepositoryState string

const (
	// RepositoryReady 表示仓库有基准提交且支持 worktree 查询。
	RepositoryReady RepositoryState = "ready"
	// DirectoryUnavailable 表示登记路径失效或指向变化。
	DirectoryUnavailable RepositoryState = "directory-unavailable"
	// NotRepository 表示目录不在可工作的 Git 检出中。
	NotRepository RepositoryState = "not-repository"
	// NoCommit 表示检出缺少首个提交。
	NoCommit RepositoryState = "no-commit"
	// RepositoryCheckFailed 表示 Git 无法验证该仓库或查询其 worktree。
	RepositoryCheckFailed RepositoryState = "check-failed"
)

// View 是供设置和任务入口共用的只读诊断。
type View struct {
	// Status 是本机 Git 检测结果。
	Status Availability `json:"status"`
	// Path 是实际用于执行探测的程序路径，未找到时省略。
	Path string `json:"path,omitempty"`
	// Version 是 Git 报告的版本，未验证时省略。
	Version string `json:"version,omitempty"`
	// Repository 是当前所选项目的状态，未选项目或 Git 不可用时省略。
	Repository RepositoryState `json:"repository,omitempty"`
	// LinkedWorktree 表示登记目录位于独立 worktree 且检出本地分支。
	LinkedWorktree bool `json:"linkedWorktree,omitempty"`
	// CanInstall 表示当前平台存在可由工作台发起的安装入口。
	CanInstall bool `json:"canInstall"`
	// Installation 是当前服务最近一次安装快照。
	Installation *Installation `json:"installation,omitempty"`
}

// checkTimeout 限制一次 Git 与仓库探测。
const checkTimeout = 4 * time.Second

// Service 复用本机探测逻辑，并在每个 Go Server 内协调一个安装任务。
type Service struct {
	// life 关联 Go 服务周期，浏览器断开只取消当前读取。
	life context.Context
	// cancel 在服务退出时取消仍在运行的探测和安装。
	cancel context.CancelFunc
	// probes 限制并行 Git 诊断进程数。
	probes chan struct{}
	// merges 防止工作台同时更新 Git 检出目录。
	merges chan struct{}
	// mu 保护安装登记及关闭后的禁止提交。
	mu sync.Mutex
	// last 保存最近一次已登记安装的状态。
	last *Installation
	// done 在安装后台工作结束时关闭，未提交时为空。
	done chan struct{}
}

// New 创建绑定到本机服务生命周期的 Git 检测与安装服务。
//
//	git := gittool.New(ctx)
//	defer git.Close()
//	view := git.Check(ctx, "")
func New(ctx context.Context) *Service {
	life, cancel := context.WithCancel(ctx)
	return &Service{life: life, cancel: cancel, probes: make(chan struct{}, 4), merges: make(chan struct{}, 1)}
}

// Close 停止接收安装请求并等待当前工作结算。
func (service *Service) Close() {
	service.mu.Lock()
	service.cancel()
	done := service.done
	service.mu.Unlock()
	if done != nil {
		<-done
	}
}

// Check 读取本机 Git 能力，directory 非空时附带已登记目录的只读检查。
// 调用方负责用工作空间身份解析 directory；空目录只检查 Git。
func (service *Service) Check(ctx context.Context, directory string) View {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	stop := context.AfterFunc(service.life, cancel)
	defer stop()

	view := View{Status: CheckFailed}
	select {
	case service.probes <- struct{}{}:
		defer func() { <-service.probes }()
		view = detect(ctx)
		if view.Status == Available && directory != "" {
			view.Repository = checkRepository(ctx, view.Path, directory)
			if view.Repository == RepositoryReady {
				current, err := readCheckout(ctx, view.Path, directory)
				view.LinkedWorktree = err == nil && current.common != current.gitDir
			}
		}
	case <-ctx.Done():
	}
	view.Installation = service.installation()
	return view
}

// detect 查找 Git 并验证版本；探测不打开 Apple 安装弹窗。
func detect(ctx context.Context) View {
	path, err := findGit(ctx)
	if ctx.Err() != nil {
		return View{Status: CheckFailed}
	}
	if errors.Is(err, exec.ErrNotFound) {
		_, installable := installer()
		return View{Status: Missing, CanInstall: installable}
	}
	if err != nil {
		return View{Status: CheckFailed}
	}
	result, err := run(ctx, path, "", "--version")
	version, ok := strings.CutPrefix(strings.TrimSpace(result), "git version ")
	if err != nil || !ok || version == "" || strings.ContainsAny(version, "\r\n") {
		return View{Status: CheckFailed, Path: path}
	}
	return View{Status: Available, Path: path, Version: version}
}

// findGit 复用本机程序搜索，并处理 Apple 占位程序及安装后未刷新的 Windows PATH。
func findGit(ctx context.Context) (string, error) {
	path, err := localprogram.Find("git")
	if err == nil && appleGitMissing(ctx, path) {
		for _, directory := range []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"} {
			if alternate, err := exec.LookPath(filepath.Join(directory, "git")); err == nil && !appleGitMissing(ctx, alternate) {
				return alternate, nil
			}
		}
		return "", exec.ErrNotFound
	}
	if runtime.GOOS != "windows" || !errors.Is(err, exec.ErrNotFound) {
		return path, err
	}
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")} {
		if !filepath.IsAbs(base) {
			continue
		}
		if path, err := exec.LookPath(filepath.Join(base, "Git", "cmd", "git.exe")); err == nil {
			return path, nil
		}
	}
	return "", err
}

// appleGitMissing 先检查 Apple 开发工具选择，避免系统 Git 占位程序触发安装。
func appleGitMissing(ctx context.Context, path string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if path != "/usr/bin/git" && (err != nil || resolved != "/usr/bin/git") {
		return false
	}
	directory, err := run(ctx, "/usr/bin/xcode-select", "", "-p")
	if err != nil || !filepath.IsAbs(strings.TrimSpace(directory)) {
		return true
	}
	info, err := os.Stat(strings.TrimSpace(directory))
	return err != nil || !info.IsDir()
}

// checkRepository 核验目录身份、基准提交及 worktree 子命令，保留项目文件原样。
func checkRepository(ctx context.Context, git, directory string) RepositoryState {
	actual, err := ai.WorkspacePath(directory)
	if err != nil || actual != directory {
		return DirectoryUnavailable
	}
	inside, err := run(ctx, git, actual, "rev-parse", "--is-inside-work-tree")
	if strings.Contains(inside, "not a git repository") || (err == nil && strings.TrimSpace(inside) != "true") {
		return NotRepository
	}
	if err != nil {
		return RepositoryCheckFailed
	}
	if _, err := run(ctx, git, actual, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return NoCommit
		}
		return RepositoryCheckFailed
	}
	if _, err := run(ctx, git, actual, "worktree", "list", "--porcelain", "-z"); err != nil {
		return RepositoryCheckFailed
	}
	return RepositoryReady
}

// run 执行服务固定的参数，限制输出并防止继承其他 Git 进程的目录覆盖。
func run(ctx context.Context, path, directory string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = directory
	cmd.WaitDelay = time.Second
	cmd.Env = append(cmd.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	if directory != "" {
		env := cmd.Env[:0]
		for _, variable := range cmd.Env {
			name, _, _ := strings.Cut(variable, "=")
			if strings.HasPrefix(strings.ToUpper(name), "GIT_") {
				continue
			}
			env = append(env, variable)
		}
		cmd.Env = append(env, "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	}
	var output localprogram.Output
	cmd.Stdout, cmd.Stderr = &output, &output
	err := cmd.Run()
	return output.String(), err
}
