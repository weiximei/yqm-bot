// Package serviceruntime 管理本机地址和运行中服务对数据目录的独占权。
package serviceruntime

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
)

// endpointFile 是 Desktop 从数据目录读取的端口文件，协议见本地服务契约。
const endpointFile = "server.port"

// controlFile 保存本次服务进程的桌面关闭凭据，普通 Web 请求无法读取。
const controlFile = "server.control"

// ErrDataDirInUse 表示另一个本机服务正在启动或已持有该数据目录。
var ErrDataDirInUse = errors.New("此数据目录已有运行中的 Go Server")

// DataDirInUseExitCode 让 Desktop 识别并发启动时的复用条件。
const DataDirInUseExitCode = 73

// Lease 保证自动换端口时，每个数据目录最多有一个兼容的 Go Server 实例。
type Lease struct {
	// lock 在服务退出后由操作系统释放。锁文件留在原处供下次使用。
	lock *os.File
	// directory 是已解析软链接的绝对数据目录。
	directory string
}

// Acquire 准备目录并独占同一个物理目录的运行锁。锁被占用时立即返回错误。
//
//	lease, err := serviceruntime.Acquire(dataDir)
//	if err != nil { return err }
//	defer lease.Close()
func Acquire(dataDir string) (*Lease, error) {
	dataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("定位数据目录: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("创建数据目录: %w", err)
	}
	dir, err := filepath.EvalSymlinks(dataDir)
	if err != nil {
		return nil, fmt.Errorf("核对数据目录身份: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(dir, "server.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开数据目录运行锁: %w", err)
	}
	if err := lockFile(file); err != nil {
		_ = file.Close()
		return nil, err
	}
	lease := &Lease{lock: file, directory: dir}
	if err := lease.removeRuntimeFiles(); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("清理旧服务地址: %w", err)
	}
	return lease, nil
}

// Directory 返回与端口文件和数据目录运行锁对应的实际绝对路径。
func (lease *Lease) Directory() string { return lease.directory }

// Publish 原子写入已由监听器持有的回环端口，供无需知道首选端口的客户端读取。
func (lease *Lease) Publish(listener *net.TCPListener) error {
	port := listener.Addr().(*net.TCPAddr).Port
	return lease.publishFile(endpointFile, strconv.Itoa(port)+"\n")
}

// PublishControl 为当前服务进程发布随机关闭凭据。同进程内部重启沿用该值，退出时撤销。
// 凭据只写入当前用户数据目录内的 0600 文件。发布失败返回错误，调用方应结束启动。
//
//	token, err := lease.PublishControl()
func (lease *Lease) PublishControl() (string, error) {
	token := rand.Text()
	if err := lease.publishFile(controlFile, token+"\n"); err != nil {
		return "", err
	}
	return token, nil
}

// publishFile 在持锁数据目录内原子替换运行文件，读者只会看到完整内容。
func (lease *Lease) publishFile(name, value string) error {
	file, err := os.CreateTemp(lease.directory, "."+name+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(value)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(lease.directory, name))
}

// Close 在释放独占锁之前撤销地址和关闭凭据。即使撤销失败也关闭锁文件。
func (lease *Lease) Close() error {
	return errors.Join(lease.removeRuntimeFiles(), lease.lock.Close())
}

// removeRuntimeFiles 清理本次或上次异常退出留下的运行文件。凭据最后撤销，通知等待关闭的 Desktop。
func (lease *Lease) removeRuntimeFiles() error {
	var result error
	for _, name := range []string{endpointFile, controlFile} {
		if err := os.Remove(filepath.Join(lease.directory, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			result = errors.Join(result, err)
		}
	}
	return result
}

// Listen 首选指定的回环端口，发生绑定冲突时由操作系统分配并直接持有新端口。
// 调用方在服务整个生命周期持有并关闭返回的监听器。其他监听错误原样返回。
//
//	listener, err := serviceruntime.Listen(8080)
//	if err != nil { return err }
//	defer listener.Close()
func Listen(port int) (*net.TCPListener, error) {
	address := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}
	listener, err := net.ListenTCP("tcp4", address)
	if port == 0 || !portUnavailable(err) {
		return listener, err
	}
	address.Port = 0
	return net.ListenTCP("tcp4", address)
}
