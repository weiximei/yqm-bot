package localprogram

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// stableVersion 只接受官方三段数字版本，拒绝别名、预览和路径字符。
var stableVersion = regexp.MustCompile(`^\d{1,6}\.\d{1,6}\.\d{1,6}$`)

// StableVersion 校验官方稳定版的三个数字段，供本机探测及发行校验共用。
func StableVersion(value string) bool { return stableVersion.MatchString(value) }

// PackageEntry 从已知包目录读取有界文件，校验包名、版本与入口范围。
func PackageEntry(dir, packageName, bin string) (string, string) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", ""
	}
	defer root.Close()
	file, err := root.Open("package.json")
	if err != nil {
		return "", ""
	}
	defer file.Close()
	var pkg struct {
		// Name 是清单声明的完整 npm 包名。
		Name string `json:"name"`
		// Version 是清单声明的三段式稳定版本。
		Version string `json:"version"`
		// Bin 将命令名映射到包内相对路径。
		Bin map[string]string `json:"bin"`
	}
	if json.NewDecoder(io.LimitReader(file, 128<<10)).Decode(&pkg) != nil || packageName != pkg.Name || !StableVersion(pkg.Version) {
		return "", ""
	}
	entry := filepath.FromSlash(pkg.Bin[bin])
	info, err := root.Stat(entry)
	if !filepath.IsLocal(entry) || err != nil || !info.Mode().IsRegular() {
		return "", ""
	}
	return filepath.Join(dir, entry), pkg.Version
}

// toolVersion 仅允许有界版本号进入 HTTP 响应。
var toolVersion = regexp.MustCompile(`\b\d{1,6}\.\d{1,6}\.\d{1,6}(?:-[A-Za-z0-9.-]{1,24})?\b`)

// VersionFromOutput 提取固定工具的版本号，无法辨认时返回空串。
func VersionFromOutput(output string) string { return toolVersion.FindString(output) }
