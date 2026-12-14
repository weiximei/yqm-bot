package picker

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// windowsProgramPicker 为固定的 PowerShell 脚本，仅返回系统文件选择对话框的 UTF-8 路径。
const windowsProgramPicker = `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Windows.Forms
$dialog = [System.Windows.Forms.OpenFileDialog]::new()
try {
	$dialog.Title = '选择本机 AI 程序'
	$dialog.Filter = '可执行文件 (*.exe)|*.exe'
	$dialog.CheckFileExists = $true
	$dialog.Multiselect = $false
	if ($dialog.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) {
		[Console]::Write($dialog.FileName)
	}
} finally {
	$dialog.Dispose()
}
`

// windowsDirectoryPicker 使用系统目录选择器并输出 UTF-8 本机路径。
const windowsDirectoryPicker = `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
Add-Type -AssemblyName System.Windows.Forms
$dialog = [System.Windows.Forms.FolderBrowserDialog]::new()
try {
	$dialog.Description = '选择本机项目目录'
	$dialog.ShowNewFolderButton = $false
	if ($dialog.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) {
		[Console]::Write($dialog.SelectedPath)
	}
} finally {
	$dialog.Dispose()
}
`

// pickerCommand 使用系统自带的 PowerShell 打开 Windows 文件选择器。
func pickerCommand(ctx context.Context, kind pickerKind) (*exec.Cmd, error) {
	root := os.Getenv("SystemRoot")
	if !filepath.IsAbs(root) {
		return nil, ErrProgramPickerUnavailable
	}
	path := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	script := windowsProgramPicker
	if kind == pickerDirectory {
		script = windowsDirectoryPicker
	}
	cmd := exec.CommandContext(ctx, path, "-NoLogo", "-NoProfile", "-NonInteractive", "-STA", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd, nil
}
