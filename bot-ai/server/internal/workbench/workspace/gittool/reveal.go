package gittool

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// RevealDirectory 仅打开调用方从注册表解析的原目录。
func RevealDirectory(ctx context.Context, directory string) error {
	actual, err := ai.WorkspacePath(directory)
	if err != nil || actual != directory {
		return ai.ErrWorkspaceUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout+time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "/usr/bin/open", "--", actual)
	case "windows":
		cmd = exec.CommandContext(ctx, "explorer.exe", actual)
	default:
		cmd = exec.CommandContext(ctx, "xdg-open", actual)
	}
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if runtime.GOOS != "windows" || !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return errors.New("无法打开本机工作目录")
		}
	}
	return nil
}
