package menubar

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// view 组合固定的原生头部、页签和页脚。只有当前选中任务列表可滚动。
func (m *menu) view(selection *panelSelection) {
	ui.Column().Style(s.Width(s.Percent(100)), s.Height(s.Percent(100)), s.Padding(12), s.Gap(7),
		s.Background(func() s.Color { t := m.theme.Get(); return colors(t.dark, t.preset).surface }),
	).Children(func() {
		ui.Dynamic(m.header)
		ui.Divider().Style(s.Background(func() s.Color { t := m.theme.Get(); return colors(t.dark, t.preset).border }))
		m.tabs(selection)
		ui.TabPanels(selection.tab,
			func() { m.taskPanel(pendingGroup) },
			func() { m.taskPanel(runningGroup) },
			func() { m.taskPanel(recentGroup) },
		)
		ui.Divider().Style(s.Background(func() s.Color { t := m.theme.Get(); return colors(t.dark, t.preset).border }))
		ui.Dynamic(func() { m.footer(selection) })
	})
	m.exitDialog(selection.confirmExit)
}

// header 展示 MyGo 的应用名称和真实连接状态，不依赖主窗口是否打开。
func (m *menu) header() {
	t := m.theme.Get()
	p := colors(t.dark, t.preset)
	state := m.snapshot.Get().state
	label, c := "本地服务已连接", p.success
	switch state {
	case connecting:
		label, c = "正在连接本地服务", p.muted
	case unavailable:
		label, c = "任务状态暂不可用", p.warning
	case incompatible:
		label, c = "本机服务待更新", p.warning
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(7), s.MinHeight(28)).Children(func() {
		ui.Row().Style(s.Width(28), s.Height(28), s.Radius(8), s.Background(p.brandBackdrop), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Image(m.assets.avatar).Style(s.Width(28), s.Height(28))
		})
		ui.Text(mygo.App.Name()).Style(s.TextColor(p.foreground), s.FontSize(14), s.FontWeight(s.Bold), s.Grow(1))
		ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(c))
		ui.Text(label).Role(ui.RoleStatus).Style(s.TextColor(p.muted), s.FontSize(10))
	})
}

// taskPresentation 投影显示文案和语义色。步骤总数为正时才显示进度。
func taskPresentation(row task, p palette) (label string, foreground, background s.Color) {
	switch row.State {
	case waitingPermission:
		return "待确认", p.warning, p.warningBg
	case waitingInput:
		return "待输入", p.warning, p.warningBg
	case queued:
		return "排队中", p.info, p.infoBg
	case running:
		if row.Steps > 0 {
			return fmt.Sprintf("%d / %d 步", min(row.Completed, row.Steps), row.Steps), p.info, p.infoBg
		}
		return "运行中", p.info, p.infoBg
	case done:
		return "已完成", p.success, p.successBg
	case failed:
		return "失败", p.danger, p.dangerBg
	default:
		return "已中断", p.muted, p.raised
	}
}

// taskDetail 使用来源身份补充上下文，最近结果附完成时间。
func taskDetail(row task) string {
	detail := row.Detail
	switch row.Source {
	case Agent:
		brand := "Agent"
		switch row.Brand {
		case brandCodex:
			brand = "Codex"
		case brandClaude:
			brand = "Claude Code"
		}
		if detail != "" {
			detail = brand + " · " + detail
		} else {
			detail = brand
		}
	case Bot:
		if detail == "" {
			detail = "Bot"
		}
	case Testing:
		if detail == "" {
			detail = "AI 测试"
		}
	}
	if (row.State == done || row.State == failed || row.State == stopped) && row.Updated > 0 {
		when := time.UnixMilli(row.Updated)
		minutes := int(time.Since(when) / time.Minute)
		switch {
		case minutes <= 0:
			detail += " · 刚刚"
		case minutes < 60:
			detail += fmt.Sprintf(" · %d 分钟前", minutes)
		default:
			detail += " · " + when.Format("01-02 15:04")
		}
	}
	return detail
}

