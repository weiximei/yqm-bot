package usage

import (
	"context"
	"time"
	_ "time/tzdata"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/feedback"
)

// UsageReportPageSize 限制一次返回的会话明细行数。
const UsageReportPageSize = 50

// UsageReportQuery 是日期、工作台、工具及会话分页查询。
type UsageReportQuery struct {
	// Days 为包含今天在内的 7 或 30 个当地日历日。
	Days int
	// Zone 是浏览器 IANA 时区，空值使用服务时区。
	Zone string
	// Source 为 Bot、Agent 或空（全部入口）。
	Source UsageSource
	// CLI 为品牌、目录工具或空（全部工具）。
	CLI ai.CatalogID
	// Page 从 1 开始，0 使用第一页。
	Page int
}

// UsageTotals 汇总筛选范围内已知的计量。
type UsageTotals struct {
	// Acknowledgements 是调用总数中的受理表达次数。
	Acknowledgements int64 `json:"ack,omitempty"`
	// Milestones 是调用总数中的阶段表达次数。
	Milestones int64 `json:"milestone,omitempty"`
	// Runs 是已记录的请求数。
	Runs int64 `json:"runs"`
	// InputTokens 是已上报的输入总量，包含已知缓存。
	InputTokens *int64 `json:"inputTokens"`
	// OutputTokens 是已上报的输出总量。
	OutputTokens *int64 `json:"outputTokens"`
	// CachedTokens 是已上报的缓存读取量。
	CachedTokens *int64 `json:"cachedTokens"`
	// CostMicroUSD 是已上报金额，单位为百万分之一美元。
	CostMicroUSD *int64 `json:"costMicroUsd"`
	// TokenReports 是上报任一 Token 指标的请求数。
	TokenReports int64 `json:"tokenReports"`
	// CostReports 是有明确金额的请求数，包括零金额。
	CostReports int64 `json:"costReports"`
}

// UsageCLITotal 保存工具在整个区间或某日的合计。
type UsageCLITotal struct {
	// CLI 是品牌或外部工具目录身份。
	CLI ai.CatalogID `json:"cli"`
	UsageTotals
}

// UsageDay 保存当地日历日及对应工具分段，包含没有调用的日期。
type UsageDay struct {
	// Date 是当地日期 YYYY-MM-DD。
	Date string `json:"date"`
	// CLIs 是当日有调用的工具。
	CLIs []UsageCLITotal `json:"clis"`
	UsageTotals
}

// UsageSession 汇总当前筛选内的一个 Bot 或 Agent 会话。
type UsageSession struct {
	// ID 是本机会话稳定身份。
	ID string `json:"id"`
	// Title 是会话显示名称。
	Title string `json:"title"`
	// Source 是会话所属工作台。
	Source UsageSource `json:"source"`
	// CLIs 是会话在当前筛选内使用的工具。
	CLIs []ai.CatalogID `json:"clis"`
	UsageTotals
}

// UsageReport 返回由同一 SQLite 快照生成的总览、日序列和会话明细。
type UsageReport struct {
	// Sessions 是筛选范围内去重会话数。
	Sessions int `json:"sessions"`
	// BotSessions 是 Bot 单聊和群聊的会话数。
	BotSessions int `json:"botSessions"`
	// AgentSessions 是独立 Agent 会话数。
	AgentSessions int `json:"agentSessions"`
	// CostSessions 是至少有一笔明确费用报告的会话数。
	CostSessions int `json:"costSessions"`
	// CLIs 是当前入口及时间范围内可选的工具。
	CLIs []ai.CatalogID `json:"clis"`
	// Providers 为应用全部筛选后的分工具合计。
	Providers []UsageCLITotal `json:"providers"`
	// Dates 为升序且连续的当地日期。
	Dates []UsageDay `json:"dates"`
	// Rows 为按最近调用倒序的会话分页。
	Rows []UsageSession `json:"rows"`
	// Page 为实际页码，超出后落在最后一页。
	Page int `json:"page"`
	// PageSize 为一页最大的会话数。
	PageSize int `json:"pageSize"`
	UsageTotals
}

// UsageReport 按当地日期查询用量，支持入口、CLI 和会话分页。
//
//	report, err := service.UsageReport(ctx, usage.UsageReportQuery{Days: 30})
func (service *Service) UsageReport(ctx context.Context, query UsageReportQuery) (UsageReport, error) {
	return service.usageReport(ctx, query, time.Now())
}

