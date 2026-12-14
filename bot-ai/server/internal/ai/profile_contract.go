package ai

import (
	"errors"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// ProfileLaunch 是已授权且完成持久化校验的单连接启动配置。
type ProfileLaunch struct {
	// Provider 是枚举品牌，决定可选择的固定适配器。
	Provider Provider
	// Mode 是显式用户选择的协议，零值视为 ACP。
	Mode Mode
	// Command 是本机工具路径。空值复用对应品牌的已有工具。
	Command string
	// ManagedSDK 是 Go 安装的 Google SDK 虚拟环境 Python。空值表示尚未安装。
	ManagedSDK string
	// NativeRoot 是 Go 管理的工具侧会话目录，浏览器无权传入。
	NativeRoot string
	// Args 是外部 ACP 的有序参数，不经过 shell。
	Args []string
	// Environment 是此连接允许覆盖的变量，由 Go 解密。
	Environment map[string]string
	// Preferences 是已保存的模型和思考等级。
	Preferences Preferences
}

// ValidateProfileCommand 校验用户显式选择的程序。官方品牌限本机同名可执行程序。
func ValidateProfileCommand(provider Provider, mode Mode, command string) error {
	if command == "" {
		if provider == ProviderExternal {
			return errors.New("请选择外部 CLI 的绝对路径")
		}
		return nil
	}
	if !filepath.IsAbs(command) || len(command) > 4096 || strings.ContainsAny(command, "\r\n\x00") {
		return errors.New("请输入本机程序的绝对路径")
	}
	expected := map[Provider]string{ProviderCodex: "codex", ProviderClaude: "claude", ProviderGoogle: "agy"}[provider]
	program := strings.TrimSuffix(strings.ToLower(filepath.Base(command)), ".exe")
	matches := program == expected
	if provider == ProviderGoogle && mode == ModeSDK {
		matches = pythonName.MatchString(program)
	}
	if expected != "" && !matches {
		return errors.New("请选择与连接品牌匹配的原生程序")
	}
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(command), ".exe") {
		return errors.New("Windows 连接需要选择原生 .exe 文件")
	}
	return nil
}

// pythonName 仅接受原生 Python 的常规可执行文件名。
var pythonName = regexp.MustCompile(`^python(?:3(?:\.\d{1,2})?)?$`)

// ValidProfileMode 限定可以用于命名连接的品牌与执行方式组合。
func ValidProfileMode(provider Provider, mode Mode) bool {
	if !ValidProvider(provider) {
		return false
	}
	switch mode {
	case ModeACP:
		return true
	case ModeAppServer:
		return provider == ProviderCodex
	case ModeSDK:
		return provider == ProviderClaude || provider == ProviderGoogle
	default:
		return false
	}
}
