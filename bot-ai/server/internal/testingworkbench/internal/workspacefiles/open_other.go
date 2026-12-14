//go:build !unix

package workspacefiles

// openWithoutBlocking 在没有 Unix FIFO 打开选项的平台沿用 Go 的本机文件打开语义。
const openWithoutBlocking = 0
