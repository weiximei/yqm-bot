package menubar

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TestPanelSelectionFirstSnapshot 校验首个有效快照补齐默认页签，后续刷新保留已选页签。
func TestPanelSelectionFirstSnapshot(t *testing.T) {
	p := &panelSelection{tab: ui.NewSignal(int(recentGroup)), awaitingSnapshot: true}
	p.acceptSnapshot(snapshot{state: unavailable})
	p.acceptSnapshot(snapshot{state: connected, tasks: []task{{State: waitingInput}}})
	if got := taskGroup(p.tab.Peek()); got != pendingGroup {
		t.Fatalf("首个有效快照的页签 = %v，期望待处理", got)
	}
	p.tab.Set(int(recentGroup))
	p.acceptSnapshot(snapshot{state: connected, tasks: []task{{State: waitingPermission}}})
	if got := taskGroup(p.tab.Peek()); got != recentGroup {
		t.Fatalf("刷新改变了手动选中的页签: %v", got)
	}
}

// TestPanelKeyboardTabsAndCancel 防止页签焦点和退出确认动作在原生布局中失效。
func TestPanelKeyboardTabsAndCancel(t *testing.T) {
	name := mygo.App.Name()
	mygo.App.SetName("测试应用名称")
	t.Cleanup(func() { mygo.App.SetName(name) })
	art, err := loadAssets()
	if err != nil {
		t.Fatal(err)
	}
	rows := []task{
		{State: waitingPermission, Title: "待确认的任务", Key: "waiting"},
		{State: running, Title: "运行中的任务", Key: "running"},
	}
	stopping := false
	m := &menu{
		assets: art, theme: ui.NewSignal(themeState{dark: true, preset: violet}),
		snapshot:    ui.NewSignalFunc(snapshot{state: connected, tasks: rows}, func(_, _ snapshot) bool { return false }),
		stopAndQuit: func() { stopping = true },
	}
	p := &panelSelection{tab: ui.NewSignal(int(defaultGroup(rows))), confirmExit: ui.NewSignal(false), awaitingSnapshot: true}
	view := ui.NewTester(func() { m.view(p) }, panelWidth, panelHeight)
	t.Cleanup(view.Close)
	if _, ok := view.Find(mygo.App.Name()); !ok {
		t.Fatal("面板标题未显示 MyGo 应用名称")
	}
	if err := view.Focus("待处理  1"); err != nil {
		t.Fatal(err)
	}
	view.Key(0, ui.KeyRight)
	if taskGroup(p.tab.Peek()) != runningGroup {
		t.Fatalf("按右方向键后的页签 = %v", p.tab.Peek())
	}
	p.acceptSnapshot(snapshot{state: connected, tasks: rows})
	if taskGroup(p.tab.Peek()) != runningGroup {
		t.Fatal("首个快照覆盖了键盘选中的页签")
	}
	if _, ok := view.Find("运行中的任务，运行中"); !ok {
		t.Fatal("运行中页签没有显示其任务")
	}
	if err := view.Click("退出"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{exitTitle, "退出桌面", "退出桌面和后台服务", "取消"} {
		box, ok := view.Find(label)
		if !ok || box.X < 0 || box.X+box.W > panelWidth || box.Y < 0 || box.Y+box.H > panelHeight {
			t.Fatalf("退出确认未在面板内显示 %q，位置 %v", label, box)
		}
	}
	view.Key(0, ui.KeyEscape)
	if p.confirmExit.Peek() || taskGroup(p.tab.Peek()) != runningGroup || stopping {
		t.Fatal("取消确认后未返回原页签")
	}
	m.theme.Set(themeState{preset: blue})
	view.Advance(time.Second)
	if err := view.Click("退出"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("退出桌面和后台服务"); err != nil {
		t.Fatal(err)
	}
	if !stopping || p.confirmExit.Peek() {
		t.Fatal("确认后未请求关闭服务，或退出确认仍打开")
	}
}
