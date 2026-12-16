package space

import "golang.org/x/sys/windows"

// Free 读取 Windows 数据卷对当前用户可用的字节。
func Free(path string) int64 {
	p, err := windows.UTF16PtrFromString(path)
	var n uint64
	if err != nil || windows.GetDiskFreeSpaceEx(p, &n, nil, nil) != nil {
		return -1
	}
	return int64(n)
}
