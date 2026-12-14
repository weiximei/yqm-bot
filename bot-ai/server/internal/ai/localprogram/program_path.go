// Package localprogram 查找本机已安装程序，并读取有界的本地程序元数据。
package localprogram

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Find 保留显式路径和 PATH 优先级，只为没找到的简单程序名补查标准安装目录。
//
//	node, err := localprogram.Find("node")
func Find(name string) (string, error) {
	path, err := exec.LookPath(name)
	if !errors.Is(err, exec.ErrNotFound) || name == "" || filepath.Base(name) != name || filepath.VolumeName(name) != "" {
		return path, err
	}
	for _, directory := range programDirectories() {
		if path, lookupErr := exec.LookPath(filepath.Join(directory, name)); lookupErr == nil {
			return path, nil
		}
	}
	return "", err
}

// programDirectories 返回各系统固定的安装目录。用户目录只接受绝对路径，避免退回当前目录。
func programDirectories() []string {
	var directories []string
	if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		directories = append(directories, filepath.Join(home, ".local", "bin"))
	}
	switch runtime.GOOS {
	case "darwin":
		directories = append(directories, "/opt/homebrew/bin", "/usr/local/bin")
	case "linux":
		directories = append(directories, "/usr/local/bin")
	case "windows":
		if directory := os.Getenv("APPDATA"); filepath.IsAbs(directory) {
			directories = append(directories, filepath.Join(directory, "npm"))
		}
		if directory := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(directory) {
			directories = append(directories, filepath.Join(directory, "Microsoft", "WinGet", "Links"))
		}
		if directory := os.Getenv("ProgramFiles"); filepath.IsAbs(directory) {
			directories = append(directories, filepath.Join(directory, "nodejs"))
		}
	}
	return directories
}

// WithPath 让通过标准目录找到的启动包装器也能找到解释器，保留服务原有 PATH 顺序。
func WithPath(environment []string) []string {
	key, path, index := "PATH", "", -1
	for i, entry := range environment {
		name, value, _ := strings.Cut(entry, "=")
		if name == "PATH" || (runtime.GOOS == "windows" && strings.EqualFold(name, "PATH")) {
			key, path, index = name, value, i
			break
		}
	}
	directories := filepath.SplitList(path)
	for _, directory := range programDirectories() {
		if !containsProgramDirectory(directories, directory) {
			directories = append(directories, directory)
		}
	}
	combined := key + "=" + strings.Join(directories, string(os.PathListSeparator))
	if index < 0 {
		return append(environment, combined)
	}
	result := slices.Clone(environment)
	result[index] = combined
	return result
}

// containsProgramDirectory 按平台的路径大小写规则判断标准目录是否已经存在。
func containsProgramDirectory(directories []string, target string) bool {
	for _, directory := range directories {
		path := filepath.Clean(directory)
		if path == target || (runtime.GOOS == "windows" && strings.EqualFold(path, target)) {
			return true
		}
	}
	return false
}

// IsJavaScript 判断适配器是否由 Node.js 解释。
func IsJavaScript(program string) bool {
	switch strings.ToLower(filepath.Ext(program)) {
	case ".js", ".mjs", ".cjs":
		return true
	default:
		return false
	}
}

// WithNodePath 使 JS 工具创建的子进程也能找到同一套 Node.js，仅修改该进程的环境。
func WithNodePath(environment []string, node string) []string {
	directory := filepath.Dir(node)
	for index, item := range environment {
		name, value, _ := strings.Cut(item, "=")
		if strings.EqualFold(name, "PATH") {
			result := slices.Clone(environment)
			result[index] = name + "=" + directory + string(os.PathListSeparator) + value
			return result
		}
	}
	return append(environment, "PATH="+directory)
}

// ConfiguredModule 读取服务进程显式配置的模块绝对路径。未配置或目标不是普通文件时返回空路径。
//
//	module := localprogram.ConfiguredModule("YQM_NODE_PTY_MODULE")
func ConfiguredModule(environment string) string {
	configured := strings.TrimSpace(os.Getenv(environment))
	if !filepath.IsAbs(configured) {
		return ""
	}
	if info, err := os.Stat(configured); err == nil && info.Mode().IsRegular() {
		return configured
	}
	return ""
}
