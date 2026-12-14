package desktopapp

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop/internal/localservice"
)

// updatePhase 是桌面软件更新对 Vue 公开的稳定状态。
type updatePhase string

const (
	// updateIdle 是还未检查的初始状态。
	updateIdle updatePhase = "idle"
	// updateChecking 正在检查发布清单。
	updateChecking updatePhase = "checking"
	// updateCurrent 表示当前版本已经是最新版。
	updateCurrent updatePhase = "current"
	// updateAvailable 表示已发现可安装版本。
	updateAvailable updatePhase = "available"
	// updateConfirming 等待原生确认框的选择。
	updateConfirming updatePhase = "confirming"
	// updateStopping 正在关闭旧版后台服务。
	updateStopping updatePhase = "stopping"
	// updateInstalling 正在下载、验签或安装。
	updateInstalling updatePhase = "installing"
	// updateRestarting 表示安装完成，等待应用重启。
	updateRestarting updatePhase = "restarting"
	// updateFailed 表示上次操作失败，用户可以重新检查。
	updateFailed updatePhase = "failed"
	// updateUnavailable 表示当前构建或安装目录不支持应用内更新。
	updateUnavailable updatePhase = "unavailable"
)

// updateState 是 IPC 只读快照，所有字段只在对应状态下使用。
type updateState struct {
	// Phase 是当前更新阶段。
	Phase updatePhase `json:"phase"`
	// Version 是可安装的新版本，未发现时为空。
	Version string `json:"version,omitempty"`
	// Notes 是发行方提供的 Markdown，允许为空。
	Notes string `json:"notes,omitempty"`
	// Date 为 RFC3339 发布日期，缺失时为空。
	Date string `json:"date,omitempty"`
	// Percent 是完整包已下载百分比，取值 0–100。
	Percent int `json:"percent"`
	// Message 为失败或升级完成的用户提示，平时为空。
	Message string `json:"message,omitempty"`
}

// desktopUpdates 把 MyGo 下载验签与工作台生命周期协调暴露为三个固定的同源方法。
//
//	mygo.BindAs("DesktopUpdates", updates)
type desktopUpdates struct {
	// app 用于协调本机服务和窗口，只在 MyGo 主线程读写窗口状态。
	app *desktop
	// ctx 随桌面退出释放，已确认安装由桌面持有。
	ctx context.Context
	// page 允许 IPC 调用的主工作台页，窗口销毁后清空。
	page atomic.Pointer[mygo.Page]
	// mutex 同步状态快照、候选更新和进度。
	mutex sync.Mutex
	// state 是当前可供页面读取的快照。
	state updateState
	// candidate 是本次从 MyGo 取得的候选，归档签名在安装时校验。
	candidate *mygo.Update
}

// authorize 只允许已登记主窗口的页面调用，MyGo 同时执行可信原点校验。
func (u *desktopUpdates) authorize(ctx context.Context) error {
	page := mygo.CallerPage(ctx)
	if page == nil || page != u.page.Load() {
		return errors.New("软件更新只对当前桌面工作台开放")
	}
	return nil
}

// Status 返回更新快照。非工作台页面调用时返回错误。
func (u *desktopUpdates) Status(ctx context.Context) (updateState, error) {
	if err := u.authorize(ctx); err != nil {
		return updateState{}, err
	}
	u.mutex.Lock()
	defer u.mutex.Unlock()
	return u.state, nil
}

// Check 异步读取 MyGo 清单。忙碌时返回现有快照，页面取消时释放本次检查。
func (u *desktopUpdates) Check(ctx context.Context) (updateState, error) {
	if err := u.authorize(ctx); err != nil {
		return updateState{}, err
	}
	u.mutex.Lock()
	switch u.state.Phase {
	case updateChecking, updateConfirming, updateStopping, updateInstalling, updateRestarting:
		state := u.state
		u.mutex.Unlock()
		return state, nil
	}
	u.state = updateState{Phase: updateChecking}
	u.candidate = nil
	u.mutex.Unlock()
	check, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	candidate, err := mygo.Updater.Check(check)
	u.mutex.Lock()
	defer u.mutex.Unlock()
	switch {
	case ctx.Err() != nil:
		u.state = updateState{Phase: updateIdle}
	case errors.Is(err, mygo.ErrUpdatesDisabled):
		u.state = updateState{Phase: updateUnavailable}
	case err != nil:
		log.Printf("检查桌面更新失败: %v", err)
		u.state = updateState{Phase: updateFailed, Message: "检查更新失败，请检查网络后重试。"}
	case candidate == nil:
		u.state = updateState{Phase: updateCurrent}
	default:
		u.candidate = candidate
		u.state = updateState{Phase: updateAvailable, Version: candidate.Version, Notes: candidate.Notes}
		if !candidate.Date.IsZero() {
			u.state.Date = candidate.Date.Format(time.RFC3339)
		}
	}
	return u.state, nil
}

