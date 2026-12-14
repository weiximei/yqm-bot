//go:build !linux

package desktopapp

// setProcessName 在 macOS 和 Windows 沿用构建产物的名称，无需修改进程标识。
func setProcessName(_ string) error {
	return nil
}
