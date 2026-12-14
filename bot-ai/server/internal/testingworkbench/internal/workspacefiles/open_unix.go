//go:build unix

package workspacefiles

import "syscall"

// openWithoutBlocking 避免读取前文件被替换为管道时卡住目录读取额度。
const openWithoutBlocking = syscall.O_NONBLOCK
