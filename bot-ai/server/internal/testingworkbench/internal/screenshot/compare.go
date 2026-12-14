// Package screenshot 比较测试工作台的基准与实测 PNG，生成像素差异证据。
package screenshot

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
)

// Difference 是在固定通道误差阈值下的差异比例及可视证据。
type Difference struct {
	// Percent 为不同像素的百分比，范围为 0 至 100。尺寸不同时为空。
	Percent *float64
	// Overlay 标出发生变化的像素。尺寸不同时为空。
	Overlay *image.RGBA
}

// Compare 解码两张有界 PNG，每 32 行检查取消，图片无效或取消时返回错误。
//
//	difference, err := screenshot.Compare(ctx, baselinePNG, actualPNG)
//	if err != nil {
//		return err
//	}
//	if difference.Percent == nil {
//		return errors.New("截图尺寸与基准不同")
//	}
//	return png.Encode(output, difference.Overlay)
func Compare(ctx context.Context, before, after []byte) (Difference, error) {
	a, err := safePNG(bytes.NewReader(before))
	if err != nil {
		return Difference{}, err
	}
	b, err := safePNG(bytes.NewReader(after))
	if err != nil {
		return Difference{}, err
	}
	r := a.Bounds()
	if r.Dx() != b.Bounds().Dx() || r.Dy() != b.Bounds().Dy() {
		return Difference{}, nil
	}
	difference := image.NewRGBA(r)
	changed := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		if y%32 == 0 && ctx.Err() != nil {
			return Difference{}, ctx.Err()
		}
		for x := r.Min.X; x < r.Max.X; x++ {
			first, second := color.NRGBAModel.Convert(a.At(x, y)).(color.NRGBA), color.NRGBAModel.Convert(b.At(x, y)).(color.NRGBA)
			if distance(first.R, second.R) > 16 || distance(first.G, second.G) > 16 || distance(first.B, second.B) > 16 || distance(first.A, second.A) > 16 {
				changed++
				difference.SetRGBA(x, y, color.RGBA{R: 217, G: 54, B: 101, A: 255})
			} else {
				difference.SetRGBA(x, y, color.RGBA{R: second.R / 2, G: second.G / 2, B: second.B / 2, A: 255})
			}
		}
	}
	percent := 100 * float64(changed) / float64(r.Dx()*r.Dy())
	return Difference{Percent: &percent, Overlay: difference}, nil
}

// safePNG 预检尺寸和总像素数，避免不受信图片导致大内存分配。
func safePNG(source io.ReadSeeker) (image.Image, error) {
	config, err := png.DecodeConfig(source)
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 || config.Width*config.Height > 8000000 {
		return nil, errors.New("截图大小或格式无效")
	}
	if _, err = source.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return png.Decode(source)
}

// distance 返回两通道样本的绝对差，单位为 0 至 255 的色阶。
func distance(a, b uint8) int {
	if a >= b {
		return int(a - b)
	}
	return int(b - a)
}
