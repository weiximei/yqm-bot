package desktopapp

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop/internal/menubar"
)

// sendDestination 仅向已核对的工作台页面发送原生入口目标，不刷新或打开外部链接。
func (app *desktop) sendDestination(ctx context.Context) {
	if app.destination.Kind == menubar.Workbench || app.window == nil || !app.pageReady || app.pageOrigin == "" {
		return
	}
	target, page, origin := app.destination, app.window.Page(), app.pageOrigin
	app.destination = menubar.Destination{}
	data, err := json.Marshal(target)
	if err != nil {
		log.Printf("编码桌面工作台目标: %v", err)
		return
	}
	go func() {
		wait, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, err := page.EvalContext(wait, fmt.Sprintf(`if (location.origin === %q) {
			window.yqmDesktopDestination = %s;
			dispatchEvent(new Event('yqm-desktop-destination'));
		}`, origin, data))
		if err != nil && ctx.Err() == nil {
			log.Printf("打开桌面工作台目标: %v", err)
		}
	}()
}

// readMenuTheme 异步读取 Web 已持久化并实际采用的主题 ID。主窗口关闭时保留最近有效值。
func (app *desktop) readMenuTheme(ctx context.Context) {
	if app.setMenuTheme == nil || app.readingMenuTheme || app.window == nil || !app.pageReady || app.pageOrigin == "" {
		return
	}
	window, origin := app.window, app.pageOrigin
	page := window.Page()
	app.readingMenuTheme = true
	go func() {
		wait, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		value, err := page.EvalContext(wait, fmt.Sprintf(`location.origin === %q ? document.documentElement.dataset.theme : null`, origin))
		mygo.RunOnMain(func() {
			app.readingMenuTheme = false
			if id, ok := value.(string); ok && err == nil && ctx.Err() == nil && app.window == window {
				app.setMenuTheme(id)
			}
		})
	}()
}
