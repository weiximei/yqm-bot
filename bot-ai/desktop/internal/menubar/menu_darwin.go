package menubar

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop/internal/localservice"
)

const (
	// panelWidth 是菜单栏面板内容区的默认宽度，单位为逻辑点。
	panelWidth = 380
	// panelHeight 是菜单栏面板内容区的默认高度，单位为逻辑点。
	panelHeight = 440
)

// indicator 是原生状态图标的三种稳定显示状态，待处理优先于运行。
type indicator uint8

const (
	// indicatorIdle 绘制无角标的单色土拨鼠。
	indicatorIdle indicator = 0
	// indicatorRunning 带空心运行角标。
	indicatorRunning indicator = 1
	// indicatorPending 带实心待处理角标。
	indicatorPending indicator = 2
)

// connectionState 区分初始读取、有效连接及读取失败。
type connectionState uint8

const (
	// connecting 尚未获得一次有效回复。
	connecting connectionState = 0
	// connected 当前摘要已通过服务身份及响应校验。
	connected connectionState = 1
	// unavailable 暂时读不到状态。
	unavailable connectionState = 2
	// incompatible 表示服务存在但没有任务摘要接口。
	incompatible connectionState = 3
)

// snapshot 是一轮完整读取结果，失败时不会沿用之前的任务角标。
type snapshot struct {
	state connectionState
	tasks []task
}

// menu 把系统状态项、一个原生面板和单个可取消读取循环组合在一起。
// 除 visible 以外，所有成员在 MyGo 主线程上访问。
type menu struct {
	tray      *mygo.Tray
	panel     *mygo.Window
	selection *panelSelection
	assets    assets
	snapshot  *ui.Signal[snapshot]
	theme     *ui.Signal[themeState]
	wake      chan struct{}
	visible   atomic.Bool
	navigate  func(Destination)
	readTheme func()
	// stopAndQuit 请求 Desktop 停止后台服务并在完成后退出。
	stopAndQuit func()
}

// panelSelection 的选中页签和退出确认只在本次展开期间有效。
type panelSelection struct {
	// tab 保存 MyGo TabsBase 使用的 taskGroup 索引。
	tab *ui.Signal[int]
	// confirmExit 在本次展开内控制有品牌头像的退出确认。
	confirmExit *ui.Signal[bool]
	// awaitingSnapshot 允许首个成功刷新校准默认页签，用户主动切换后停止校准。
	awaitingSnapshot bool
}

// acceptSnapshot 只在自动选择阶段接受一次有效快照。后续刷新只更新内容与计数。
func (p *panelSelection) acceptSnapshot(feed snapshot) {
	if p != nil && p.awaitingSnapshot && feed.state == connected {
		p.tab.Set(int(defaultGroup(feed.tasks)))
		p.awaitingSnapshot = false
	}
}

// Start 在 MyGo 就绪后创建 macOS 状态项，ctx 随桌面壳退出取消读取。
// navigate 只会被传入已核验的工作台定位信息。readTheme 调用方异步同步 Web 已保存主题 ID。
// stopAndQuit 在用户确认后由主线程调用。服务关闭和错误处理交给 Desktop。
//
//	tray, setTheme, err := menubar.Start(ctx, options, navigate, readTheme, stopAndQuit)
//	// 按同源工作台读到的主题更新，必须在 MyGo 主线程调用 setTheme。
//	setTheme("blue")
func Start(ctx context.Context, options localservice.Options, navigate func(Destination), readTheme, stopAndQuit func()) (*mygo.Tray, func(string), error) {
	art, err := loadAssets()
	if err != nil {
		return nil, nil, err
	}
	icon, err := art.trayImage(indicatorIdle, false)
	if err != nil {
		return nil, nil, err
	}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID: "yqm-bot-workbench", Icon: icon, IconIsTemplate: true, ToolTip: mygo.App.Name(),
	})
	if err != nil {
		return nil, nil, err
	}
	m := &menu{
		tray: tray, assets: art, wake: make(chan struct{}, 1), navigate: navigate, readTheme: readTheme, stopAndQuit: stopAndQuit,
		snapshot: ui.NewSignalFunc(snapshot{}, func(a, b snapshot) bool {
			return a.state == b.state && slices.Equal(a.tasks, b.tasks)
		}),
		theme: ui.NewSignal(themeState{dark: mygo.Theme.IsDark(), preset: violet}),
	}
	tray.OnClick(m.toggle)
	tray.OnAppearanceChange(m.updateIcon)
	stopTheme := mygo.Theme.OnUpdated(func() {
		current := m.theme.Peek()
		current.dark = mygo.Theme.IsDark()
		m.theme.Set(current)
	})
	mygo.App.OnQuit(stopTheme)
	go m.poll(ctx, options)
	return tray, m.setTheme, nil
}

