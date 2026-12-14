package workspace

import "golang.org/x/sys/windows"

// workspaceVolumes 提供本机磁盘入口，跳过网络盘和未就绪的盘符类型。
func workspaceVolumes() []string {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var roots []string
	for index := range 26 {
		if mask&(1<<index) == 0 {
			continue
		}
		letter := 'A' + rune(index)
		root := []uint16{uint16(letter), ':', '\\', 0}
		switch windows.GetDriveType(&root[0]) {
		case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_CDROM, windows.DRIVE_RAMDISK:
			roots = append(roots, string(letter)+`:\`)
		}
	}
	return roots
}
