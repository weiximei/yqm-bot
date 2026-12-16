package mcpservers

import (
	"context"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	process "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// probe 使用选定传输建立 MCP 会话，仅初始化和列举工具，结束后释放会话。
func probe(ctx context.Context, config Config, secrets map[string]string) Check {
	check := Check{State: Unavailable, Tools: []string{}}
	var refused atomic.Bool
	var err error
	if config.Transport == Stdio {
		config.Command, err = resolveProgram(config.Command)
		check.Program = config.Command
	}
	if err == nil {
		err = connect(ctx, config, secrets, &refused, func(session *mcp.ClientSession) error {
			_, err := declarations(ctx, session, &check)
			return err
		})
	}
	check.Time = time.Now().UnixMilli()
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		check.Message = "连接检查超时"
	case refused.Load():
		check.State, check.Message = NeedsAuth, "服务器要求授权，请检查认证配置"
	case err != nil:
		check.Message = "无法完成 MCP 握手或读取工具，请检查连接配置"
		if config.Transport == Stdio && errors.Is(err, exec.ErrNotFound) {
			check.Message = "找不到本地启动程序"
		}
	default:
		check.State = Available
	}
	return check
}

// resolveProgram 在用户主动检查时锁定程序绝对路径，调用时再比对。
func resolveProgram(name string) (string, error) {
	p, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(p) {
		return "", ErrInput
	}
	return filepath.EvalSymlinks(p)
}

// connect 为一次检查或调用创建独立客户端，失败和取消都回收管道与连接。
func connect(ctx context.Context, config Config, secrets map[string]string, refused *atomic.Bool, use func(*mcp.ClientSession) error) error {
	var transport mcp.Transport
	switch config.Transport {
	case HTTP:
		base := http.DefaultTransport.(*http.Transport).Clone()
		defer base.CloseIdleConnections()
		client := &http.Client{
			Timeout:       60 * time.Second,
			Transport:     &authenticatedHTTP{next: base, values: secrets, refused: refused, scope: ctx},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		transport = &mcp.StreamableClientTransport{Endpoint: config.URL, HTTPClient: client, DisableStandaloneSSE: true, MaxRetries: -1}
	case Stdio:
		cmd := exec.CommandContext(ctx, config.Command, config.Args...)
		cmd.Env = processEnvironment(secrets)
		run, err := process.Start(cmd)
		if err != nil {
			return err
		}
		pipes := &stdioPipes{run: run}
		defer pipes.Close()
		transport = &mcp.IOTransport{Reader: pipes, Writer: pipes}
	default:
		return ErrInput
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "yqm-bot", Version: "1"}, nil)
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return err
	}
	defer session.Close()
	return use(session)
}

// declarations 拒绝重名和异常声明，仅允许前两百个完整工具进入策略。
func declarations(ctx context.Context, session *mcp.ClientSession, check *Check) (map[string]*mcp.Tool, error) {
	out := map[string]*mcp.Tool{}
	check.Digests = map[string]string{}
	if session.InitializeResult().Capabilities.Tools == nil {
		return out, nil
	}
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, err
		}
		if len(out) >= 200 {
			check.Truncated = true
			break
		}
		if tool == nil || tool.Name == "" || len(tool.Name) > 256 || out[tool.Name] != nil || tool.InputSchema == nil {
			return nil, ErrInput
		}
		check.Tools = append(check.Tools, tool.Name)
		check.Digests[tool.Name] = policy.Digest(tool)
		out[tool.Name] = tool
	}
	return out, nil
}

// authenticatedHTTP 在明确选定的地址上附加认证头，跨地址重定向在客户端禁用。
type authenticatedHTTP struct {
	// scope 限制 SDK 的会话级请求，不允许其脱离主动检查的生命周期。
	scope context.Context
	// next 是检查请求专用的 HTTP 客户端传输。
	next http.RoundTripper
	// values 是目标记录保存的认证头。
	values map[string]string
	// refused 跟踪上游是否要求重新授权。
	refused *atomic.Bool
}

// RoundTrip 复制请求后附加凭据，记录授权拒绝供调用方展示。
func (a *authenticatedHTTP) RoundTrip(request *http.Request) (*http.Response, error) {
	// SDK 的探测与清理可使用自己的会话上下文，确保浏览器取消时一并停止。
	ctx, cancel := context.WithCancel(request.Context())
	stop := context.AfterFunc(a.scope, cancel)
	finish := func() {
		stop()
		cancel()
	}
	if a.scope.Err() != nil {
		finish()
		return nil, a.scope.Err()
	}
	cloned := request.Clone(ctx)
	for key, value := range a.values {
		cloned.Header.Set(key, value)
	}
	response, err := a.next.RoundTrip(cloned)
	if err != nil {
		finish()
		return nil, err
	}
	response.Body = &checkedBody{ReadCloser: http.MaxBytesReader(nil, response.Body, 8<<20), finish: finish}
	if request.Method == http.MethodPost && (response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden) {
		a.refused.Store(true)
	}
	return response, nil
}

// checkedBody 连接一次 HTTP 响应的读取上限与上下文清理。
type checkedBody struct {
	// ReadCloser 是具有响应体上限的原始 HTTP 响应流。
	io.ReadCloser
	// finish 解除主动检查监听并取消本请求。
	finish func()
}

// Close 关闭响应流及其主动检查监控。
func (b *checkedBody) Close() error {
	defer b.finish()
	return b.ReadCloser.Close()
}

// stdioPipes 适配受管进程的协议输入输出，共用一次关闭和进程树回收。
type stdioPipes struct {
	// run 持有独立的程序管道与跨平台回收入口。
	run process.Process
	// once 处理 MCP session 与早期握手失败共用清理的情况。
	once sync.Once
}

// Read 从子进程标准输出获取 MCP 消息。
func (p *stdioPipes) Read(b []byte) (int, error) { return p.run.Output.Read(b) }

// Write 将 MCP 请求发送至子进程标准输入。
func (p *stdioPipes) Write(b []byte) (int, error) { return p.run.Input.Write(b) }

// Close 关闭管道并回收本轮进程树。
func (p *stdioPipes) Close() error { p.once.Do(p.run.Stop); return nil }

var _ io.ReadWriteCloser = (*stdioPipes)(nil)

// processEnvironment 只继承基础运行环境，避免把其他服务的令牌或模型密钥传给本地 MCP。
func processEnvironment(secrets map[string]string) []string {
	keys := []string{"PATH", "HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "SYSTEMROOT", "WINDIR", "TEMP", "TMP", "TMPDIR", "LANG", "LC_ALL"}
	result := make([]string, 0, len(keys)+len(secrets))
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			result = append(result, key+"="+value)
		}
	}
	for key, value := range secrets {
		result = append(result, strings.Join([]string{key, value}, "="))
	}
	return result
}
