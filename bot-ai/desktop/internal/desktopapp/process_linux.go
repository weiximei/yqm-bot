package desktopapp

import (
	"os"
)

// setProcessName 在 Linux 为线程组首进程设置系统进程名称。内核使用最多 15 字节。
func setProcessName(name string) error {
	return os.WriteFile("/proc/self/comm", []byte(name), 0)
}
