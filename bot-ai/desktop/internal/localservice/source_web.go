package localservice

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// sourceWebStartupLimit 是 Vite 完成首次监听所允许的最长等待时间。
const sourceWebStartupLimit = 45 * time.Second

// sourceWebReadyPrefix 区分开发服务的端口握手和其余终端输出。
const sourceWebReadyPrefix = "YQM_DESKTOP_WEB_PORT="

// serveSourceWeb 从 Web 工程启动 Vite，代理到已验证的本机 Go Server。Vite 报告监听端口后，桌面才加载页面。
// 取消 ctx 或关闭 Frontend 会回收 Node 进程，Go Server 继续独立运行。
func serveSourceWeb(ctx context.Context, source, webDir string) (*Frontend, error) {
	upstream, err := url.Parse(source)
	if err != nil || upstream.Scheme != "http" || upstream.Hostname() != "127.0.0.1" || upstream.Port() == "" {
		return nil, errors.New("开发页面需要已验证的本机 Go Server 地址")
	}
	run, stop := context.WithCancel(ctx)
	command := exec.CommandContext(run, "node", "scripts/desktop-dev.mjs")
	command.Dir = webDir
	command.Env = append(command.Environ(), "YQM_SERVER_PORT="+upstream.Port())
	command.Stderr = os.Stderr
	// 父进程非正常退出时，Node 也会收到管道 EOF，避免留下监听文件和端口的进程。
	if _, err := command.StdinPipe(); err != nil {
		stop()
		return nil, err
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		stop()
		return nil, err
	}
	if err := command.Start(); err != nil {
		stop()
		return nil, fmt.Errorf("启动桌面 Web 开发服务: %w", err)
	}

	ready := make(chan string, 1)
	done := make(chan struct{})
	var exitErr error // 仅在 done 关闭后读取。
	// 取消时关闭读取端，启动超时或退出时无需等待继承了输出管道的子进程。
	stopRead := context.AfterFunc(run, func() { _ = stdout.Close() })
	go func() {
		defer stop()
		defer stopRead()
		scanner := bufio.NewScanner(stdout)
		reportReady := true
		for scanner.Scan() {
			line := scanner.Text()
			if port, ok := strings.CutPrefix(line, sourceWebReadyPrefix); ok && reportReady {
				// Vite 的内部重启沿用当前端口，只消费首次就绪消息。
				reportReady = false
				ready <- port
				continue
			}
			log.Print(line)
		}
		if scanner.Err() != nil {
			stop()
		}
		exitErr = errors.Join(scanner.Err(), command.Wait())
		if exitErr != nil && run.Err() == nil {
			log.Printf("桌面 Web 开发服务退出: %v", exitErr)
		}
		close(done)
	}()

	stopDev := func() {
		stop()
		<-done
	}
	wait, cancel := context.WithTimeout(ctx, sourceWebStartupLimit)
	defer cancel()
	select {
	case <-wait.Done():
		stopDev()
		return nil, fmt.Errorf("等待桌面 Web 开发服务: %w", wait.Err())
	case <-done:
		stop()
		if exitErr == nil {
			exitErr = errors.New("开发服务在就绪前退出")
		}
		return nil, fmt.Errorf("启动桌面 Web 开发服务: %w", exitErr)
	case value := <-ready:
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			stopDev()
			return nil, errors.New("开发服务返回了无效的监听端口")
		}
		origin := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
		log.Printf("桌面 Web 热更新已就绪: %s", origin)
		return &Frontend{source: source, origin: origin, stopDev: stopDev, done: done}, nil
	}
}
