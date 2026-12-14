// Package desktopapp 装配 MyGo 桌面壳的窗口、平台托盘和本机服务连接。
package desktopapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"

	product "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/brand"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop/internal/brand"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop/internal/localservice"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop/internal/menubar"
)

// legacyInstanceName 是首包使用的单实例锁名称。应用改名时保留该值，已有窗口仍能收到重开请求。
const legacyInstanceName = "YQM Bot Desktop"

// desktop 在 MyGo 主线程持有最多一个窗口和一个就绪探测。
type desktop struct {
	// service 是发现或启动 Go Server 所需的本机配置。
	service localservice.Options
	// frontend 持有源码开发服务或为发行版资源提供页面的同源代理。
	frontend *localservice.Frontend
	// window 由 MyGo 持有，最后一个窗口关闭后清空。
	window *mygo.Window
	// opening 在准备服务和页面期间持有完成通道，关闭服务前先等待已有启动结束。
	opening <-chan struct{}
	// stopping 在停止后台服务期间拒绝重开窗口或发起另一个退出动作。
	stopping bool
	// confirmingExit 防止旧托盘菜单重复打开停止服务的确认框。
	confirmingExit bool
	// tray 在整个桌面壳生命周期内存在。
	tray *mygo.Tray
	// destination 保存正在打开窗口时收到的最近一次目标。
	destination menubar.Destination
	// pageOrigin 是当前工作台已核验的原点，启动错误窗口时留空。
	pageOrigin string
	// pageReady 表示当前同源 Web 工作台已完成初次加载。
	pageReady bool
	// setMenuTheme 在 macOS 读取到公共主题偏好后同步原生面板。
	setMenuTheme func(string)
	// readingMenuTheme 合并失焦、重开等重叠的主题读取。
	readingMenuTheme bool
	// updates 持有 Desktop 软件更新的 IPC 和安装状态。
	updates *desktopUpdates
	// updatedTo 是安装后重启预期的版本，只在首个工作台就绪时核对。
	updatedTo string
	// restoreUpdatePage 让失败后重连的新窗口直接显示更新结果。
	restoreUpdatePage bool
}

// Run 从命令入口加载运行参数并自动启动或复用独立 Go Server。
// MyGo 激活已有进程，正式安装版额外持有同一用户的独占锁。
//
//	desktopapp.Run()
func Run() {
	port := flag.Int("port", 0, "自动启动时的首选端口，并作为没有端口记录时的兼容提示")
	dataDir := flag.String("data-dir", "", "Go Server 的数据目录，默认 ~/.yqm-bot")
	serverBin := flag.String("server-bin", "", "随附 Go Server 可执行文件的开发覆盖路径")
	webDir := flag.String("web-dir", "", "随附 Web 构建目录的开发覆盖路径")
	updatedTo := flag.String("updated-to", "", "应用内更新重启后预期的版本")
	flag.Parse()
	if *dataDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatal(err)
		}
		*dataDir = filepath.Join(home, ".yqm-bot")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := &desktop{service: localservice.Options{DataDir: *dataDir, Port: *port, ServerBin: *serverBin, WebDir: *webDir}, updatedTo: *updatedTo}
	app.updates = &desktopUpdates{app: app, ctx: ctx, state: updateState{Phase: updateIdle}}
	mygo.BindAs("DesktopUpdates", app.updates)
	// MyGo 用应用名称生成单实例锁。沿用旧包的名称取锁，再设置用户可见的名称。
	mygo.App.SetName(legacyInstanceName)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	if mygo.App.IsPackaged() && !mygo.IsDev() {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatal(err)
		}
		lock, err := lockPackagedInstance(home)
		if errors.Is(err, errDesktopRunning) {
			return
		}
		if err != nil {
			log.Fatal(err)
		}
		defer lock.Close()
	}
	mygo.App.SetName(product.Name())
	if err := setProcessName(product.Name()); err != nil {
		log.Printf("设置进程显示名称失败: %v", err)
	}
	open := func() { app.open(ctx) }
	mygo.App.OnSecondInstance(func([]string, string) { mygo.App.WhenReady(open) })
	mygo.App.OnActivate(func(bool) { open() })
	mygo.App.WhenReady(func() {
		// 直接运行 Go 可执行文件时也设置原生应用图标。图标已嵌入，无需在主线程读文件。
		if err := mygo.App.Dock.SetIcon(brand.IconPNG()); err != nil {
			log.Printf("设置应用图标失败: %v", err)
		}
		if err := app.addPlatformTray(ctx, open); err != nil {
			log.Printf("创建托盘失败，关闭窗口时将退出桌面壳: %v", err)
		}
		open()
	})
	mygo.App.OnWindowAllClosed(func() {
		if app.tray == nil && !app.stopping {
			mygo.App.Quit()
		}
	})
	mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
		if app.stopping {
			event.PreventDefault()
		}
	})
	mygo.App.OnQuit(cancel)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// addLegacyTray 为使用系统菜单的平台提供重开窗口、保留服务退出和关闭服务退出。
