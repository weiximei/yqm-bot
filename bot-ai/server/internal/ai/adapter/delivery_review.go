package adapter

import (
	"context"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// ReviewDelivery 在临时目录开启纯文本 ACP 请求，沿用文件访问限制且不给它授权入口。
func (m *acpModel) ReviewDelivery(ctx context.Context, input []ai.Text, delta func(string) error) error {
	model, err := ExecutionModel(m, ai.AccessRestricted)
	if err != nil {
		return err
	}
	return model.Stream(ctx, input, delta)
}

// ReviewDelivery 使用执行层禁用工具的 Pi RPC 快照完成独立交付复核。
func (m PiModel) ReviewDelivery(ctx context.Context, input []ai.Text, delta func(string) error) error {
	m.restricted = true
	return m.Stream(ctx, input, delta)
}
