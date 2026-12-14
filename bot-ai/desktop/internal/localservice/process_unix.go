//go:build !windows

package localservice

import (
	"os/exec"
	"syscall"
)

// detach 在 macOS 和 Linux 上创建独立会话，避免关闭启动终端连带结束 Go Server。
func detach(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
