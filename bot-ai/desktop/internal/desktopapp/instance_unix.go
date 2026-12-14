//go:build darwin || linux

package desktopapp

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// lockDesktopFile 在 macOS 和 Linux 上取得非阻塞独占锁，系统随文件关闭而释放。
func lockDesktopFile(file *os.File) error {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return errDesktopRunning
	}
	return err
}
