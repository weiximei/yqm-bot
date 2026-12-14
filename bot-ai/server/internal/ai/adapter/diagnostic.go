package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
)

// Diagnostic 是不会暴露外部程序输出或凭据的检查状态。
type Diagnostic string

const (
	// DiagnosticUnavailable 表示没有可识别的连接。
	DiagnosticUnavailable Diagnostic = "unavailable"
	// DiagnosticMissing 表示所需本机程序尚未安装或不存在。
	DiagnosticMissing Diagnostic = "missing"
	// DiagnosticConfigured 表示已配置，登录由工具在请求时验证。
	DiagnosticConfigured Diagnostic = "configured"
	// DiagnosticAuthenticated 表示工具确认已登录。
	DiagnosticAuthenticated Diagnostic = "authenticated"
	// DiagnosticSignedOut 表示工具明确报告未登录。
	DiagnosticSignedOut Diagnostic = "signed-out"
	// DiagnosticCheckFailed 表示命令失败、超时或未返回可辨识的状态。
	DiagnosticCheckFailed Diagnostic = "check-failed"
)

// DiagnosticView 是单次检查的公开快照。
type DiagnosticView struct {
	// Status 是可区分未安装、未登录、检查失败的业务状态。
	Status Diagnostic `json:"status"`
	// Version 是已解析的工具版本，工具未回报有效版本时为空。
	Version string `json:"version"`
	// CheckedAt 是 Go 完成本次检查时的 UTC 时间。
	CheckedAt time.Time `json:"checkedAt"`
}

// RunLocalProbe 执行调用方构造的固定探测命令，返回有界输出。取消时回收本次进程树。
//
//	output, err := adapter.RunLocalProbe(ctx, exec.Command(nodePath, "--version"))
func RunLocalProbe(ctx context.Context, cmd *exec.Cmd) (string, error) {
	var output localprogram.Output
	err := runToolOutput(ctx, cmd, &output)
	return output.String(), err
}

// runToolOutput 回收同一命令的进程树，stdout 和 stderr 合并到有界消费者。
func runToolOutput(ctx context.Context, cmd *exec.Cmd, output io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = output, output
	cmd.WaitDelay = time.Second
	process.PrepareGroup(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	stop, err := process.OwnGroup(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	stop = sync.OnceFunc(stop)
	defer stop()
	halt := context.AfterFunc(ctx, stop)
	defer halt()
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// Check 检查固定连接的程序版本和本机登录状态，兼容 HTTP 只报告已配置。
// 调用示例：view := adapter.Check(ctx, model)。
func Check(ctx context.Context, model ai.Model) (view DiagnosticView) {
	defer func() { view.CheckedAt = time.Now().UTC() }()
	if sdk, ok := model.(*sdkModel); ok {
		return checkSDK(ctx, sdk)
	}

	local, ok := model.(*acpModel)
	if app, native := model.(*codexAppServer); native {
		local, ok = &acpModel{tool: app.tool, brand: acpCodex, profileEnvironment: app.environment}, true
	}
	switch {
	case model == nil:
		view.Status = DiagnosticMissing
		return
	case !ok:
		view.Status = DiagnosticConfigured
		return
	}
	path := local.tool
	if local.brand == acpGoogle || local.brand == acpExternal {
		if local.entry != "" {
			view.Status = DiagnosticConfigured
			return
		}
		path = local.executable
	}
	if path == "" {
		view.Status = DiagnosticMissing
		return
	}
	deadline, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	output, err := RunLocalProbe(deadline, diagnosticCommand(local, path, "--version"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		view.Status = DiagnosticMissing
		return
	case err != nil:
		view.Status = DiagnosticCheckFailed
		return
	}
	view.Version = localprogram.VersionFromOutput(output)
	view.Status = DiagnosticCheckFailed
	if view.Version == "" {
		return
	}
	switch local.brand {
	case acpCodex:
		if local.profileEnvironment["OPENAI_API_KEY"] != "" {
			view.Status = DiagnosticConfigured
			return
		}
		output, err = RunLocalProbe(deadline, diagnosticCommand(local, path, "login", "status"))
		text := strings.ToLower(output)
		if strings.Contains(text, "not logged in") || strings.Contains(text, "not authenticated") || strings.Contains(text, "login required") {
			view.Status = DiagnosticSignedOut
		} else if err == nil && strings.Contains(text, "logged in") {
			view.Status = DiagnosticAuthenticated
		}
	case acpClaude:
		if hasClaudeAuth(local.environment()) {
			view.Status = DiagnosticConfigured
			return
		}
		output, err = RunLocalProbe(deadline, diagnosticCommand(local, path, "auth", "status", "--json"))
		view.Status = claudeAuthStatus(output, err)
	default:
		view.Status = DiagnosticConfigured
	}
	return
}

// diagnosticCommand 应用连接自己的环境，并避免向只读检查命令传入启动参数。
func diagnosticCommand(local *acpModel, path string, args ...string) *exec.Cmd {
	command := exec.Command(path, args...)
	command.Env = local.environment()
	return command
}

// hasClaudeAuth 判断当前有效进程环境是否已有显式认证。
func hasClaudeAuth(environment []string) bool {
	for _, item := range environment {
		name, value, _ := strings.Cut(item, "=")
		if value != "" && (name == "ANTHROPIC_API_KEY" || name == "ANTHROPIC_AUTH_TOKEN" || name == "CLAUDE_CODE_OAUTH_TOKEN") {
			return true
		}
	}
	return false
}

// claudeAuthStatus 只解释官方 JSON 的登录标记，其他字段不参与结果。
func claudeAuthStatus(output string, err error) Diagnostic {
	var value struct {
		LoggedIn *bool `json:"loggedIn"`
	}
	if json.Unmarshal([]byte(output), &value) != nil || value.LoggedIn == nil {
		return DiagnosticCheckFailed
	}
	if !*value.LoggedIn {
		return DiagnosticSignedOut
	}
	if err != nil {
		return DiagnosticCheckFailed
	}
	return DiagnosticAuthenticated
}

// checkSDK 检查已配置运行时的官方包版本和凭据配置状态。
func checkSDK(ctx context.Context, model *sdkModel) DiagnosticView {
	deadline, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	var command *exec.Cmd
	env := model.sdkEnvironment()
	switch model.provider {
	case ai.ProviderClaude:
		module := claudeSDKEntry()
		command = exec.Command(model.command, "--input-type=module", "-e",
			"import {readFileSync} from 'node:fs'; import {pathToFileURL} from 'node:url'; const p=pathToFileURL(process.argv[1]); await import(p.href); console.log(JSON.parse(readFileSync(new URL('package.json',p))).version);", "--", module)
	case ai.ProviderGoogle:
		command = exec.Command(model.command, "-I", "-c",
			"from google import antigravity; from importlib.metadata import version; print(version('google-antigravity'))")
	default:
		return DiagnosticView{Status: DiagnosticUnavailable}
	}
	command.Env = env
	output, err := RunLocalProbe(deadline, command)
	version := localprogram.VersionFromOutput(output)
	if err != nil || version == "" {
		return DiagnosticView{Status: DiagnosticCheckFailed}
	}
	status := DiagnosticConfigured
	if !sdkAuthConfigured(model.provider, env) {
		status = DiagnosticSignedOut
	}
	return DiagnosticView{Status: status, Version: version}
}
