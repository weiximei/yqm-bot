package ai

import "context"

// referenceKey 仅在同轮模型请求传递临时资料，不写入原消息。
type referenceKey struct{}

// Reference 由实际模型适配器在准备发送时调用。读取失败保持原文，确认函数只在协议确认后调用。
type Reference func(context.Context, []Text) ([]Text, func())

// WithReference 将本轮授权检查推迟到模型握手后，不改变系统指令和原生命令。
//
//	ctx = ai.WithReference(ctx, lookup)
func WithReference(ctx context.Context, lookup Reference) context.Context {
	return context.WithValue(ctx, referenceKey{}, lookup)
}

// ApplyReference 只操作临时副本，不支持附带资料的工具可直接跳过。
//
//	messages, confirm := ai.ApplyReference(ctx, messages)
func ApplyReference(ctx context.Context, messages []Text) ([]Text, func()) {
	if f, ok := ctx.Value(referenceKey{}).(Reference); ok {
		return f(ctx, messages)
	}
	return messages, func() {}
}
