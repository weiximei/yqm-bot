package desktopapp

import (
	"context"
	"log"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop/internal/menubar"
)

// addPlatformTray 在 macOS 创建原生任务面板。创建失败时尝试保留旧托盘。
func (app *desktop) addPlatformTray(ctx context.Context, open func()) error {
	tray, setTheme, err := menubar.Start(ctx, app.service, func(target menubar.Destination) {
		app.destination = target
		open()
	}, func() { app.readMenuTheme(ctx) }, func() { app.stopAndQuit(ctx) })
	if err != nil {
		log.Printf("创建 macOS 菜单栏任务面板失败: %v", err)
		return app.addLegacyTray(ctx, open)
	}
	app.tray, app.setMenuTheme = tray, setTheme
	return nil
}
