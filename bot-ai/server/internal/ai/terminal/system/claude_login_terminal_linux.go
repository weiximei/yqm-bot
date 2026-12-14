package system

import (
	"context"
	"os/exec"
)

// ClaudeLoginCommand 使用当前 Linux 桌面提供的终端和结构化参数。
func ClaudeLoginCommand(ctx context.Context, tool string, args []string) (*exec.Cmd, error) {
	for _, launcher := range []struct{ name, separator string }{
		{"gnome-terminal", "--"}, {"konsole", "-e"}, {"x-terminal-emulator", "-e"}, {"xterm", "-e"},
	} {
		if found, err := terminalLauncher(ctx, launcher.name, append([]string{launcher.separator, tool}, args...)...); err == nil {
			return found, nil
		}
	}
	return nil, terminalLauncherMissing
}