func (app *desktop) addLegacyTray(ctx context.Context, open func()) error {
	icon := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for _, pixel := range []image.Rectangle{
		image.Rect(2, 4, 4, 6), image.Rect(4, 6, 6, 8), image.Rect(6, 8, 8, 10),
		image.Rect(4, 10, 6, 12), image.Rect(2, 12, 4, 14), image.Rect(9, 12, 14, 14),
	} {
		draw.Draw(icon, pixel, image.NewUniform(color.Black), image.Point{}, draw.Src)
	}
	var imageData bytes.Buffer
	if err := png.Encode(&imageData, icon); err != nil {
		return err
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "打开工作台", Click: func(*mygo.MenuItem, *mygo.Window) { open() }},
		{Label: "退出桌面（保留本机服务）", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		{Label: "退出桌面和后台服务…", Click: func(*mygo.MenuItem, *mygo.Window) { app.confirmStopAndQuit(ctx) }},
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID: "yqm-bot-workbench", Icon: imageData.Bytes(), IconIsTemplate: true, ToolTip: mygo.App.Name(), Menu: menu,
	})
	if err == nil {
		app.tray = tray
	}
	return err
}

// open 聚焦已有窗口，或异步准备服务和页面后创建窗口。等待期间托盘显示进度。
func (app *desktop) open(ctx context.Context) {
	if app.stopping {
		return
	}
	if app.window != nil {
		app.window.Restore()
		app.window.Focus()
		app.sendDestination(ctx)
		return
	}
	if app.opening != nil {
		return
	}
	opened := make(chan struct{})
	app.opening = opened
	if app.tray != nil && app.setMenuTheme == nil {
		app.tray.SetToolTip(mygo.App.Name() + " · 正在准备本机服务")
	}
	previous := app.frontend
	go func() {
		target, err := localservice.Ensure(ctx, app.service)
		var frontend *localservice.Frontend
		if err == nil {
			target, frontend, err = localservice.FrontendFor(ctx, target, previous, app.service.WebDir)
		}
		if err == nil && previous != nil && previous != frontend {
			_ = previous.Close()
		}
		mygo.RunOnMain(func() {
			app.opening = nil
			close(opened)
			if ctx.Err() == nil {
				if app.tray != nil && app.setMenuTheme == nil && !app.stopping {
					app.tray.SetToolTip(mygo.App.Name())
				}
				if err == nil {
					app.frontend = frontend
				}
				if !app.stopping {
					app.show(ctx, target, err)
				}
			}
		})
	}()
}

