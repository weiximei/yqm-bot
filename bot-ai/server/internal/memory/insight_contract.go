package memory

import (
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/insights"
)

// InsightSection 按用户操作加载独立视图。
type InsightSection string

const (
	// OverviewSection 待办。
	OverviewSection InsightSection = "overview"
	// DetailSection 单项。
	DetailSection InsightSection = "detail"
	// GrowthSection 周报。
	GrowthSection InsightSection = "growth"
	// UsageSection 原会话使用记录。
	UsageSection InsightSection = "usage"
	// RelationSection 知识关联。
	RelationSection InsightSection = "relations"
)

// InsightSession 只允许普通 Bot 和 Agent 文字会话。
type InsightSession string

const (
	// AgentSession Agent 对话。
	AgentSession InsightSession = "agent"
	// BotSession 普通私聊。
	BotSession InsightSession = "bot"
)

// InsightQuery 本地视图查询，项目由会话解析或从设置目录选择。
type InsightQuery struct {
	// Section 视图。
	Section InsightSection `json:"section"`
	// Scope 项目范围。
	Scope string `json:"scope"`
	// Session 原会话 ID。
	Session string `json:"session"`
	// Kind 会话类型。
	Kind InsightSession `json:"kind"`
	// Turns 历史页一次查询多轮，仅返回本页有确认发送的计数。
	Turns []string `json:"turnIds"`
	// Turn 原始轮次 ID。
	Turn string `json:"turn"`
	// Memory 记忆 ID。
	Memory string `json:"memory"`
	// Week ISO 周。
	Week string `json:"week"`
	// Item 待办 ID。
	Item string `json:"item"`
	// Metric 周报筛选。
	Metric insights.Metric `json:"metric"`
	// All 用户展开会话列表，继续按会话核验权限。
	All bool `json:"all"`
	// After 上页游标。
	After string `json:"after"`
}

// Reminder 每种检查或流程一条待办。
type Reminder struct {
	// ID 事项 ID。
	ID string `json:"id"`
	// Owner 记忆或流程 ID。
	Owner string `json:"owner"`
	// Kind 待办分类。
	Kind insights.Kind `json:"kind"`
	// Title 摘要。
	Title string `json:"title"`
	// At 最新证据毫秒。
	At int64 `json:"at"`
	// Version 暂缓或忽略修订。
	Version int `json:"version"`
	// Hidden 当前对话内隐藏。
	Hidden bool `json:"hidden"`
	// Evidence 来源集合与版本摘要。
	Evidence string `json:"evidence"`
	// Reviews 已核验原始证据。
	Reviews []Review `json:"reviews"`
	// Entry 仅在待复核事项详情中返回当前记忆。
	Entry *Entry `json:"entry,omitempty"`
	// Keys 独立证据摘要，仅供服务内比对。
	Keys []string `json:"-"`
}

// InsightView 按需返回同一授权快照的明细。
type InsightView struct {
	// Scope 服务端确认的项目键。
	Scope string `json:"scope"`
	// Enabled 对话提示开关。
	Enabled bool `json:"enabled"`
	// Version 项目偏好版本。
	Version int `json:"version"`
	// Next 下一页游标。
	Next string `json:"next"`
	// Items 待办。
	Items []Reminder `json:"items"`
	// Edges 单跳关联。
	Edges []insights.Edge `json:"edges"`
	// Evidence 当前记忆可见佐证。
	Evidence []Review `json:"evidence"`
	// Counts 从已结算原任务 ID 到提供数，按页批量查询时返回。
	Counts map[string]int `json:"counts,omitempty"`
	// Uses 提供明细。
	Uses []insights.Use `json:"uses"`
	// CheckTotals 本周检查统计，独立于明细分页。
	CheckTotals []insights.CheckCount `json:"checkTotals"`
	// Checks 本周回执。
	Checks []insights.Check `json:"checks"`
	// Totals 本周计数。
	Totals insights.Totals `json:"totals"`
	// Previous 上周计数。
	Previous insights.Totals `json:"previous"`
	// Current 当前本地周。
	Current string `json:"current"`
	// At 数据截止毫秒。
	At int64 `json:"at"`
}
