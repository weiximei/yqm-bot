package ai

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrWorkspaceUnavailable 表示已保存的本机目录缺失、不是目录或解析到不同的实际位置。
var ErrWorkspaceUnavailable = errors.New("工作目录不可用，请重新选择已保存的本机目录")

// WorkspacePath 规范化已授权的本机目录。Windows 网络共享和设备路径不在本机目录范围内。
//
//	dir, err := ai.WorkspacePath(selectedDirectory)
func WorkspacePath(directory string) (string, error) {
	if !localAbsolutePath(directory) {
		return "", ErrWorkspaceUnavailable
	}
	actual, err := filepath.EvalSymlinks(directory)
	if err != nil || !localAbsolutePath(actual) {
		return "", ErrWorkspaceUnavailable
	}
	info, err := os.Stat(actual)
	if err != nil || !info.IsDir() {
		return "", ErrWorkspaceUnavailable
	}
	return actual, nil
}

// localAbsolutePath 接受平台本地绝对路径，Windows 只接受标准盘符。
func localAbsolutePath(path string) bool {
	if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return false
	}
	if runtime.GOOS != "windows" {
		return true
	}
	volume := filepath.VolumeName(path)
	return len(volume) == 2 && volume[1] == ':'
}
