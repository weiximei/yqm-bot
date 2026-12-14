// Package adapter 构造和执行 AI 连接策略，统一处理协议、命名连接和工具诊断。
package adapter

import (
	"errors"
	"os"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// FromEnvironment 读取服务进程的 Codex CLI 连接。managed 可传工作台安装的路径。
// 旧 HTTP 配置按未配置处理，服务仍可启动并读取已有历史。
//
//	model, err := adapter.FromEnvironment()
//	if err == nil && model != nil { /* 将策略注入 Go 单聊服务 */ }
func FromEnvironment(managed ...string) (ai.Model, error) {
	switch ai.Mode(strings.TrimSpace(os.Getenv("YQM_CODEX_MODE"))) {
	case "", ai.ModeCLI, ai.ModeACP:
		return CodexACPFromEnvironment(managed...), nil
	case ai.ModeHTTP:
		return nil, nil
	case ai.ModeNativeCLI:
		return nil, errors.New("原生 CLI 入口已预留，当前 CLI 对话请使用 ACP")
	default:
		return nil, errors.New("YQM_CODEX_MODE 请使用 cli 或 acp")
	}
}
