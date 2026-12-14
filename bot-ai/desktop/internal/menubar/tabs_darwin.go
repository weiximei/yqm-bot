package menubar

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// tabLabels 以 taskGroup 的顺序集中维护三个页签名称。
var tabLabels = [...]string{"待处理", "运行中", "最近结果"}

// tabs 使用 MyGo TabsBase 的选中语义和键盘导航。两个活动页签同时显示任务数量。
func (m *menu) tabs(selection *panelSelection) {
	themeColors := ui.NewMemo(func() palette {
		t := m.theme.Get()
		return colors(t.dark, t.preset)
	})
	counts := ui.NewMemo(func() [3]int { return groupCounts(m.snapshot.Get().tasks) })
	tabs := ui.TabsBase(selection.tab)
	tabs.List.Label("任务状态").OnChange(func() {
		selection.awaitingSnapshot = false
	}).Style(
		s.Height(34), s.Padding(3), s.Gap(4), s.Align(s.Center), s.Radius(7), s.BorderWidth(1),
		s.Background(func() s.Color { return themeColors.Get().raised }),
		s.BorderColor(func() s.Color { return themeColors.Get().border }),
	).Children(func() {
		for index, title := range tabLabels {
			group := taskGroup(index)
			label := func() string {
				if group == recentGroup {
					return title
				}
				return fmt.Sprintf("%s  %d", title, counts.Get()[group])
			}
			tabs.Tab().Label(label).Style(
				s.Width(0), s.MinWidth(0), s.Grow(1), s.Height(27), s.Justify(s.Center), s.Radius(5),
				s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0)),
				s.Dynamic(func() s.Attr {
					p := themeColors.Get()
					return s.Of(s.Hover(s.Background(p.hover)),
						s.Checked(s.Background(p.surface), s.BorderColor(p.border)),
						s.FocusVisible(s.Shadow(s.BoxShadow{Spread: 1, Color: p.primary})))
				}),
			).Children(func() {
				ui.Text(label).Style(s.FontSize(11), s.FixedLineHeight(16),
					s.FontWeight(func() s.Weight {
						if selection.tab.Get() == index {
							return s.Bold
						}
						return s.Medium
					}),
					s.TextColor(func() s.Color {
						p := themeColors.Get()
						if selection.tab.Get() == index {
							return p.foreground
						}
						return p.muted
					}),
				)
			})
		}
	})
}

// taskPanel 保留独立滚动容器。刷新期间按稳定键保留仍存在的任务行及其焦点。
func (m *menu) taskPanel(group taskGroup) {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.PaddingRight(2)).Label(tabLabels[group]).Children(func() {
		ui.Dynamic(func() {
			t := m.theme.Get()
			p := colors(t.dark, t.preset)
			ui.DynamicOn(func() connectionState { return m.snapshot.Get().state }, func(state connectionState) {
				if state != connected {
					m.connectionInfo(p, state)
					return
				}
				m.taskRows(p, group)
			})
		})
	})
}

// taskRows 只过滤当前页签。服务给出的完成时间顺序随原列表保留。
func (m *menu) taskRows(p palette, group taskGroup) {
	rows := ui.NewMemoFunc(func() []task {
		var rows []task
		for _, row := range m.snapshot.Get().tasks {
			if groupOf(row.State) == group {
				rows = append(rows, row)
			}
		}
		return rows
	}, slices.Equal)
	ui.DynamicOn(func() bool { return len(rows.Get()) > 0 }, func(hasRows bool) {
		if !hasRows {
			m.emptyGroup(p, group)
			return
		}
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.ForStore(rows, func(row task) string { return string(row.Source) + ":" + row.Key },
				func(row *ui.Store[task]) { m.row(p, row) })
			if group == pendingGroup {
				ui.Row().Style(s.Align(s.Center), s.Height(27), s.PaddingX(7), s.Gap(5)).Children(func() {
					ui.Icon(m.assets.message).Style(s.Width(12), s.Height(12), s.TextColor(p.foreground))
					ui.Text("打开任务，在原会话中确认或补充输入。").Style(s.FontSize(11), s.TextColor(p.muted))
				})
			}
		})
	})
}

// emptyGroup 给每个空页签一个清晰的反馈，仍可切换其他页签。
func (m *menu) emptyGroup(p palette, group taskGroup) {
	title, detail := "没有待处理事项", "可以切换查看运行中的任务或最近结果。"
	switch group {
	case runningGroup:
		title, detail = "没有运行中的任务", "新任务开始后会显示在这里。"
	case recentGroup:
		title, detail = "暂无最近结果", "任务结束后会显示在这里。"
	}
	ui.Column().Style(s.Padding(10), s.Gap(5), s.Radius(8),
		s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(m.assets.check).Style(s.Width(12), s.Height(12), s.TextColor(p.foreground))
			ui.Text(title).Role(ui.RoleStatus).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(p.foreground))
		})
		ui.Text(detail).Style(s.FontSize(10), s.TextColor(p.muted))
	})
}

// connectionInfo 区分初次读取、旧服务与暂时读取失败。
func (m *menu) connectionInfo(p palette, state connectionState) {
	message := "正在读取任务状态…"
	switch state {
	case unavailable:
		message = "暂时无法读取任务。可重试，或打开工作台检查本地服务。"
	case incompatible:
		message = "当前本机服务版本暂不支持菜单栏任务，请更新本机服务。"
	}
	ui.Column().Style(s.Padding(10), s.Gap(6)).Children(func() {
		ui.Text(message).Role(ui.RoleStatus).Style(s.FontSize(11), s.TextColor(p.muted))
		if state == unavailable || state == incompatible {
			ui.Button("重试").OnClick(m.signalRefresh)
		}
	})
}
