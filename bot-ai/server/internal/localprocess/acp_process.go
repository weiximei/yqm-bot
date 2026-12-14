// Package process 管理独立子进程的通信管道和平台进程树回收。
package process

import (
	"io"
	"os/exec"
)

// Process 持有本轮专用 stdio 和只针对子树的清理入口。
type Process struct {
	// Input 连接适配器 stdin。
	Input io.WriteCloser
	// Output 读取适配器 stdout。
	Output io.ReadCloser
	// Stop 关闭管道、回收本轮适配器与其子进程。
	Stop func()
}

// Start 启动已配置的子进程并在初始化失败时回收所有资源。
//
//	run, err := process.Start(cmd)
//	if err == nil { defer run.Stop() }
func Start(cmd *exec.Cmd) (Process, error) {
	input, err := cmd.StdinPipe()
	if err != nil {
		return Process{}, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return Process{}, err
	}
	PrepareGroup(cmd)
	if err = cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return Process{}, err
	}
	kill, err := OwnGroup(cmd)
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return Process{}, err
	}
	return Process{Input: input, Output: output, Stop: func() {
		input.Close()
		kill()
		output.Close()
		cmd.Wait()
	}}, nil
}
