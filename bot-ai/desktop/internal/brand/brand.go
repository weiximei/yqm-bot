// Package brand 提供 Dock 和菜单栏面板共用的 Yqmtoat 吉祥物图标。
package brand

import (
	"bytes"
	_ "embed"
)

// iconPNG 是 Figma 6341:6126 的短绒土拨鼠透明原图，也是 MyGo 的打包图标。
//
//go:embed assets/yqmtoat.png
var iconPNG []byte

// IconPNG 返回一份可独立使用的 PNG 原图数据。无需读取磁盘或释放资源。
//
//	err := mygo.App.Dock.SetIcon(brand.IconPNG())
func IconPNG() []byte {
	return bytes.Clone(iconPNG)
}
