package terminal

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"runtime"
)

// Backend 是本机原生终端的稳定配置值。
type Backend string

const (
	// BackendAuto 按操作系统和既有部署覆盖选择，默认使用此值。
	BackendAuto Backend = "auto"
	// BackendGo 强制通过 Go 创建系统 PTY。
	BackendGo Backend = "go"
	// BackendNode 强制使用现有 Node.js PTY 宿主。
	BackendNode Backend = "node"
)

// Valid 判断值是否是可保存的 PTY 选择。
func (backend Backend) Valid() bool {
	return backend == BackendAuto || backend == BackendGo || backend == BackendNode
}

// Effective 返回新终端优先尝试的后端。三端的自动模式优先使用 Go PTY。
func (backend Backend) Effective() Backend {
	if backend == BackendGo || backend == BackendNode {
		return backend
	}
	if os.Getenv("YQM_NODE_PTY_MODULE") != "" {
		return BackendNode
	}
	switch runtime.GOOS {
	case "darwin", "linux", "windows":
		return BackendGo
	default:
		return BackendNode
	}
}

// HelperFlag 是本机服务与其专用 Go PTY 子进程之间的内部启动参数。
const HelperFlag = "--internal-pty-helper"

// command 准备所选后端。自动模式仅在启动 CLI 前探测失败时换用 Node。
func (terminals *Service) command(ctx context.Context, launch Launch) (*exec.Cmd, Backend, error) {
	preference := terminals.backend()
	selected := preference.Effective()
	if selected == BackendGo {
		executable, err := os.Executable()
		if err == nil && preference == BackendAuto {
			err = probeDevice()
		}
		if err == nil {
			return exec.Command(executable, append([]string{HelperFlag, launch.Program}, launch.Args...)...), BackendGo, nil
		}
		if preference == BackendGo {
			return nil, selected, fmt.Errorf("无法准备 Go 终端: %w", err)
		}
		log.Printf("Go PTY 探测失败，改用 Node PTY: %v", err)
	}
	if terminals.runtime == nil {
		return nil, BackendNode, ErrTerminalRuntime
	}
	terminal, err := terminals.runtime.PrepareTerminalRuntime(ctx)
	if err != nil {
		return nil, BackendNode, fmt.Errorf("%w: %v", ErrTerminalRuntime, err)
	}
	args := []string{"--input-type=module", "-e", terminalBridge, "--", terminal.Module, launch.Program}
	return exec.Command(terminal.Node, append(args, launch.Args...)...), BackendNode, nil
}
