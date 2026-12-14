package serviceruntime

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// lockFile 在 Windows 上独占锁文件的首字节，关闭句柄时由系统释放锁。
func lockFile(file *os.File) error {
	var offset windows.Overlapped
	err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &offset)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrDataDirInUse
	}
	if err != nil {
		return fmt.Errorf("获取数据目录运行锁: %w", err)
	}
	return nil
}

// portUnavailable 识别 Winsock 的地址冲突和系统保留／独占绑定拒绝。
func portUnavailable(err error) bool {
	return errors.Is(err, windows.WSAEADDRINUSE) || errors.Is(err, windows.WSAEACCES)
}
