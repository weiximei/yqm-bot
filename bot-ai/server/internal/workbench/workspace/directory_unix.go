//go:build !windows

package workspace

// workspaceVolumes 在可通过上级目录访问根节点的平台省略盘符快捷入口。
func workspaceVolumes() []string { return nil }
