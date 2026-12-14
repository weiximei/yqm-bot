package adapter

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

// codexVisualizationLoader 为指定版本和当前 Node 进程加载补丁，不改写已安装文件。
//
//go:embed codex_visualization.mjs
var codexVisualizationLoader []byte

// codexVisualizationEntry 只允许对已核对的官方 npm 入口应用内存补丁。
// 自定义二进制和不兼容版本继续使用各自原有的 ACP 功能。
func (m *acpModel) codexVisualizationEntry() bool {
	if m.brand != acpCodex || !m.agentTools || filepath.Base(m.entry) != "index.js" ||
		filepath.Base(filepath.Dir(m.entry)) != "dist" {
		return false
	}
	file, err := os.Open(filepath.Join(filepath.Dir(filepath.Dir(m.entry)), "package.json"))
	if err != nil {
		return false
	}
	defer file.Close()
	var manifest struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	return json.NewDecoder(io.LimitReader(file, 64<<10)).Decode(&manifest) == nil &&
		manifest.Name == "@agentclientprotocol/codex-acp" && manifest.Version == "2.13.0"
}

// codexVisualizationArg 把受管补丁作为启动参数交给 Node，避免生成额外的本地脚本。
func codexVisualizationArg() string {
	return "--import=data:text/javascript;base64," + base64.StdEncoding.EncodeToString(codexVisualizationLoader)
}
