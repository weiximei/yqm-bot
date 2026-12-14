package adapter

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/google/uuid"
)

// LoginState 是原生 CLI 登录从启动到复查的有限状态。
type LoginState string

const (
	// LoginPending 等待用户在官方界面完成授权。
	LoginPending LoginState = "pending"
	// LoginConfirmed 表示 CLI 已重新确认登录。
	LoginConfirmed LoginState = "confirmed"
	// LoginFailed 表示 CLI 未完成或当前无法确认。
	LoginFailed LoginState = "failed"
	// LoginCancelled 表示本机登录任务已取消。
	LoginCancelled LoginState = "cancelled"
)

// LoginView 提供本机授权的最小投影，不回传命令输出和账户信息。
type LoginView struct {
	// ID 是此次操作的不可预测标识。
	ID string `json:"id"`
	// State 决定前端是否继续等待。
	State LoginState `json:"state"`
	// URL 是工具打印的官方 HTTPS 链接，仅等待时有值。
	URL string `json:"url"`
	// Code 是 Codex 设备码，用户仅在 Codex 官方页面输入。
	Code string `json:"code"`
}

// ErrToolAuthBusy 表示同品牌正在改变本机共享登录。
var ErrToolAuthBusy = errors.New("此工具正在处理登录，请先取消或等待完成")

// ErrToolAuthUnsupported 表示此配置无法使用常规原生账号管理入口。
var ErrToolAuthUnsupported = errors.New("请通过原生工具或环境变量管理此连接的认证")

// ErrToolAuthMissing 表示登录任务已经结束、回收或不存在。
var ErrToolAuthMissing = errors.New("登录任务不存在，请重新开始")

// authJob 持有固定 CLI 授权任务、短期公开状态和进程取消。
type authJob struct {
	// view 和 cancel 由所属 ToolAuth 的互斥锁保护。
	view LoginView
	// profile 是操作所绑定的命名连接身份。旧品牌入口使用空值。
	profile string
	cancel  context.CancelFunc
}

// ToolAuth 协调每个本机品牌的共享认证；每个品牌最多一个登录或退出任务。
type ToolAuth struct {
	// mu 保护下列状态和进程注册。
	mu sync.Mutex
	// jobs 按品牌最多保留一个任务结果。
	jobs map[ai.Provider]*authJob
	// exiting 标记已经受理的退出登录动作。
	exiting map[ai.Provider]bool
	// done 等待进程和诊断退出后再关闭服务。
	done sync.WaitGroup
	// closed 禁止服务关闭后启动新任务。
	closed bool
}

// NewToolAuth 创建一次应用生命周期内共用的本机授权协调器。
//
//	auth := adapter.NewToolAuth()
//	defer auth.Close()
func NewToolAuth() *ToolAuth {
	return &ToolAuth{jobs: make(map[ai.Provider]*authJob), exiting: make(map[ai.Provider]bool)}
}

// authTool 将原生品牌映射为固定的登录和退出命令。环境密钥的认证由配置方管理。
func authTool(model ai.Model, provider ai.Provider) (*acpModel, []string, []string, error) {
	local := toolAccountModel(model)
	if local == nil || local.tool == "" {
		return nil, nil, nil, ErrToolAuthUnsupported
	}
	env := local.environment()
	switch provider {
	case ai.ProviderCodex:
		if local.brand == acpCodex && configuredValue(env, "OPENAI_API_KEY") == "" {
			return local, []string{"login", "--device-auth"}, []string{"logout"}, nil
		}
	case ai.ProviderClaude:
		if local.brand == acpClaude && !hasClaudeAuth(env) {
			return local, []string{"auth", "login"}, []string{"auth", "logout"}, nil
		}
	}
	return nil, nil, nil, ErrToolAuthUnsupported
}

