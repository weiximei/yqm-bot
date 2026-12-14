package menubar

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// exitTitle 同时作为退出确认的标题和辅助技术名称。
const exitTitle = "退出桌面工作台？"

// exitDialog 使用 MyGo 的原生模态层，可直接指定 Yqmtoat 原图。
// 取消、Escape 和点击遮罩返回当前页签。两个确认按钮分别保留或关闭后台服务。
func (m *menu) exitDialog(open *ui.Signal[bool]) {
	themeColors := ui.NewMemo(func() palette {
		t := m.theme.Get()
		return colors(t.dark, t.preset)
	})
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(func() s.Color { return themeColors.Get().dialogScrim }))
		panel.Label(exitTitle).Style(
			s.Width(350), s.Height(206), s.Align(s.Center), s.Gap(9), s.Padding(15),
			s.Radius(12), s.BorderWidth(1),
			s.Background(func() s.Color { return themeColors.Get().surface }),
			s.BorderColor(func() s.Color { return themeColors.Get().border }),
		)
		// DialogBase 已将当前构建上下文定位在对话框内容中。
		ui.Dynamic(func() {
			p := themeColors.Get()
			ui.Image(m.assets.avatar).Style(s.Width(55), s.Height(55), s.NoShrink(true))
			ui.Text(exitTitle).Role(ui.RoleHeading).Style(
				s.FontSize(16), s.FixedLineHeight(22), s.FontWeight(s.Bold), s.TextColor(p.foreground),
			)
			ui.Text("仅退出桌面时，后台任务会继续运行。").Style(s.FontSize(11), s.FixedLineHeight(17), s.TextColor(p.muted))
			ui.Text("同时退出后台服务会停止进行中的任务。").Style(s.FontSize(11), s.FixedLineHeight(17), s.TextColor(p.muted))
			ui.Row().Style(s.Gap(7), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				exitButton("退出桌面", p.raised, p.foreground, p.border, p.primary, mygo.App.Quit)
				exitButton("退出桌面和后台服务", p.raised, p.foreground, p.border, p.primary, func() {
					open.Set(false)
					m.stopAndQuit()
				})
				exitButton("取消", p.primary, p.onPrimary, p.primary, p.info,
					func() { open.Set(false) }).AutoFocus()
			})
		})
	})
}

// exitButton 绘制退出确认中的原生按钮并提供键盘焦点轮廓。
func exitButton(label string, fill, text, border, focus s.Color, action func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(action).Style(
		s.Height(28), s.PaddingX(8), s.Radius(6), s.Background(fill),
		s.BorderWidth(1), s.BorderColor(border),
		s.FocusVisible(s.Shadow(s.BoxShadow{Spread: 2, Color: focus})),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FixedLineHeight(17), s.FontWeight(s.Medium), s.TextColor(text))
	})
}
