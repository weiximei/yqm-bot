package ai

import (
	"context"
	"math"
)

// Usage 是工具明确报告的 Token 与费用。可空字段未上报时为空。
type Usage struct {
	// Input 是输入 Token 数，含目标工具计入的上下文。
	Input int64 `json:"input_tokens"`
	// Output 是实际生成的输出 Token 数。
	Output int64 `json:"output_tokens"`
	// Cached 是输入中缓存读取的 Token 数，由工具报告。
	Cached *int64 `json:"cached_input_tokens"`
	// CostUSD 是工具明确上报的美元金额，未知时为空。
	CostUSD *float64 `json:"cost_usd"`
}

// CostMicroUSD 返回可持久化的百万分之一美元金额，无有效报告时返回空。
//
//	amount := usage.CostMicroUSD()
func (value *Usage) CostMicroUSD() *int64 {
	if value == nil || value.CostUSD == nil {
		return nil
	}
	usd := *value.CostUSD
	if math.IsNaN(usd) || usd < 0 || usd > 1_000_000 {
		return nil
	}
	amount := int64(math.Round(usd * 1_000_000))
	return &amount
}

// usageKey 将可选的用量收集对象绑定到一次模型调用。
type usageKey struct{}

// CaptureUsage 建立本次调用的可选用量收集器，模型流返回后读取。
//
//	streamCtx, usage := ai.CaptureUsage(ctx)
func CaptureUsage(ctx context.Context) (context.Context, **Usage) {
	var usage *Usage
	return context.WithValue(ctx, usageKey{}, &usage), &usage
}

// RecordUsage 保留可信非负数值，未上报时不写入虚构零值。
func RecordUsage(ctx context.Context, value *Usage) {
	if value == nil || value.Input < 0 || value.Output < 0 || value.Input > 1_000_000_000 || value.Output > 1_000_000_000 ||
		(value.Cached != nil && (*value.Cached < 0 || *value.Cached > 1_000_000_000)) {
		return
	}
	if target, ok := ctx.Value(usageKey{}).(**Usage); ok {
		*target = value
	}
}
