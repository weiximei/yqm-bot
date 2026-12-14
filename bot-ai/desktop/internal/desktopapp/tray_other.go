//go:build !darwin

package desktopapp

import "context"

// addPlatformTray 继续使用 Windows、Linux 已有的系统托盘菜单。
func (app *desktop) addPlatformTray(ctx context.Context, open func()) error {
	return app.addLegacyTray(ctx, open)
}