// usageReport 使用可注入时刻生成包含今天的连续日期窗。
func (service *Service) usageReport(ctx context.Context, query UsageReportQuery, now time.Time) (UsageReport, error) {
	if (query.Days != 7 && query.Days != 30) || len(query.Zone) > 80 || query.Page < 0 ||
		(query.Source != "" && query.Source != UsageBot && query.Source != UsageAgent) ||
		(query.CLI != "" && !validUsageCLI(query.CLI)) {
		return UsageReport{}, conversation.ErrInput
	}
	if query.Zone != "" {
		location, err := time.LoadLocation(query.Zone)
		if err != nil {
			return UsageReport{}, conversation.ErrInput
		}
		now = now.In(location)
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	first := today.AddDate(0, 0, 1-query.Days)
	report := UsageReport{CLIs: []ai.CatalogID{}, Providers: []UsageCLITotal{}, Dates: make([]UsageDay, query.Days), PageSize: UsageReportPageSize}
	index := make(map[string]int, query.Days)
	for i := range report.Dates {
		date := first.AddDate(0, 0, i).Format(time.DateOnly)
		report.Dates[i] = UsageDay{Date: date, CLIs: []UsageCLITotal{}}
		index[date] = i
	}
	// 同一数据库可保存两个工作台使用相同 UUID 的会话，入口参与去重。
	type sessionKey struct {
		source UsageSource
		id     string
	}
	sessions := make(map[sessionKey]int)
	order := make([]UsageSession, 0)
	err := service.repository.readUsageReceipts(ctx, first.UnixMilli(), now.UnixMilli(), query.Source, func(item usageReceipt) {
		report.CLIs = appendUsageCLI(report.CLIs, item.cli)
		if query.CLI != "" && query.CLI != item.cli {
			return
		}
		report.UsageTotals.add(item)
		report.Providers = addCLITotal(report.Providers, item)
		day := &report.Dates[index[time.UnixMilli(item.at).In(now.Location()).Format(time.DateOnly)]]
		day.UsageTotals.add(item)
		day.CLIs = addCLITotal(day.CLIs, item)
		key := sessionKey{item.source, item.sessionID}
		pos, existing := sessions[key]
		if !existing {
			pos = len(order)
			sessions[key] = pos
			order = append(order, UsageSession{ID: item.sessionID, Title: item.title, Source: item.source})
			if item.source == UsageBot {
				report.BotSessions++
			} else {
				report.AgentSessions++
			}
		}
		row := &order[pos]
		if row.CostReports == 0 && item.cost != nil {
			report.CostSessions++
		}
		row.UsageTotals.add(item)
		row.CLIs = appendUsageCLI(row.CLIs, item.cli)
	})
	if err != nil {
		return UsageReport{}, err
	}
	report.Sessions = len(order)
	report.Page = min(max(1, query.Page), max(1, (len(order)+UsageReportPageSize-1)/UsageReportPageSize))
	start := (report.Page - 1) * UsageReportPageSize
	report.Rows = order[start:min(start+UsageReportPageSize, len(order))]
	return report, nil
}

// validUsageCLI 只认可已定义的厂商和目录身份。
func validUsageCLI(cli ai.CatalogID) bool {
	if ai.ValidProvider(ai.Provider(cli)) {
		return true
	}
	_, known := ai.FindCatalogTool(cli)
	return known
}

// appendUsageCLI 按首次出现的顺序对工具身份去重。
func appendUsageCLI(values []ai.CatalogID, cli ai.CatalogID) []ai.CatalogID {
	for _, value := range values {
		if value == cli {
			return values
		}
	}
	return append(values, cli)
}

// addCLITotal 在有界工具集合中累计同一工具的用量。
func addCLITotal(groups []UsageCLITotal, item usageReceipt) []UsageCLITotal {
	for i := range groups {
		if groups[i].CLI == item.cli {
			groups[i].UsageTotals.add(item)
			return groups
		}
	}
	group := UsageCLITotal{CLI: item.cli}
	group.UsageTotals.add(item)
	return append(groups, group)
}

// add 只累加有报告的计量，空值继续表示未知。
func (totals *UsageTotals) add(item usageReceipt) {
	totals.Runs++
	switch item.purpose {
	case feedback.Ack:
		totals.Acknowledgements++
	case feedback.MilestonePurpose:
		totals.Milestones++
	}
	if item.input != nil || item.output != nil || item.cached != nil {
		totals.TokenReports++
	}
	if item.cost != nil {
		totals.CostReports++
	}
	addUsageValue(&totals.InputTokens, item.input)
	addUsageValue(&totals.OutputTokens, item.output)
	addUsageValue(&totals.CachedTokens, item.cached)
	addUsageValue(&totals.CostMicroUSD, item.cost)
}

// addUsageValue 累加同一单位的可空指标。
func addUsageValue(total **int64, value *int64) {
	if value == nil {
		return
	}
	if *total == nil {
		*total = new(int64)
	}
	**total += *value
}
