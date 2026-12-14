package picker

import (
	"context"
	"os"
	"os/exec"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

// pickerCommand 选择 Linux 图形会话提供的文件对话框。无桌面时交给用户手填。
func pickerCommand(ctx context.Context, kind pickerKind) (*exec.Cmd, error) {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return nil, ErrProgramPickerUnavailable
	}
	if kind == pickerDirectory {
		if path, err := localprogram.Find("zenity"); err == nil {
			return exec.CommandContext(ctx, path, "--file-selection", "--directory", "--title=选择本机项目目录"), nil
		}
		if path, err := localprogram.Find("kdialog"); err == nil {
			return exec.CommandContext(ctx, path, "--title", "选择本机项目目录", "--getexistingdirectory"), nil
		}
		return nil, ErrProgramPickerUnavailable
	}
	if path, err := localprogram.Find("zenity"); err == nil {
		return exec.CommandContext(ctx, path, "--file-selection", "--title=选择本机 AI 程序"), nil
	}
	if path, err := localprogram.Find("kdialog"); err == nil {
		return exec.CommandContext(ctx, path, "--title", "选择本机 AI 程序", "--getopenfilename", ":yqm-ai-program"), nil
	}
	return nil, ErrProgramPickerUnavailable
}
