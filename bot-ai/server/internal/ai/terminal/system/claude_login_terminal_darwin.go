package system

import (
	"context"
	"os/exec"
)

// claudeTerminalScript 将传入的本机程序和固定参数作为独立已转义的 shell 参数。
const claudeTerminalScript = `on run argv
	set commandText to "exec"
	repeat with itemText in argv
		set commandText to commandText & " " & quoted form of (contents of itemText)
	end repeat
	tell application id "com.apple.Terminal"
		activate
		do script commandText
	end tell
end run`

// ClaudeLoginCommand 通过 macOS Terminal 的标准事件打开原生授权。
func ClaudeLoginCommand(ctx context.Context, tool string, args []string) (*exec.Cmd, error) {
	return terminalLauncher(ctx, "osascript", append([]string{"-e", claudeTerminalScript, tool}, args...)...)
}
