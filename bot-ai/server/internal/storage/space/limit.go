// Package space 提供当前数据卷的低空间保护，探测失败返回负一。
//
//	blocked := space.Critical(space.Free(root))
package space

// Critical 在已知可用量低于 256 MiB 时暂停非必要写入。
func Critical(bytes int64) bool { return bytes >= 0 && bytes < 256<<20 }
