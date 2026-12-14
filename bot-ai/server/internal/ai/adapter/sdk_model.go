package adapter

import (
	"context"
	_ "embed"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/localprogram"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
)

// claudeSDKBridge 是 Go 启动 Claude 官方 Node SDK 的受限文本入口。
//
//go:embed claude_sdk_bridge.mjs
var claudeSDKBridge string

// antigravitySDKBridge 是 Go 启动 Google 官方 Python SDK 的受限文本入口。
//
//go:embed antigravity_sdk_bridge.py
var antigravitySDKBridge string

// sdkModel 将官方 SDK 作为隔离的子进程执行策略，浏览器不接触运行时或凭据。
type sdkModel struct {
	// provider 是 SDK 所属品牌，决定进程环境、诊断以及提示构造。
	provider ai.Provider
	// command 是已解析的 Node 或虚拟环境 Python。
	command string
	// native 是 Claude 的实际原生程序；Google SDK 运行自带 harness。
	native string
	// nativeRoot 是 Go 管理的 SDK 工作目录根。
	nativeRoot string
	// args 是随应用发布的固定桥接入口和已确认的宿主程序。
	args []string
	// preferences 是当前用户明确保存的模型和思考等级。
	preferences ai.Preferences
	// environment 是此连接自己的解密环境。
	environment map[string]string
}

// Mode 返回固定的显式 SDK 协议。
func (m *sdkModel) Mode() ai.Mode { return ai.ModeSDK }

// Name 返回已保存的模型 ID，空串使用官方默认。
func (m *sdkModel) Name() string { return m.preferences.Model }

// WithPreferences 复制本轮的模型偏好，复用已授权的连接与只读运行策略。
func (m *sdkModel) WithPreferences(preferences ai.Preferences) ai.Model {
	next := *m
	if preferences.Model != "" {
		next.preferences.Model = preferences.Model
	}
	next.preferences.Effort = preferences.Effort
	return &next
}

// newSDKModel 构造仅使用服务所选路径的 SDK 子进程，封装厂商边界。
func newSDKModel(base ai.Model, launch ai.ProfileLaunch) (ai.Model, error) {
	result := &sdkModel{provider: launch.Provider, nativeRoot: launch.NativeRoot, environment: launch.Environment, preferences: launch.Preferences}
	switch launch.Provider {
	case ai.ProviderClaude:
		program, err := nativeProfilePath(base, launch.Command, "YQM_CLAUDE_BIN", "claude")
		if err != nil {
			return nil, ai.ErrUnavailable
		}
		node, err := localprogram.Find("node")
		module := claudeSDKEntry()
		if err != nil || module == "" {
			return nil, ai.ErrUnavailable
		}
		result.native, result.command = program, node
		result.args = []string{"--input-type=module", "-e", claudeSDKBridge, "--", module, program}
	case ai.ProviderGoogle:
		program := launch.Command
		if program == "" {
			program = launch.ManagedSDK
		}
		python, err := localprogram.Find(program)
		if err != nil || !filepath.IsAbs(python) {
			return nil, ai.ErrUnavailable
		}
		result.command = python
		result.args = []string{"-I", "-u", "-c", antigravitySDKBridge}
	default:
		return nil, ai.ErrUnavailable
	}
	return result, nil
}

// claudeSDKEntry 解析服务进程显式配置的官方 SDK 入口，配置缺失或无效时返回空路径。
func claudeSDKEntry() string {
	return localprogram.ConfiguredModule("YQM_CLAUDE_SDK_MODULE")
}

// sdkEnvironment 保留供应商认证所需环境，并防止 Node 或 Python 通过连接变量更换入口。
func (m *sdkModel) sdkEnvironment() []string {
	local := acpModel{profileEnvironment: m.environment}
	if m.provider == ai.ProviderClaude {
		local.brand = acpClaude
	}
	return slices.DeleteFunc(local.environment(), func(item string) bool {
		key, _, _ := strings.Cut(item, "=")
		key = strings.ToUpper(key)
		return key == "CLAUDE_CODE_OAUTH_TOKEN" || key == "ANTIGRAVITY_HARNESS_PATH" || strings.HasPrefix(key, "PYTHON")
	})
}

// Stream 只执行当前文本轮次，SDK 明确发送完成事件后才确认成功。
func (m *sdkModel) Stream(ctx context.Context, messages []ai.Text, delta func(string) error) error {
	_, err := m.StreamNative(ctx, messages, ai.NativeRun{}, delta)
	return err
}

// StreamNative 通过 Go 管理的桥接管道交互，保存工具确认的原生会话身份。
func (m *sdkModel) StreamNative(ctx context.Context, messages []ai.Text, run ai.NativeRun, delta func(string) error) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	environment := m.sdkEnvironment()
	if !sdkAuthConfigured(m.provider, environment) {
		return "", ai.ErrUnavailable
	}
	dir, release, err := nativeDirectory(m.nativeRoot, run.Scope, "yqm-sdk-session-")
	if err != nil {
		return "", ai.ErrUnavailable
	}
	defer release()
	command := exec.Command(m.command, m.args...)
	command.Dir, command.Env = dir, environment
	job, err := process.Start(command)
	if err != nil {
		return "", ai.ErrUnavailable
	}
	// context 关闭后，进程组及 stdout 全部回收，阻塞 I/O 随该轮清理。
	cleanup := sync.OnceFunc(job.Stop)
	stop := context.AfterFunc(ctx, cleanup)
	defer func() {
		stop()
		cleanup()
	}()
	prompt, instructions := nativePrompt(messages, run)
	request := map[string]any{"prompt": prompt, "instructions": instructions, "model": m.preferences.Model, "effort": string(m.preferences.Effort),
		"resume": run.Resume, "persistent": run.Scope != "", "interactive": run.Control != nil}
	encoder := json.NewEncoder(job.Input)
	if err := encoder.Encode(request); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", ai.ErrUpstream
	}
	return collectSDK(ctx, job, encoder, run, m.provider, delta)
}

// sdkAuthConfigured 判断本机 SDK 认证是否已配置，不读取外部或返回凭据值。
func sdkAuthConfigured(provider ai.Provider, env []string) bool {
	for _, item := range env {
		key, value, _ := strings.Cut(item, "=")
		if value == "" {
			continue
		}
		switch provider {
		case ai.ProviderClaude:
			if key == "ANTHROPIC_API_KEY" || key == "ANTHROPIC_AUTH_TOKEN" {
				return true
			}
		case ai.ProviderGoogle:
			if key == "GEMINI_API_KEY" {
				return true
			}
			if (key == "GOOGLE_GENAI_USE_VERTEXAI" || key == "GOOGLE_GENAI_USE_ENTERPRISE") &&
				(strings.EqualFold(value, "true") || value == "1") {
				return true
			}
		}
	}
	return false
}
