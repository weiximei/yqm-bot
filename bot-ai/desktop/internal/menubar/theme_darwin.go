package menubar

import "github.com/egoist/mygo/style"

// preset 对应工作台外观设置存储的稳定主题色 ID。
type preset string

const (
	// violet 是 Figma 使用的鸢尾紫，也是读取失败时的默认值。
	violet preset = "violet"
	// blue 对应雾霭蓝。
	blue preset = "blue"
	// green 对应松石绿。
	green preset = "green"
	// amber 对应暖琥珀。
	amber preset = "amber"
)

// themeState 将跟随 macOS 系统的亮暗外观与工作台配色偏好分开。
type themeState struct {
	dark   bool
	preset preset
}

// palette 是 Figma 与 Web 共享语义在 MyGo 原生控件上的颜色适配。
type palette struct {
	surface, foreground, muted, raised, hover, border                      style.Color
	accent, primary                                                        style.Color
	success, successBg, warning, warningBg, info, infoBg, danger, dangerBg style.Color
	// brandBackdrop 是土拨鼠头像的森林绿／苔绿底座，与主题色预设独立。
	brandBackdrop style.Color
	// onPrimary 是实心主题色按钮的文本颜色。
	onPrimary style.Color
	// dialogScrim 用于退出确认期间弱化后方任务列表。
	dialogScrim style.Color
}

// colors 根据系统外观及已保存主题色选择语义颜色。业务阶段色不随品牌切换。
func colors(dark bool, theme preset) palette {
	h := style.Hex
	p := palette{
		surface: h("#ffffff"), foreground: h("#20232c"), muted: h("#606673"),
		raised: h("#eceef3"), hover: h("#e4e7ef"), border: h("#d7dbe5"),
		accent: h("#eee8fa"), primary: h("#7655b8"), success: h("#147a53"), successBg: h("#e6f5ed"),
		warning: h("#99610b"), warningBg: h("#fff3db"), info: h("#3068b2"), infoBg: h("#e8f0fe"),
		danger: h("#b44958"), dangerBg: h("#fbe9ed"), brandBackdrop: h("#d0d9bd"),
		onPrimary: h("#ffffff"), dialogScrim: style.RGBA(0, 0, 0, .26),
	}
	if dark {
		p = palette{
			surface: h("#1b1c1f"), foreground: h("#f3f3f5"), muted: h("#a5a6ae"),
			raised: h("#232429"), hover: h("#2b2d33"), border: h("#32343b"),
			accent: h("#30273e"), primary: h("#c4adf5"), success: h("#8cd9b0"), successBg: h("#20332b"),
			warning: h("#f2c47d"), warningBg: h("#362e22"), info: h("#91bdf2"), infoBg: h("#233041"),
			danger: h("#f2a1a8"), dangerBg: h("#3a252b"), brandBackdrop: h("#31412f"),
			onPrimary: h("#231a36"), dialogScrim: style.RGBA(0, 0, 0, .42),
		}
	}
	switch theme {
	case blue:
		p.primary, p.accent = h("#2853be"), p.infoBg
		if dark {
			p.primary, p.onPrimary = h("#8eb9ff"), h("#17243b")
		}
	case green:
		p.primary, p.accent = h("#19765b"), h("#e1f3ea")
		if dark {
			p.primary, p.accent, p.onPrimary = h("#82d8b4"), h("#20372e"), h("#152c24")
		}
	case amber:
		p.primary, p.accent = h("#91600f"), h("#fff1d8")
		if dark {
			p.primary, p.accent, p.onPrimary = h("#f0c27b"), h("#3b3020"), h("#35260e")
		}
	}
	return p
}
