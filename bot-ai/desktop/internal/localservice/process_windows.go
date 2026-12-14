package localservice

import (
	"os/exec"
	"syscall"
)

// detachedProcess 是 Win32 CreateProcess 的 DETACHED_PROCESS 标志。
const detachedProcess = 0x00000008

// detach 使用独立进程组，在 Windows 上后台运行服务且不弹出控制台。
func detach(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | detachedProcess, HideWindow: true}
}
