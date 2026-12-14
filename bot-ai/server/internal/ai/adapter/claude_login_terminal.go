package adapter

import (
	"context"
	"errors"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/system"
)

// OpenClaudeLoginTerminal 在本机系统终端启动官方登录，授权码只交给原生 Claude 进程。
func (auth *ToolAuth) OpenClaudeLoginTerminal(ctx context.Context, model ai.Model) error {
	local, args, _, err := authTool(model, ai.ProviderClaude)
	if err != nil {
		return err
	}
	auth.mu.Lock()
	defer auth.mu.Unlock()
	job := auth.jobs[ai.ProviderClaude]
	if auth.closed || auth.exiting[ai.ProviderClaude] || (job != nil && job.cancel != nil) {
		return ErrToolAuthBusy
	}
	command, err := system.ClaudeLoginCommand(ctx, local.tool, args)
	if err != nil {
		return err
	}
	if err := command.Start(); err != nil {
		return errors.New("无法打开系统终端，请从本机终端运行 claude auth login")
	}
	// 系统终端拥有登录交互。只回收 launcher，Web 服务不管理它的 stdin 或认证数据。
	go func() { _ = command.Wait() }()
	return nil
}