// row 保留可键盘操作的外层按钮，进度刷新只更新内容。
func (m *menu) row(p palette, row *ui.Store[task]) {
	background := func() s.Color {
		current := row.Get()
		if current.State == waitingPermission || current.State == waitingInput {
			return p.warningBg
		}
		return p.raised
	}
	ui.ButtonBase().Label(func() string {
		current := row.Get()
		status, _, _ := taskPresentation(current, p)
		return taskTitle(current) + "，" + status
	}).OnClick(func() {
		current := row.Get()
		m.open(Destination{Kind: current.Source, ID: current.ID, Owner: current.Owner})
	}).Style(s.Height(41), s.Gap(7), s.Padding(5, 8), s.Align(s.Center), s.Justify(s.Start),
		s.Radius(8), s.BorderWidth(1), s.BorderColor(background), s.Background(background),
		s.Hover(s.Background(p.hover)), s.FocusVisible(s.BorderColor(p.primary)),
	).Children(func() {
		ui.Dynamic(func() { m.source(p, row.Get()) })
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(func() string { return taskTitle(row.Get()) }).Style(s.TextColor(p.foreground), s.FontSize(11), s.FontWeight(s.Bold), s.MaxLines(1), s.Ellipsis("…"))
			ui.Text(func() string { return taskDetail(row.Get()) }).Style(s.TextColor(p.muted), s.FontSize(9), s.MaxLines(1), s.Ellipsis("…"))
		})
		ui.Dynamic(func() { taskProgress(row.Get(), p) })
		ui.Icon(m.assets.chevron).Style(s.Width(14), s.Height(14), s.TextColor(p.muted))
	})
}

// taskTitle 为没有可靠标题的旧记录显示任务来源。
func taskTitle(row task) string {
	if row.Title != "" {
		return row.Title
	}
	return taskDetail(row)
}

// taskProgress 在独立的内容节点更新状态和实际步骤进度。
func taskProgress(row task, p palette) {
	status, accent, bg := taskPresentation(row, p)
	ui.Column().Style(s.Align(s.End), s.Gap(2), s.NoShrink(true)).Children(func() {
		ui.Text("• "+status).Style(s.TextColor(accent), s.Background(bg), s.Radius(4), s.FontSize(9), s.Padding(2, 4))
		if row.State == running && row.Steps > 0 {
			width := min(max(float32(row.Completed)*100/float32(row.Steps), 0), 100)
			ui.Box().Style(s.Width(45), s.Height(3), s.Background(p.border), s.Radius(2)).Children(func() {
				ui.Box().Style(s.Width(s.Percent(width)), s.Height(3), s.Background(accent), s.Radius(2))
			})
		}
	})
}

// source 为已知模型与助手绘制设计原素材，其他来源使用实际名称缩写。
func (m *menu) source(p palette, row task) {
	ui.Row().Style(s.Width(28), s.Height(28), s.Radius(6), s.NoShrink(true),
		s.Background(p.surface), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		switch row.Brand {
		case brandCodex:
			ui.Icon(m.assets.codex).Style(s.Width(20), s.Height(20), s.TextColor(p.foreground))
			return
		case brandClaude:
			ui.Image(m.assets.claude).Style(s.Width(20), s.Height(20))
			return
		case brandResearch:
			ui.Image(m.assets.research).Style(s.Width(23), s.Height(23))
			return
		}
		fallback := "A"
		switch row.Source {
		case Bot:
			fallback = "B"
		case Testing:
			fallback = "测"
		}
		if row.Detail != "" {
			r, _ := utf8.DecodeRuneInString(row.Detail)
			fallback = string(r)
		}
		ui.Text(fallback).Style(s.TextColor(p.primary), s.FontWeight(s.Bold), s.FontSize(12))
	})
}

// footer 提供主窗口、公共设置和退出方式选择。
func (m *menu) footer(selection *panelSelection) {
	t := m.theme.Get()
	p := colors(t.dark, t.preset)
	ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
		action(p, m.assets.workbench, "打开工作台", true, func() { m.open(Destination{Kind: Workbench}) })
		ui.Box().Style(s.Grow(1))
		action(p, m.assets.settings, "设置", false, func() { m.open(Destination{Kind: Settings}) })
		action(p, m.assets.exit, "退出", false, func() { selection.confirmExit.Set(true) })
	})
}

// action 绘制具有统一焦点态的原生页脚按钮。
func action(p palette, icon *ui.SVG, label string, primary bool, run func()) {
	fill, c := p.surface, p.muted
	if primary {
		fill, c = p.accent, p.primary
	}
	ui.ButtonBase().Label(label).OnClick(run).Style(s.Height(27), s.PaddingX(7), s.Gap(4), s.Radius(5),
		s.BorderWidth(1), s.BorderColor(fill), s.Background(fill),
		s.Hover(s.Background(p.hover)), s.FocusVisible(s.BorderColor(p.primary)),
	).Children(func() {
		ui.Icon(icon).Style(s.Width(13), s.Height(13), s.TextColor(c))
		ui.Text(label).Style(s.TextColor(c), s.FontSize(10), s.FontWeight(s.Medium))
	})
}
