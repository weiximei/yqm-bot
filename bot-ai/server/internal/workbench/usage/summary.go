package usage

import (
	"context"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// UsageSource 区分工作台任务来源。
type UsageSource string

const (
	// UsageBot 是 Bot 单聊及群成员的模型请求。
	UsageBot UsageSource = "bot"
	// UsageAgent 是独立的 ACP 任务。
	UsageAgent UsageSource = "agent"
)

// UsageEntry 为一条实际模型运行收据。未获取的计量字段返回 null。
type UsageEntry struct {
	// Source 是工作台入口。
	Source UsageSource `json:"source"`
	// Title 是 Bot 名或 Agent 会话标题。
	Title string `json:"title"`
	// Provider 是实际调用的工具品牌。
	Provider ai.Provider `json:"provider"`
	// State 是当前最终状态。
	State conversation.TurnState `json:"state"`
	// At 是本次请求的 Unix 毫秒。
	At int64 `json:"at"`
	// InputTokens 是实际已报告输入量，未上报时为空。
	InputTokens *int64 `json:"inputTokens"`
	// OutputTokens 是实际已报告输出量，未上报时为空。
	OutputTokens *int64 `json:"outputTokens"`
	// CachedTokens 是实际已报告缓存量，未上报时为空。
	CachedTokens *int64 `json:"cachedTokens"`
}

// UsageView 包含给定日期内的完整合计及最近明细。
type UsageView struct {
	// Runs 是日期范围内确已开始的请求次数。
	Runs int64 `json:"runs"`
	// Reported 是上报输入和输出 Token 的请求数。
	Reported int64 `json:"reported"`
	// InputTokens 是已上报的输入量汇总，无报告时为空。
	InputTokens *int64 `json:"inputTokens"`
	// OutputTokens 是已上报输出汇总，无报告时为空。
	OutputTokens *int64 `json:"outputTokens"`
	// CachedTokens 是已上报缓存汇总，无报告时为空。
	CachedTokens *int64 `json:"cachedTokens"`
	// Entries 按发生时间倒序列出最近 100 条实际请求。
	Entries []UsageEntry `json:"entries"`
}

// Usage 查询最近 7 或 30 天已发生的用量，不使用猜测的 Token 或价格。
//
//	view, err := service.Usage(ctx, 30)
func (service *Service) Usage(ctx context.Context, days int) (UsageView, error) {
	if days != 7 && days != 30 {
		return UsageView{Entries: []UsageEntry{}}, conversation.ErrInput
	}
	return service.repository.usage(ctx, time.Now().AddDate(0, 0, -days).UnixMilli())
}