// Install 要求原生确认，并只对当前候选版本启动一次安装。确认后由桌面持有任务。
func (u *desktopUpdates) Install(ctx context.Context, version string) (updateState, error) {
	if err := u.authorize(ctx); err != nil {
		return updateState{}, err
	}
	u.mutex.Lock()
	candidate := u.candidate
	if u.state.Phase != updateAvailable || candidate == nil || version != candidate.Version {
		u.mutex.Unlock()
		return updateState{}, errors.New("请重新检查可安装的版本")
	}
	u.state.Phase = updateConfirming
	u.mutex.Unlock()
	result, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: mygo.CallerWindow(ctx), Type: mygo.MessageWarning,
		Message: "安装更新并重启？", Detail: "正在运行的任务会结束，请先保存工作。",
		Buttons: []string{"稍后", "安装并重启"}, DefaultButton: 0, CancelButton: 0,
	})
	if err != nil || result.Button != 1 || ctx.Err() != nil {
		u.mutex.Lock()
		defer u.mutex.Unlock()
		u.state.Phase = updateAvailable
		return u.state, err
	}
	var accepted bool
	var opening <-chan struct{}
	mygo.RunOnMain(func() {
		if !u.app.stopping && u.page.Load() == mygo.CallerPage(ctx) && ctx.Err() == nil {
			u.app.stopping = true
			opening, accepted = u.app.opening, true
		}
	})
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if !accepted {
		u.state.Phase = updateAvailable
		return u.state, errors.New("桌面正在退出，请稍后重试")
	}
	u.state.Phase = updateStopping
	go u.install(candidate, opening)
	return u.state, nil
}

// install 顺序停止旧服务、下载验签并重启。安装失败时重新打开工作台以连接恢复的服务。
func (u *desktopUpdates) install(candidate *mygo.Update, opening <-chan struct{}) {
	stop, cancel := context.WithTimeout(u.ctx, serviceStopLimit)
	defer cancel()
	if opening != nil {
		select {
		case <-opening:
		case <-stop.Done():
			u.fail(false, "等待工作台启动超时，请稍后重试。", stop.Err())
			return
		}
	}
	if err := localservice.Stop(stop, u.app.service); err != nil {
		u.fail(false, "后台服务未确认退出，请稍后重试。", err)
		return
	}
	u.mutex.Lock()
	u.state.Phase = updateInstalling
	u.mutex.Unlock()
	download, cancelDownload := context.WithTimeout(u.ctx, 20*time.Minute)
	defer cancelDownload()
	if err := candidate.Install(download, u.progress); err != nil {
		u.fail(true, "下载或安装更新失败，已尝试恢复工作台。", err)
		return
	}
	u.mutex.Lock()
	u.state.Phase = updateRestarting
	u.mutex.Unlock()
	mygo.RunOnMain(func() {
		u.app.stopping = false
		var args []string
		for _, arg := range os.Args[1:] {
			if !strings.HasPrefix(arg, "-updated-to=") {
				args = append(args, arg)
			}
		}
		mygo.App.Relaunch(append(args, "-updated-to="+candidate.Version)...)
	})
}

// progress 保存下载进度，安装线程更新，界面按需读取并显示百分比。
func (u *desktopUpdates) progress(downloaded, total int64) {
	if total > 0 {
		u.mutex.Lock()
		u.state.Percent = int(min(downloaded*100/total, 100))
		u.mutex.Unlock()
	}
}

// fail 保存可重试状态并释放关闭守卫。后台服务已停时重新建立连接。
func (u *desktopUpdates) fail(reopen bool, message string, err error) {
	log.Printf("桌面更新失败: %v", err)
	u.mutex.Lock()
	u.candidate = nil
	u.state = updateState{Phase: updateFailed, Message: message}
	u.mutex.Unlock()
	mygo.RunOnMain(func() {
		if reopen && u.app.window != nil {
			u.app.window.Destroy()
		}
		u.app.stopping = false
		if reopen {
			u.app.restoreUpdatePage = true
			u.app.open(u.ctx)
		}
	})
}

// reportRestart 核对新版本已启动，当前页面只在随包服务就绪后调用。
func (u *desktopUpdates) reportRestart(version string) {
	if version == "" {
		return
	}
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if version == mygo.App.Version() {
		u.state = updateState{Phase: updateIdle, Message: fmt.Sprintf("已更新至 %s。", version)}
	} else {
		u.state = updateState{Phase: updateFailed, Message: "更新后仍在运行旧版本，请重新检查更新。"}
	}
}
