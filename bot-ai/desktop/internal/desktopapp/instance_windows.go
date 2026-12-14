package desktopapp

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// lockDesktopFile 在 Windows 上独占锁文件首字节，系统随句柄关闭而释放。
func lockDesktopFile(file *os.File) error {
	var offset windows.Overlapped
	err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &offset)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return errDesktopRunning
	}
	return err
}
