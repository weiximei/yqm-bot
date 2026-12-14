package terminal

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// helperStart 是父进程接管进程树后发送的单字节启动确认。
	helperStart = byte(1)
	// initialCols 与 Node PTY 的初始列数一致。
	initialCols = 100
	// initialRows 与 Node PTY 的初始行数一致。
	initialRows = 24
)

// device 适配 Unix PTY 与 Windows ConPTY，拥有设备资源及一个 CLI 进程。
type device interface {
	io.ReadWriteCloser
	start(program string, args []string) (childProcess, error)
	resize(cols, rows int) error
}

// childProcess 声明设备创建的真实 CLI 进程与平台清理入口。
type childProcess struct {
	// pid 是启动后确认的原生进程号。
	pid int
	// wait 回收进程并返回系统确认的退出状态。
	wait func() (*os.ProcessState, error)
	// stop 终止本终端进程，重复调用由使用方串行化。
	stop func()
}

// bridgeEvent 是两种 PTY 宿主输出的共享事件。
type bridgeEvent struct {
	// Kind 选择就绪、文本、退出或失败事件。
	Kind terminalEvent `json:"kind"`
	// PID 仅在真实 CLI 启动后提供。
	PID int `json:"pid,omitempty"`
	// Text 是 UTF-8 原生输出和 ANSI 控制序列。
	Text string `json:"text,omitempty"`
	// Code 是系统确认的退出码。
	Code *int `json:"code,omitempty"`
}

// RunHelper 在专用 Go 子进程中运行已校验的 CLI，复用 Node 宿主的有界事件协议。
// 输入先等父进程接管子树，再读取有界命令；输出在读完或排空超时后提交终态。
//
//	if args[0] == terminal.HelperFlag { terminal.RunHelper(args[1:], os.Stdin, os.Stdout) }
func RunHelper(args []string, input io.Reader, output io.Writer) {
	reader := bufio.NewReader(input)
	start, err := reader.ReadByte()
	if err != nil || start != helperStart || len(args) == 0 {
		return
	}
	encoder := json.NewEncoder(output)
	pty, err := openDevice()
	if err != nil {
		_ = encoder.Encode(bridgeEvent{Kind: terminalEventFailed})
		return
	}
	child, err := pty.start(args[0], args[1:])
	if err != nil {
		_ = encoder.Encode(bridgeEvent{Kind: terminalEventFailed})
		_ = pty.Close()
		return
	}
	var waited atomic.Bool
	stopChild := sync.OnceFunc(func() {
		if !waited.Load() {
			child.stop()
		}
	})
	if err := encoder.Encode(bridgeEvent{Kind: terminalEventReady, PID: child.pid}); err != nil {
		stopChild()
		_, _ = child.wait()
		_ = pty.Close()
		return
	}
	var outputLock sync.Mutex
	var exited bool
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		readDevice(pty, func(text string) error {
			outputLock.Lock()
			defer outputLock.Unlock()
			if exited {
				return nil
			}
			return encoder.Encode(bridgeEvent{Kind: terminalEventOutput, Text: text})
		})
	}()
	go receiveCommands(reader, pty, stopChild)
	state, waitErr := child.wait()
	waited.Store(true)
	// Windows 关闭 ConPTY 时会产生末帧，保持读协程运行直至关闭返回。
	// POSIX 子进程退出后可能还有继承终端的进程，排空等待必须有上限。
	drain := time.NewTimer(350 * time.Millisecond)
	defer drain.Stop()
	if runtime.GOOS != "windows" {
		select {
		case <-drained:
		case <-drain.C:
		}
		drain.Reset(100 * time.Millisecond)
	}
	closeDone := make(chan struct{})
	go func() {
		defer close(closeDone)
		_ = pty.Close()
	}()
	select {
	case <-drained:
	case <-drain.C:
	}
	outputLock.Lock()
	exited = true
	if state != nil {
		code := state.ExitCode()
		_ = encoder.Encode(bridgeEvent{Kind: terminalEventExit, Code: &code})
	} else if waitErr != nil {
		_ = encoder.Encode(bridgeEvent{Kind: terminalEventFailed})
	}
	outputLock.Unlock()
	// 父进程收到终态即回收宿主，关闭失败也不会阻塞终端服务。
	select {
	case <-closeDone:
	case <-time.After(time.Second):
	}
}

// readDevice 在 UTF-8 字符边界分段输出，避免中文在底层读取分片时损坏。
func readDevice(pty io.Reader, emit func(string) error) {
	reader := bufio.NewReaderSize(pty, 8192)
	for {
		var text strings.Builder
		var err error
		for {
			var current rune
			current, _, err = reader.ReadRune()
			if err != nil {
				break
			}
			text.WriteRune(current)
			if reader.Buffered() == 0 || text.Len() >= 8192 {
				break
			}
		}
		if text.Len() > 0 && emit(text.String()) != nil {
			return
		}
		if err != nil {
			return
		}
	}
}

// receiveCommands 按顺序处理输入及窗口尺寸，父进程断开时终止 CLI。
func receiveCommands(reader io.Reader, pty device, stop func()) {
	defer stop()
	decoder := json.NewDecoder(reader)
	for {
		var command Command
		if err := decoder.Decode(&command); err != nil {
			return
		}
		switch command.Kind {
		case TerminalInput:
			if n, err := io.WriteString(pty, command.Text); err != nil || n != len(command.Text) {
				return
			}
		case TerminalResize:
			if err := pty.resize(command.Cols, command.Rows); err != nil && !errors.Is(err, os.ErrClosed) {
				return
			}
		default:
			return
		}
	}
}
