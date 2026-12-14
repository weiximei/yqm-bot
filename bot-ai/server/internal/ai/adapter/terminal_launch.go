package adapter

import (
	"path/filepath"
	"strconv"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
)

const (
	// claudeAutoConnectIDE 是 Claude Code 新会话自动连接编辑器的开关。
	claudeAutoConnectIDE = "CLAUDE_CODE_AUTO_CONNECT_IDE"
	// claudeStandaloneTerminalSettings 在本次终端内覆盖设置文件的同名环境项。
	claudeStandaloneTerminalSettings = `{"env":{"` + claudeAutoConnectIDE + `":"false"}}`
)

// TerminalLaunch 从已保存的 CLI 策略、用户偏好和可选 Pi 运行时生成固定终端命令。
//
//	launch, err := adapter.TerminalLaunch(base, profile)
func TerminalLaunch(base ai.Model, config ai.ProfileLaunch, pi ...ai.PiRuntime) (terminal.Launch, error) {
	if config.Mode != ai.ModeACP {
		return terminal.Launch{}, terminal.ErrTerminalMissing
	}
	var program string
	var environment, args []string
	var err error
	if len(pi) > 0 && isPiRuntime(&pi[0]) {
		program = pi[0].Node
		args = piTerminalArgs(pi[0], config.Preferences)
		model := acpModel{profileEnvironment: config.Environment}
		environment = model.environment()
	} else {
		program, environment, err = terminalLaunch(base, config)
		if err != nil {
			return terminal.Launch{}, err
		}
		args, err = nativeArguments(config.Provider, config.Preferences)
		if err != nil {
			return terminal.Launch{}, err
		}
	}
	return terminal.Launch{Program: program, Args: args, Environment: environment}, nil
}

// CatalogLoginLaunch 使用目录的固定授权参数在临时目录启动已确认的程序入口。
//
//	launch, err := adapter.CatalogLoginLaunch(tool, program, environment)
func CatalogLoginLaunch(tool ai.CatalogTool, program ai.CatalogProgram, environment map[string]string) (terminal.Launch, error) {
	if tool.LoginHint == "" || tool.ID == ai.CatalogPi || program.Command == "" {
		return terminal.Launch{}, ai.ErrUnavailable
	}
	model := acpModel{profileEnvironment: environment, openCode: tool.ID == ai.CatalogOpenCode}
	var args []string
	if tool.Package != "" && len(program.Args) == len(tool.Args)+1 && filepath.IsAbs(program.Args[0]) {
		model.executable, model.entry = program.Command, program.Args[0]
		args = append(args, program.Args[0])
	}
	args = append(args, tool.LoginArgs...)
	return terminal.Launch{Program: program.Command, Args: args, Environment: model.environment()}, nil
}

// terminalLaunch 只允许已有原生终端策略的官方品牌；工作台普通消息继续走原路径。
func terminalLaunch(base ai.Model, config ai.ProfileLaunch) (string, []string, error) {
	var tool, variable string
	local := acpModel{profileEnvironment: config.Environment}
	switch config.Provider {
	case ai.ProviderCodex:
		tool, variable, local.brand = "codex", "YQM_CODEX_BIN", acpCodex
	case ai.ProviderClaude:
		tool, variable, local.brand = "claude", "YQM_CLAUDE_BIN", acpClaude
	case ai.ProviderGoogle:
		tool, variable, local.brand = "agy", "YQM_ANTIGRAVITY_BIN", acpGoogle
	default:
		return "", nil, ai.ErrUnavailable
	}
	path, err := nativeProfilePath(base, config.Command, variable, tool)
	if err != nil {
		return "", nil, ai.ErrUnavailable
	}
	env := local.environment()
	// 原生交互使用工具自带的权限和认证，去掉客户端专用注入值。
	filtered := make([]string, 0, len(env))
	for _, variable := range env {
		key, _, _ := strings.Cut(variable, "=")
		if config.Provider == ai.ProviderClaude && strings.EqualFold(key, claudeAutoConnectIDE) {
			continue
		}
		switch key {
		case "INITIAL_AGENT_MODE", "CODEX_CONFIG", "CODEX_PATH", "CLAUDE_AGENT_ACP_PROTOCOL":
		default:
			filtered = append(filtered, variable)
		}
	}
	if config.Provider == ai.ProviderClaude {
		// 新工作台终端采用独立上下文，仍可在需要时显式连接编辑器。
		filtered = append(filtered, claudeAutoConnectIDE+"=false")
	}
	return path, filtered, nil
}

// nativeArguments 将已保存的模型和预算转为原生工具接受的固定参数，保留各自的交互授权。
func nativeArguments(provider ai.Provider, preferences ai.Preferences) ([]string, error) {
	var args []string
	switch provider {
	case ai.ProviderCodex:
		args = []string{"--no-daemon", "--ask-for-approval", "on-request", "--sandbox", "workspace-write"}
		switch preferences.Effort {
		case ai.EffortDefault, ai.EffortNone, ai.EffortMinimal, ai.EffortLow, ai.EffortMedium, ai.EffortHigh, ai.EffortXHigh:
		default:
			return nil, ai.ErrUnsupportedOption
		}
		if preferences.Effort != "" {
			args = append(args, "-c", "model_reasoning_effort="+strconv.Quote(string(preferences.Effort)))
		}
	case ai.ProviderClaude, ai.ProviderGoogle:
		if provider == ai.ProviderClaude {
			args = []string{"--permission-mode", "default", "--settings", claudeStandaloneTerminalSettings}
		} else {
			args = []string{"--mode="}
		}
		switch preferences.Effort {
		case ai.EffortDefault, ai.EffortLow, ai.EffortMedium, ai.EffortHigh, ai.EffortXHigh, ai.EffortMax:
		default:
			return nil, ai.ErrUnsupportedOption
		}
		if preferences.Effort != "" {
			args = append(args, "--effort="+string(preferences.Effort))
		}
	default:
		return nil, ai.ErrUnavailable
	}
	if preferences.Model != "" {
		args = append(args, "--model="+preferences.Model)
	}
	return args, nil
}
