package gittool

import (
	"context"
	"errors"
	"runtime"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

// InstallPhase 表示安装命令和复检已经达到的阶段。
type InstallPhase string

const (
	// Installing 表示正在运行平台安装入口。
	Installing InstallPhase = "installing"
	// WaitingForSystem 表示 Apple 安装入口已发起，正在等系统完成。
	WaitingForSystem InstallPhase = "waiting-system"
	// Installed 表示安装后的复检已发现可用 Git。
	Installed InstallPhase = "installed"
	// InstallFailed 表示命令失败、验证失败或超时，可重新检查。
	InstallFailed InstallPhase = "failed"
)

// Installation 是当前服务内最近一次安装的状态快照。
type Installation struct {
	// Phase 是当前真实进度。
	Phase InstallPhase `json:"phase"`
	// Message 是可公开的进度或失败说明。
	Message string `json:"message,omitempty"`
}

// ErrInstallUnavailable 表示 Git 已可用、检测失败或平台无法由工作台发起安装。
var ErrInstallUnavailable = errors.New("当前无法从工作台发起 Git 安装，请重新检查或查看安装指南")

// installTimeout 限制包管理器执行和等待系统确认的总时长。
const installTimeout = 15 * time.Minute

// installPollInterval 是安装后依次复检 Git 的间隔。
const installPollInterval = 2 * time.Second

// installStrategy 由平台决定固定程序与参数，以及命令退出后是否还需等待系统确认。
type installStrategy struct {
	// path 是已找到的平台安装入口。
	path string
	// args 是服务固定的参数。
	args []string
	// waitForSystem 表示安装命令返回后系统安装仍可能在进行。
	waitForSystem bool
}

// installer 选择平台安装策略。无对应系统入口时由用户按官方说明安装。
func installer() (installStrategy, bool) {
	switch runtime.GOOS {
	case "darwin":
		return installStrategy{path: "/usr/bin/xcode-select", args: []string{"--install"}, waitForSystem: true}, true
	case "windows":
		path, err := localprogram.Find("winget")
		if err == nil {
			return installStrategy{path: path, args: []string{"install", "--id", "Git.Git", "-e", "--source", "winget", "--no-upgrade", "--disable-interactivity"}}, true
		}
	}
	return installStrategy{}, false
}

// StartInstall 在明确操作后登记当前安装。重复请求复用活动任务。
// 浏览器断开不会终止已登记的任务，服务关闭时会取消等待。
func (service *Service) StartInstall(ctx context.Context) (Installation, error) {
	service.mu.Lock()
	before := service.last
	service.mu.Unlock()
	probe := service.Check(ctx, "")
	if err := ctx.Err(); err != nil {
		return Installation{}, err
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if err := service.life.Err(); err != nil {
		return Installation{}, err
	}
	// 探测期间其他窗口可能已提交并完成安装，仍应返回同一轮结果。
	if service.last != nil && (service.last != before || service.last.Phase == Installing || service.last.Phase == WaitingForSystem) {
		return *service.last, nil
	}
	strategy, supported := installer()
	if probe.Status != Missing || !supported {
		return Installation{}, ErrInstallUnavailable
	}
	operation := Installation{Phase: Installing}
	service.last = &operation
	service.done = make(chan struct{})
	go service.install(strategy, service.done)
	return operation, nil
}

// installation 返回独立快照，供浏览器切换页面和断线后读取。
func (service *Service) installation() *Installation {
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.last == nil {
		return nil
	}
	view := *service.last
	return &view
}

// setInstallation 以单个公开快照更新当前安装阶段。
func (service *Service) setInstallation(phase InstallPhase, message string) {
	service.mu.Lock()
	defer service.mu.Unlock()
	service.last = &Installation{Phase: phase, Message: message}
}

// install 执行选中的平台策略，只有 Git 复检通过才标记成功。
func (service *Service) install(strategy installStrategy, done chan struct{}) {
	defer close(done)
	ctx, cancel := context.WithTimeout(service.life, installTimeout)
	defer cancel()
	if _, err := run(ctx, strategy.path, "", strategy.args...); err != nil {
		if service.Check(ctx, "").Status == Available {
			service.setInstallation(Installed, "")
		} else {
			service.setInstallation(InstallFailed, "系统安装未确认完成，请查看安装指南或重新检查")
		}
		return
	}
	if strategy.waitForSystem {
		service.setInstallation(WaitingForSystem, "请在系统弹窗确认安装，完成后会自动复检")
	} else {
		var stopCheck context.CancelFunc
		ctx, stopCheck = context.WithTimeout(ctx, 12*time.Second)
		defer stopCheck()
	}
	ticker := time.NewTicker(installPollInterval)
	defer ticker.Stop()
	for {
		if service.Check(ctx, "").Status == Available {
			service.setInstallation(Installed, "")
			return
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			service.setInstallation(InstallFailed, "尚未检测到可用的 Git，安装完成后可以重新检查")
			return
		}
	}
}
