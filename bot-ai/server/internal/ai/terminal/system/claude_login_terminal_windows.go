package system

import (
	"context"
	"os/exec"
)

// ClaudeLoginCommand 将官方 CLI 参数交给 Windows Terminal，用户在原生窗口完成登录。
func ClaudeLoginCommand(ctx context.Context, tool string, args []string) (*exec.Cmd, error) {
	return terminalLauncher(ctx, "wt.exe", append([]string{"new-tab", tool}, args...)...)
}
