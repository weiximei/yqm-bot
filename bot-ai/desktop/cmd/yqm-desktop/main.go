// Package main 启动 MyGo 桌面工作台。
package main

import "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop/internal/desktopapp"

// main 进入桌面壳，同时支持单文件和包两种 Go 启动入口。
func main() {
	desktopapp.Run()
}
