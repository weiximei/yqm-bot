package adapter

import (
	"encoding/json"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// piUsageTotal 累计当前独立 Pi RPC 进程已报告的助手消息用量。
type piUsageTotal struct {
	// value 以统一口径保存输入（含缓存读取、写入）和输出。
	value ai.Usage
	// reported 表示至少一条消息报告了有效的 Token 数。
	reported bool
	// costMissing 表示至少一条已结算消息缺少明确的工具费用。
	costMissing bool
}

// add 从已经确认是助手的消息中解析用量，忽略缺失或格式无效的可选字段。
func (total *piUsageTotal) add(raw json.RawMessage) {
	var message struct {
		Usage *struct {
			Input      *int64 `json:"input"`
			Output     *int64 `json:"output"`
			CacheRead  *int64 `json:"cacheRead"`
			CacheWrite *int64 `json:"cacheWrite"`
			Cost       struct {
				Total *float64 `json:"total"`
			} `json:"cost"`
		} `json:"usage"`
	}
	if json.Unmarshal(raw, &message) != nil || message.Usage == nil {
		total.costMissing = true
		return
	}
	usage := message.Usage
	if usage.Input == nil || usage.Output == nil ||
		!validPiTokens(usage.Input) || !validPiTokens(usage.Output) ||
		!validPiTokens(usage.CacheRead) || !validPiTokens(usage.CacheWrite) {
		total.costMissing = true
		return
	}
	total.reported = true
	total.value.Input += *usage.Input
	total.value.Output += *usage.Output
	if usage.CacheRead != nil {
		total.value.Input += *usage.CacheRead
		if total.value.Cached == nil {
			total.value.Cached = new(int64)
		}
		*total.value.Cached += *usage.CacheRead
	}
	if usage.CacheWrite != nil {
		total.value.Input += *usage.CacheWrite
	}
	report := ai.Usage{CostUSD: usage.Cost.Total}
	if report.CostMicroUSD() == nil {
		total.costMissing = true
		return
	}
	if total.value.CostUSD == nil {
		total.value.CostUSD = new(float64)
	}
	*total.value.CostUSD += *usage.Cost.Total
}

// result 返回所有已收到的有效 Token，并只在费用报告完整时携带金额。
func (total piUsageTotal) result() *ai.Usage {
	if !total.reported {
		return nil
	}
	if total.costMissing {
		total.value.CostUSD = nil
	}
	return &total.value
}

// validPiTokens 约束单消息计量，空值只在调用方允许省略时使用。
func validPiTokens(value *int64) bool {
	return value == nil || (*value >= 0 && *value <= 1_000_000_000)
}
