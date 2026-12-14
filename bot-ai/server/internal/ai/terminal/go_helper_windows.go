//go:build windows

package terminal

import (
	"os"
	"syscall"

	"github.com/charmbracelet/x/conpty"
	"golang.org/x/sys/windows"
)

// windowsDevice 在专用宿主进程中封装 ConPTY，父进程的 Job 管理整个子树。
type windowsDevice struct {
	// ConPty 拥有 Windows 控制台和同步读写管道。
	*conpty.ConPty
}

// createPseudoConsole 用于主进程探测 ConPTY 系统入口，不分配控制台或管道。
var createPseudoConsole = windows.NewLazySystemDLL("kernel32.dll").NewProc("CreatePseudoConsole")

// probeDevice 检查当前 Windows 是否提供 ConPTY。实际设备由可回收的 Go 子进程创建。
func probeDevice() error {
	return createPseudoConsole.Find()
}

// openDevice 打开 Windows ConPTY，系统不支持时返回错误。
func openDevice() (device, error) {
	value, err := conpty.New(initialCols, initialRows, 0)
	if err != nil {
		return nil, err
	}
	return &windowsDevice{ConPty: value}, nil
}

// start 创建带 ConPTY 属性的 CLI，释放原始 Windows 句柄后由 Go 回收进程。
func (value *windowsDevice) start(program string, args []string) (childProcess, error) {
	pid, raw, err := value.Spawn(program, append([]string{program}, args...), &syscall.ProcAttr{
		Env: append(os.Environ(), "TERM=xterm-256color"),
	})
	if err != nil {
		return childProcess{}, err
	}
	handle := windows.Handle(raw)
	defer windows.CloseHandle(handle)
	process, err := os.FindProcess(pid)
	if err != nil {
		_ = windows.TerminateProcess(handle, 1)
		return childProcess{}, err
	}
	return childProcess{pid: pid, wait: process.Wait, stop: func() { _ = process.Kill() }}, nil
}

// resize 更新控制台窗口对应的可见字符行列。
func (value *windowsDevice) resize(cols, rows int) error {
	return value.Resize(cols, rows)
}
