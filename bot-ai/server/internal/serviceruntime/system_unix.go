//go:build !windows

package serviceruntime

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// lockFile 在 macOS 和 Linux 上获取非阻塞独占文件锁，关闭文件时由内核释放。
func lockFile(file *os.File) error {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return ErrDataDirInUse
	}
	if err != nil {
		return fmt.Errorf("获取数据目录运行锁: %w", err)
	}
	return nil
}

// portUnavailable 判断监听失败是否源于本地地址已被绑定。
func portUnavailable(err error) bool { return errors.Is(err, unix.EADDRINUSE) }
