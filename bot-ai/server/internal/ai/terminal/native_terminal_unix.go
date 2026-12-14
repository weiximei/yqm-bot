//go:build darwin || linux

package terminal

import "syscall"

// forceTerminalChild 回收 PTY 宿主在 Unix 新建的独立进程组。
func forceTerminalChild(pid int) {
	if pid > 0 {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}
