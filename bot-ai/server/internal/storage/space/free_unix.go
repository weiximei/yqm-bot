//go:build !windows

package space

import "golang.org/x/sys/unix"

// Free 返回当前用户可用字节，不计保留块。
func Free(path string) int64 {
	var stat unix.Statfs_t
	if unix.Statfs(path, &stat) != nil {
		return -1
	}
	return int64(stat.Bavail) * int64(stat.Bsize)
}
