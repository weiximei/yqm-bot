//go:build !windows

package terminal

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"github.com/creack/pty"
)

// unixDevice 持有主端和启动阶段使用的从端，只有从端连接到 CLI。
type unixDevice struct {
	// File 表示供 Go 读写的 PTY 主端。
	*os.File
	// slave 为当前 PTY 的控制终端，在输出排空前保留。
	slave *os.File
}

// probeDevice 检查系统是否能创建 Unix PTY，并关闭探测时使用的文件描述符。
func probeDevice() error {
	value, err := openDevice()
	if err != nil {
		return err
	}
	return value.Close()
}

// openDevice 创建 Unix PTY 并设置初始行列，失败时回收两个文件描述符。
func openDevice() (device, error) {
	master, slave, err := pty.Open()
	if err != nil {
		return nil, err
	}
	value := &unixDevice{File: master, slave: slave}
	if err := value.resize(initialCols, initialRows); err != nil {
		_ = value.Close()
		return nil, err
	}
	return value, nil
}

// start 将 CLI 附加到新的控制终端和进程组，继承宿主配置的目录和环境。
func (value *unixDevice) start(program string, args []string) (childProcess, error) {
	cmd := exec.Command(program, args...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = value.slave, value.slave, value.slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		return childProcess{}, err
	}
	return childProcess{
		pid: cmd.Process.Pid,
		wait: func() (*os.ProcessState, error) {
			err := cmd.Wait()
			return cmd.ProcessState, err
		},
		stop: func() { forceTerminalChild(cmd.Process.Pid) },
	}, nil
}

// resize 设置 PTY 行列并通知前台进程组。
func (value *unixDevice) resize(cols, rows int) error {
	return pty.Setsize(value.File, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

// Close 关闭从端释放读协程，再关闭 Go 主端。
func (value *unixDevice) Close() error {
	return errors.Join(value.slave.Close(), value.File.Close())
}