// show 在主线程新建窗口。同源工作台按系统可用区域最大化，连接失败时显示错误窗口。
func (app *desktop) show(ctx context.Context, target localservice.Workbench, connectionErr error) {
	name := mygo.App.Name()
	options := mygo.WindowOptions{Title: name, Width: 1260, Height: 820, MinWidth: 640, MinHeight: 480}
	if connectionErr == nil {
		options.Maximized = true
		// 让 WebView 延伸到顶部。MyGo 仍负责原生按钮、窗口缩放边缘与系统贴靠。
		options.TitleBarStyle = mygo.TitleBarHidden
		switch runtime.GOOS {
		case "darwin":
			// 关闭按钮左上角以窗口左上角为基准，单位为逻辑点。其它两灯由 AppKit 排列。
			options.TrafficLightPosition = &mygo.Point{X: 24, Y: 18}
		case "windows":
			// 原生标题按钮使用整个顶部工具栏高度，窗口生命周期内由 MyGo 统一持有。
			options.TitleBarHeight = 52
		}
		// JSON 字符串安全保留配置名称中的引号和 Unicode 字符。注入只用于同源页面显示与生命周期标记。
		encodedName, _ := json.Marshal(name)
		encodedVersion, _ := json.Marshal(mygo.App.Version())
		encodedAuthor, _ := json.Marshal(product.Author())
		options.Page.TrustedOrigins = []string{target.Origin}
		options.Page.PreloadScript = fmt.Sprintf(`if (window.location.origin === %q) Object.defineProperties(window, {
			yqmDesktopDataId: { value: %q },
			yqmDesktopAppName: { value: %s },
			yqmDesktopVersion: { value: %s },
			yqmDesktopAuthor: { value: %s },
			yqmDesktopInsetTrafficLights: { value: %t },
			yqmDesktopRightWindowControls: { value: %t }
		});`, target.Origin, target.DataID, encodedName, encodedVersion, encodedAuthor, options.TrafficLightPosition != nil, runtime.GOOS == "windows")
	}
	window := mygo.NewWindow(options)
	app.window = window
	window.OnClosed(func() {
		app.updates.page.Store(nil)
		app.window = nil
		app.pageOrigin = ""
		app.pageReady = false
	})
	page := window.Page()
	if connectionErr != nil {
		log.Printf("连接本地工作台失败: %v", connectionErr)
		page.LoadHTML(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="color-scheme" content="light dark"><title>`+
			html.EscapeString(name)+`</title><main style="font:16px system-ui;padding:24px"><h1>暂时无法打开工作台</h1><p>请关闭此窗口，再从应用图标重新打开工作台。</p></main></html>`, "")
		return
	}
	if runtime.GOOS == "windows" {
		// Windows 按钮叠在 Web 页上。页面主题独立于系统外观，用实际标题区底色选择图标明暗。
		page.OnThemeColorChanged(func(background color.NRGBA, ok bool) {
			theme := mygo.ThemeSystem
			if ok && background.A == 255 {
				theme = mygo.ThemeLight
				if 299*int(background.R)+587*int(background.G)+114*int(background.B) < 128_000 {
					theme = mygo.ThemeDark
				}
			}
			window.SetWindowButtonsTheme(theme)
		})
	}
	page.OnWillNavigate(func(event *mygo.NavigateEvent) {
		next, err := url.Parse(event.URL)
		if err != nil || next.User != nil || next.Scheme+"://"+next.Host != target.Origin {
			event.PreventDefault()
		}
	})
	app.pageOrigin = target.Origin
	app.updates.page.Store(page)
	window.OnBlur(func() { app.readMenuTheme(ctx) })
	page.OnDidFinishLoad(func() {
		app.pageReady = true
		app.updates.reportRestart(app.updatedTo)
		app.updatedTo = ""
		app.restoreUpdatePage = false
		app.readMenuTheme(ctx)
		app.sendDestination(ctx)
	})
	location := target.Origin + "/"
	if app.updatedTo != "" || app.restoreUpdatePage {
		location += "?workspace=settings&section=software-update"
	}
	if err := page.LoadURL(location); err != nil {
		log.Printf("打开工作台失败: %v", err)
	}
}
