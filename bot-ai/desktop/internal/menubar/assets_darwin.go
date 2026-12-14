package menubar

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/desktop/internal/brand"
)

// designAssets 嵌入菜单栏品牌和面板实际使用的 Figma 素材。
//
//go:embed assets/*
var designAssets embed.FS

// assets 持有已经解码的面板素材。图标参数是原稿的逻辑尺寸和各主题的语义前景。
type assets struct {
	// template 是系统菜单栏里 18 pt 容器内的镂空标志。
	template *ui.SVG
	// avatar 是任务面板与退出确认共用的透明彩色品牌头像。
	avatar *ui.Bitmap
	// 其余图形用于任务来源、跳转与页脚动作。
	chevron, codex, claude, workbench, settings, exit *ui.SVG
	// check 与 message 分别用于空态和待处理说明。
	check, message *ui.SVG
	research       *ui.Bitmap
}

// loadAssets 从嵌入资源解析图标，将原稿的头像图集定位到左上角的研究助手格。
func loadAssets() (assets, error) {
	var out assets
	for _, entry := range []struct {
		name   string
		target **ui.SVG
	}{
		{"yqmtoat-template", &out.template}, {"chevron", &out.chevron}, {"codex", &out.codex}, {"claude", &out.claude},
		{"workbench", &out.workbench}, {"settings", &out.settings}, {"exit", &out.exit},
		{"check", &out.check}, {"message", &out.message},
	} {
		data, err := designAssets.ReadFile("assets/" + entry.name + ".svg")
		if err != nil {
			return assets{}, err
		}
		*entry.target, err = ui.ParseSVG(data)
		if err != nil {
			return assets{}, fmt.Errorf("加载 %s: %w", entry.name, err)
		}
	}
	// 按退出确认的 55 pt 预解码三倍尺寸，页签面板与弹窗共用同一位图。
	var err error
	out.avatar, err = ui.DecodeBitmapScaled(brand.IconPNG(), 165)
	if err != nil {
		return assets{}, fmt.Errorf("加载 Yqmtoat 品牌头像: %w", err)
	}
	data, err := designAssets.ReadFile("assets/research.png")
	if err != nil {
		return assets{}, err
	}
	atlas, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return assets{}, err
	}
	b := atlas.Bounds()
	tile := image.NewRGBA(image.Rect(0, 0, 64, 64))
	xdraw.CatmullRom.Scale(tile, tile.Bounds(), atlas, image.Rect(0, 0, b.Dx()/3, b.Dy()/2), draw.Src, nil)
	out.research = ui.NewBitmap(tile)
	return out, nil
}

// tintRGB 将图标绘制为语义前景，同时保留原 SVG 的镂空和抗锯齿。
func tintRGB(svg *ui.SVG, w, h int, c color.Color) *image.RGBA {
	mask := svg.Image(w, h, c)
	result := image.NewRGBA(mask.Bounds())
	draw.DrawMask(result, result.Bounds(), image.NewUniform(c), image.Point{}, mask, image.Point{}, draw.Src)
	return result
}

// colorValue 将 MyGo 语义色转成图标光栅着色用的标准颜色。
func colorValue(c style.Color) color.NRGBA {
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}
}

// trayImage 使用 3 倍光栅，MyGo 按 18 pt 交给系统。三种状态采用同样的画布和标志位置。
func (a assets) trayImage(state indicator, dark bool) ([]byte, error) {
	const scale = 3
	p := colors(dark, violet)
	c := colorValue(p.foreground)
	w, h := a.template.Size()
	mark := tintRGB(a.template, int(math.Round(float64(w)*scale)), int(math.Round(float64(h)*scale)), c)
	pixels := image.NewRGBA(image.Rect(0, 0, 21*scale, 18*scale))
	// 原稿在 18 pt 图标容器中偏移 0.77 pt 与 2.30 pt，保留 SVG 的原始宽高比。
	box := mark.Bounds().Add(image.Pt(2, 7))
	draw.Draw(pixels, box, mark, image.Point{}, draw.Src)
	if state != indicatorIdle {
		const cx, cy = 16.5 * scale, 14.5 * scale
		for y := 0; y < pixels.Bounds().Dy(); y++ {
			for x := 0; x < pixels.Bounds().Dx(); x++ {
				dx, dy := float64(x)+.5-cx, float64(y)+.5-cy
				d := dx*dx + dy*dy
				switch {
				case d > 11.5*scale*scale:
				case state == indicatorPending && d <= 6.25*scale*scale:
					pixels.Set(x, y, colorValue(p.warning))
				case state == indicatorRunning && d <= 6.25*scale*scale && d >= 2.25*scale*scale:
					pixels.Set(x, y, colorValue(p.success))
				default:
					pixels.Set(x, y, color.Transparent)
				}
			}
		}
	}
	var buffer bytes.Buffer
	err := png.Encode(&buffer, pixels)
	return buffer.Bytes(), err
}