// setTheme 使用 Web 偏好已有 ID，忽略未初始化或未知值。
func (m *menu) setTheme(value string) {
	id := preset(value)
	switch id {
	case violet, blue, green, amber:
	default:
		return
	}
	current := m.theme.Peek()
	current.preset = id
	m.theme.Set(current)
}

// signalRefresh 合并重开和手动刷新，不产生并行读取。
func (m *menu) signalRefresh() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// poll 开面板时每 3 秒刷新，收起后每 10 秒刷新图标，退出后立即取消 I/O。
func (m *menu) poll(ctx context.Context, options localservice.Options) {
	for ctx.Err() == nil {
		request, cancel := context.WithTimeout(ctx, 3*time.Second)
		rows, err := readTasks(request, options)
		cancel()
		current := snapshot{state: connected, tasks: rows}
		if errors.Is(err, errFeedUnsupported) {
			current = snapshot{state: incompatible}
		} else if err != nil {
			current = snapshot{state: unavailable}
		}
		if ctx.Err() != nil {
			return
		}
		mygo.RunOnMain(func() {
			if ctx.Err() != nil {
				return
			}
			changed := m.snapshot.Peek().state != current.state || badgeState(m.snapshot.Peek().tasks) != badgeState(current.tasks)
			m.snapshot.Set(current)
			m.selection.acceptSnapshot(current)
			if changed {
				m.updateIcon()
			}
		})
		interval := 10 * time.Second
		if m.visible.Load() {
			interval = 3 * time.Second
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
		case <-m.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// badgeState 从真实任务计算图标状态，失败或空列表使用基础图标。
func badgeState(rows []task) indicator {
	switch defaultGroup(rows) {
	case pendingGroup:
		return indicatorPending
	case runningGroup:
		return indicatorRunning
	default:
		return indicatorIdle
	}
}

// updateIcon 将状态应用到系统入口，系统处理模板图标的反色。
func (m *menu) updateIcon() {
	feed := m.snapshot.Peek()
	state := badgeState(feed.tasks)
	label := mygo.App.Name()
	switch state {
	case indicatorPending:
		label += " · 有待处理任务"
	case indicatorRunning:
		label += " · 正在运行"
	default:
		if feed.state == unavailable || feed.state == incompatible {
			label += " · 任务状态暂不可用"
		}
	}
	m.tray.SetToolTip(label)
	png, err := m.assets.trayImage(state, m.tray.Dark())
	if err == nil {
		err = m.tray.SetIcon(png, state == indicatorIdle)
	}
	if err != nil {
		log.Printf("更新 macOS 菜单栏图标: %v", err)
	}
}

// toggle 锚定系统状态项。再次点击、点外处或 Escape 交由 MyGo/AppKit 收起。
func (m *menu) toggle() {
	if m.panel != nil {
		m.panel.Close()
		return
	}
	m.readTheme()
	m.visible.Store(true)
	selection := &panelSelection{
		tab:              ui.NewSignal(int(defaultGroup(m.snapshot.Peek().tasks))),
		confirmExit:      ui.NewSignal(false),
		awaitingSnapshot: true,
	}
	m.selection = selection
	m.signalRefresh()
	panel := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray: m.tray, Width: panelWidth, Height: panelHeight, Placement: mygo.PlacementBottom,
		Popover: true, Focusable: true, Shadow: true, CornerRadius: 12,
		Content: ui.View(func() { m.view(selection) }),
	})
	m.panel = panel
	panel.OnClosed(func() {
		if m.panel == panel {
			m.panel = nil
			m.selection = nil
			m.visible.Store(false)
		}
	})
}

// open 先收起面板，再把目标交给现有工作台窗口生命周期。
func (m *menu) open(target Destination) {
	if m.panel != nil {
		m.panel.Close()
	}
	m.navigate(target)
}
