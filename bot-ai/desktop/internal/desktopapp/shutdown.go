package desktopapp

import (
	"context"
	"log"
	"time"

	"github.com/egoist/mygo"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop/internal/localservice"
)

// serviceStopLimit 为 HTTP、任务、原生终端和持久化的退出流程提供等待上限。
const serviceStopLimit = 30 * time.Second

// confirmStopAndQuit 在通用托盘上显示本机确认。取消保留窗口和后台服务。
func (app *desktop) confirmStopAndQuit(ctx context.Context) {
	if app.confirmingExit || app.stopping {
		return
	}
	app.confirmingExit = true
	parent := app.window
	go func() {
		result, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: parent, Type: mygo.MessageWarning,
			Message: "退出桌面和后台服务？", Detail: "进行中的任务会停止。",
			Buttons: []string{"取消", "退出桌面和后台服务"}, DestructiveButtons: []int{1},
		})
		mygo.RunOnMain(func() {
			app.confirmingExit = false
			if err != nil {
				log.Printf("显示退出确认: %v", err)
			} else if result.Button == 1 && ctx.Err() == nil {
				app.stopAndQuit(ctx)
			}
		})
	}()
}

// stopAndQuit 由主线程发起关闭。已有启动结束后请求后台服务停止，确认完成才退出桌面。
// 超时或校验失败时保留桌面并显示原因，用户可重试或选择仅退出桌面。
func (app *desktop) stopAndQuit(ctx context.Context) {
	if app.stopping {
		return
	}
	app.stopping = true
	if app.tray != nil {
		app.tray.SetToolTip(mygo.App.Name() + " · 正在关闭后台服务")
	}
	opened := app.opening
	go func() {
		if opened != nil {
			select {
			case <-opened:
			case <-ctx.Done():
				return
			}
		}
		wait, cancel := context.WithTimeout(ctx, serviceStopLimit)
		defer cancel()
		err := localservice.Stop(wait, app.service)
		if ctx.Err() != nil {
			return
		}
		mygo.RunOnMain(func() {
			app.stopping = false
			if err == nil {
				mygo.App.Quit()
				return
			}
			if app.tray != nil {
				app.tray.SetToolTip(mygo.App.Name())
			}
			log.Printf("关闭后台服务失败: %v", err)
			parent := app.window
			go func() {
				if _, dialogErr := mygo.Dialog.Message(mygo.MessageOptions{
					Parent: parent, Type: mygo.MessageError,
					Message: "后台服务未确认退出", Detail: err.Error(),
				}); dialogErr != nil {
					log.Printf("显示关闭服务错误: %v", dialogErr)
				}
			}()
		})
	}()
}
