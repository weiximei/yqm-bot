package picker

import (
	"context"
	"os/exec"
)

// macProgramPicker 是固定的 AppleScript，系统对话框支持进入隐藏安装目录。
const macProgramPicker = `try
	set programFile to choose file with prompt "选择本机 AI 程序" invisibles true
	return POSIX path of programFile
on error number -128
	return ""
end try`

// macDirectoryPicker 通过常规应用策略显示目录面板，切出面板后也可以从 Dock 回到选择窗口。
const macDirectoryPicker = `ObjC.import('AppKit');
var app = $.NSApplication.sharedApplication;
app.setActivationPolicy($.NSApplicationActivationPolicyRegular);
var panel = $.NSOpenPanel.openPanel;
panel.title = '选择本机项目目录';
panel.prompt = '选择';
panel.canChooseDirectories = true;
panel.canChooseFiles = false;
panel.allowsMultipleSelection = false;
app.finishLaunching;
if (app.respondsToSelector('activate')) {
  app.activate;
} else {
  app.activateIgnoringOtherApps(true);
}
panel.makeKeyAndOrderFront(null);
// 激活可能晚于面板创建；先让用户明确请求的面板显示在前面。
panel.orderFrontRegardless;
panel.runModal === $.NSModalResponseOK ? ObjC.unwrap(panel.URL.path) : '';`

// pickerCommand 通过 macOS 标准文件对话框返回所选程序的 POSIX 路径。
func pickerCommand(ctx context.Context, kind pickerKind) (*exec.Cmd, error) {
	if kind == pickerDirectory {
		return exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", macDirectoryPicker), nil
	}
	return exec.CommandContext(ctx, "/usr/bin/osascript", "-e", macProgramPicker), nil
}
