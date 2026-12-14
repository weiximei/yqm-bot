//go:build windows

package terminal

// forceTerminalChild 由宿主启动时绑定的 Windows Job Object 统一回收。
func forceTerminalChild(_ int) {}
