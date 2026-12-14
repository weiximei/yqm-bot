// Package brand 提供 Desktop、Web 与本地服务共用的品牌信息。
package brand

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// manifest 与桌面打包及 Web 构建读取的配置相同，Go 程序在编译时嵌入该配置。
//
//go:embed brand.json
var manifest []byte

// metadata 在包初始化时解析一次，不依赖运行目录或外部资源。
var metadata = loadMetadata()

// brandMetadata 是编译时嵌入的产品名称和署名。
type brandMetadata struct {
	// Name 是程序显示名称，不能为空。
	Name string `json:"name"`
	// Author 是关于页署名，空值表示未配置。
	Author string `json:"author"`
}

// Name 返回产品显示名称，供窗口、系统菜单及服务客户端元数据使用。
// 编译时嵌入的配置无效时，包初始化会报告错误并终止程序。
//
//	mygo.App.SetName(brand.Name())
func Name() string {
	return metadata.Name
}

// Author 返回关于页署名，未配置时返回空字符串。
//
//	author := brand.Author()
func Author() string { return metadata.Author }

// loadMetadata 解析嵌入的清单。配置损坏或名称为空时终止初始化。
func loadMetadata() brandMetadata {
	var config brandMetadata
	if err := json.Unmarshal(manifest, &config); err != nil {
		panic("读取品牌配置: " + err.Error())
	}
	if strings.TrimSpace(config.Name) == "" {
		panic("品牌配置的 name 不能为空")
	}
	return config
}