// toolAccountModel 从执行策略提取原生账号操作所需的只读路径与环境。
func toolAccountModel(model ai.Model) *acpModel {
	switch local := model.(type) {
	case *acpModel:
		return local
	case *codexAppServer:
		return &acpModel{brand: acpCodex, tool: local.tool, profileEnvironment: local.environment}
	case *sdkModel:
		if local.provider == ai.ProviderClaude {
			return &acpModel{brand: acpClaude, tool: local.native, profileEnvironment: local.environment}
		}
	}
	return nil
}

// configuredValue 在工具实际进程环境中查找指定变量。
func configuredValue(env []string, key string) string {
	for _, item := range env {
		name, value, _ := strings.Cut(item, "=")
		if strings.EqualFold(name, key) {
			return value
		}
	}
	return ""
}

// authProfile 返回请求绑定的连接。旧品牌入口可省略。
func authProfile(profiles []string) string {
	if len(profiles) == 0 {
		return ""
	}
	return profiles[0]
}

// Start 启动固定原生工具的授权，成功与否由完成后的 CLI 状态判断。
func (auth *ToolAuth) Start(model ai.Model, provider ai.Provider, id string, profiles ...string) (LoginView, error) {
	parsed, err := uuid.Parse(id)
	if err != nil || parsed.String() != id {
		return LoginView{}, ErrToolAuthMissing
	}
	local, args, _, err := authTool(model, provider)
	if err != nil {
		return LoginView{}, err
	}
	auth.mu.Lock()
	defer auth.mu.Unlock()
	if auth.closed || auth.exiting[provider] {
		return LoginView{}, ErrToolAuthBusy
	}
	if current := auth.jobs[provider]; current != nil && current.cancel != nil {
		if current.view.ID == id && current.profile == authProfile(profiles) {
			return current.view, nil
		}
		return LoginView{}, ErrToolAuthBusy
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	job := &authJob{view: LoginView{ID: id, State: LoginPending}, cancel: cancel, profile: authProfile(profiles)}
	auth.jobs[provider] = job
	auth.done.Go(func() { auth.run(ctx, provider, job, local, args) })
	return job.view, nil
}

// State 返回当前品牌与操作 ID 匹配的同一任务快照。
func (auth *ToolAuth) State(provider ai.Provider, id string, profiles ...string) (LoginView, error) {
	auth.mu.Lock()
	defer auth.mu.Unlock()
	job := auth.jobs[provider]
	if job == nil || job.view.ID != id || job.profile != authProfile(profiles) {
		return LoginView{}, ErrToolAuthMissing
	}
	return job.view, nil
}

// Cancel 停止本机等待，清除所有短期授权信息。CLI 认证由官方回调自行完成。
func (auth *ToolAuth) Cancel(provider ai.Provider, id string, profiles ...string) (LoginView, error) {
	auth.mu.Lock()
	defer auth.mu.Unlock()
	job := auth.jobs[provider]
	if job == nil || job.view.ID != id || job.profile != authProfile(profiles) {
		return LoginView{}, ErrToolAuthMissing
	}
	if job.cancel != nil && job.view.State == LoginPending {
		job.view = LoginView{ID: id, State: LoginCancelled}
		job.cancel()
	}
	return job.view, nil
}

// Logout 执行明确确认的本机退出并复查，使用同一品牌锁防止与登录竞争。
func (auth *ToolAuth) Logout(ctx context.Context, model ai.Model, provider ai.Provider) (DiagnosticView, error) {
	local, _, args, err := authTool(model, provider)
	if err != nil {
		return DiagnosticView{}, err
	}
	auth.mu.Lock()
	job := auth.jobs[provider]
	if auth.closed || auth.exiting[provider] || (job != nil && job.cancel != nil) {
		auth.mu.Unlock()
		return DiagnosticView{}, ErrToolAuthBusy
	}
	auth.exiting[provider] = true
	auth.done.Add(1)
	auth.mu.Unlock()
	defer func() {
		auth.mu.Lock()
		delete(auth.exiting, provider)
		auth.mu.Unlock()
		auth.done.Done()
	}()
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if _, err := RunLocalProbe(ctx, diagnosticCommand(local, local.tool, args...)); err != nil {
		return DiagnosticView{}, errors.New("CLI 退出登录失败")
	}
	view := Check(ctx, local)
	if view.Status != DiagnosticSignedOut {
		return view, errors.New("CLI 未确认已退出，请重新检查")
	}
	return view, nil
}

// Close 停止尚未完成的登录并等待本服务持有的进程退出。
func (auth *ToolAuth) Close() {
	auth.mu.Lock()
	auth.closed = true
	for _, job := range auth.jobs {
		if job.cancel != nil {
			job.cancel()
		}
	}
	auth.mu.Unlock()
	auth.done.Wait()
}

// run 执行原生工具命令，确认真实状态后清理链接、设备码和进程。
func (auth *ToolAuth) run(ctx context.Context, provider ai.Provider, job *authJob, local *acpModel, args []string) {
	state := LoginFailed
	if verified := Check(ctx, local); verified.Version != "" && verified.Status != DiagnosticConfigured {
		cmd := diagnosticCommand(local, local.tool, args...)
		output := &authOutput{receive: func(part string) {
			link, code := extractLogin(provider, part)
			auth.mu.Lock()
			defer auth.mu.Unlock()
			if job.view.State != LoginPending {
				return
			}
			if link != "" {
				job.view.URL = link
			}
			if code != "" {
				job.view.Code = code
			}
		}}
		if err := runToolOutput(ctx, cmd, output); err == nil && Check(ctx, local).Status == DiagnosticAuthenticated {
			state = LoginConfirmed
		}
	}
	auth.mu.Lock()
	defer auth.mu.Unlock()
	job.cancel()
	job.cancel = nil
	if job.view.State == LoginPending {
		job.view = LoginView{ID: job.view.ID, State: state}
	}
}

// authOutput 在单一合并管道中仅保留末尾片段，处理被拆分的行。
type authOutput struct {
	// partial 是未结束的一行，不超过 8 KiB。
	partial string
	// receive 仅接收完整行，不记录工具输出。
	receive func(string)
}

// Write 处理新输出并把暂存大小控制在固定范围内。
func (output *authOutput) Write(data []byte) (int, error) {
	text := output.partial + string(data)
	before, after, complete := strings.Cut(text, "\n")
	for complete {
		if len(before) <= 8192 {
			output.receive(before)
		}
		before, after, complete = strings.Cut(after, "\n")
	}
	output.partial = before[max(0, len(before)-8192):]
	return len(data), nil
}

// toolLoginURL、toolDeviceCode 和 terminalEscape 只用于从 CLI 输出提取有限登录字段。
var (
	toolLoginURL   = regexp.MustCompile(`https://[^\s<>"']+`)
	toolDeviceCode = regexp.MustCompile(`\b[A-Z0-9]{4}-[A-Z0-9]{4}\b`)
	terminalEscape = regexp.MustCompile("\\x1b\\[[0-9;]*[A-Za-z]")
)

// extractLogin 验证品牌对应的官方 URL，并只接收 Codex 的设备显示码。
func extractLogin(provider ai.Provider, text string) (link, code string) {
	text = terminalEscape.ReplaceAllString(text, "")
	for _, candidate := range toolLoginURL.FindAllString(text, -1) {
		value, err := url.Parse(strings.TrimRight(candidate, "),."))
		if err != nil || value.User != nil || value.Port() != "" {
			continue
		}
		host := strings.ToLower(value.Hostname())
		switch provider {
		case ai.ProviderCodex:
			if host == "auth.openai.com" && value.Path == "/codex/device" {
				link = value.String()
			}
		case ai.ProviderClaude:
			if (host == "claude.ai" || host == "console.anthropic.com" || host == "platform.claude.com" || host == "claude.com") && strings.Contains(value.Path, "oauth") {
				link = value.String()
			}
		}
	}
	if provider == ai.ProviderCodex {
		code = toolDeviceCode.FindString(text)
	}
	return link, code
}
