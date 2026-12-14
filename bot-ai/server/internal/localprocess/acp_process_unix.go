//go:build darwin || linux

package process

import (
	"os/exec"
	"syscall"
)

// PrepareGroup 让适配器子树处于仅本次执行拥有的 POSIX 进程组。
func PrepareGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// OwnGroup 只回收本轮创建的进程组。
func OwnGroup(cmd *exec.Cmd) (func(), error) {
	pid := cmd.Process.Pid
	return func() { _ = syscall.Kill(-pid, syscall.SIGKILL) }, nil
}
