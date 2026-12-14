package desktopapp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// errDesktopRunning 表示同一系统用户已经打开一个正式安装版桌面进程。
var errDesktopRunning = errors.New("本机用户已运行一个 Desktop 实例")

// lockPackagedInstance 补足 MyGo 的临时目录锁。在用户主目录下保持独占，即使启动路径、数据目录或临时目录不同。
// 调用方在进程退出前持有返回的文件。锁文件应保留，防止并发启动时锁住不同文件。
func lockPackagedInstance(home string) (*os.File, error) {
	dir := filepath.Join(home, ".yqm-bot")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("创建桌面运行锁目录: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(dir, "desktop.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开桌面运行锁: %w", err)
	}
	if err := lockDesktopFile(file); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("获取桌面运行锁: %w", err)
	}
	return file, nil
}
