// Package system 通过固定的本机桌面命令打开工具独立授权终端。
package system

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

// terminalLauncherMissing 表示当前桌面环境未找到受支持的系统终端。
var terminalLauncherMissing = errors.New("本机没有可打开的系统终端，请从 Claude Code 终端运行 claude auth login")

// terminalLauncher 解析固定的系统应用，避免通过 shell 执行任意文本。
func terminalLauncher(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, terminalLauncherMissing
	}
	// 操作被用户明确发起后，页面关闭不会中止系统终端承载的原生登录流程。
	command := exec.Command(path, args...)
	command.WaitDelay = time.Second
	return command, nil
}
