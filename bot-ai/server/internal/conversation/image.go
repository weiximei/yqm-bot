package conversation

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
)

// MaxImageBytes 限制一张原生图片为 2 MiB。
const MaxImageBytes = 2 << 20

// ImageType 检查实际文件头和解码尺寸，无效内容返回空串。调用者另行校验文件名和归属。
//
// media := conversation.ImageType(data)
func ImageType(data []byte) string {
	if len(data) == 0 || len(data) > MaxImageBytes {
		return ""
	}
	kind := http.DetectContentType(data)
	if kind != "image/png" && kind != "image/jpeg" && kind != "image/gif" {
		return ""
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 12000000 {
		return ""
	}
	return kind
}
