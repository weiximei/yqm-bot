// Package insights 只处理同一项目已核验的关系、提醒和逐次评价，输入由 memory 服务过滤。
// 不保留视图状态或访问模型。周界使用服务端本地日历，非法周返回 false。
//
// start, ok := insights.Monday("2026-W50")
package insights

import (
	"fmt"
	"slices"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/retrieval"
)

// Action 限定用户可以写入的动作。
type Action string

const (
	// Configure 配置项目提醒。
	Configure Action = "configure"
	// Snooze 暂缓至明天。
	Snooze Action = "snooze"
	// Dismiss 忽略当前证据。
	Dismiss Action = "dismiss"
	// Reset 撤销暂缓或忽略。
	Reset Action = "reset"
	// Link 创建关联。
	Link Action = "link"
	// Reconfirm 确认新的内容。
	Reconfirm Action = "reconfirm"
	// Unlink 解除关系。
	Unlink Action = "unlink"
	// Rate 更新使用反馈。
	Rate Action = "rate"
	// Clear 撤销评价。
	Clear Action = "clear_rating"
)

// Rating 按使用记录保存当前评价，空为未评价。
type Rating string

const (
	// Helpful 本次有帮助。
	Helpful Rating = "helpful"
	// Negative 本次不适用。
	Negative Rating = "not_applicable"
)

// Kind 两种待办的稳定身份。
type Kind string

const (
	// Dispute 已暂停的项目检查。
	Dispute Kind = "check_disputed"
	// Skill 待审核流程。
	Skill Kind = "skill_ready"
)

// Relation 项目内人工关联，例外有方向。
type Relation string

const (
	// Related 相关。
	Related Relation = "related"
	// Exception 例外指向通则。
	Exception Relation = "exception_of"
)

// Metric 周报明细筛选。
type Metric string

const (
	// All 全部使用。
	All Metric = "all"
	// Rated 已评价。
	Rated Metric = "rated"
	// Useful 确认有用。
	Useful Metric = "helpful"
	// Unrated 未评价。
	Unrated Metric = "unrated"
	// Unsuitable 不适用。
	Unsuitable Metric = "unsuitable"
)

// Command 所有写入附预期修订和请求标识。
type Command struct {
	// RequestID UUID v4。
	RequestID string `json:"requestId"`
	// Scope 项目键。
	Scope string `json:"scope"`
	// Action 用户操作。
	Action Action `json:"action"`
	// ID 目标使用、待办或关联 ID。
	ID string `json:"id"`
	// Version 预期版本，初次为零。
	Version int `json:"version"`
	// Enabled 项目提醒开关。
	Enabled bool `json:"enabled"`
	// Rating 本次评价。
	Rating Rating `json:"rating"`
	// Relation 新建关联类型。
	Relation Relation `json:"relation"`
	// Source 来源记忆 ID。
	Source string `json:"source"`
	// Target 目标记忆 ID。
	Target string `json:"target"`
	// From 来源预期版本。
	From int `json:"from"`
	// To 目标预期版本。
	To int `json:"to"`
	// Evidence 处理时的可见证据修订。
	Evidence string `json:"evidence"`
}

// Edge 单跳知识关联，只在两端可见时返回。
type Edge struct {
	// ID 无序记忆对摘要。
	ID string `json:"id"`
	// Source 来源 ID。
	Source string `json:"source"`
	// Target 目标 ID。
	Target string `json:"target"`
	// From 确认时来源版本。
	From int `json:"from"`
	// To 确认时目标版本。
	To int `json:"to"`
	// Relation 业务方向。
	Relation Relation `json:"relation"`
	// Version 关系独立版本。
	Version int `json:"version"`
	// Title 对端当前标题。
	Title string `json:"title"`
	// Statement 对端当前可见陈述，查询时填充。
	Statement string `json:"statement,omitempty"`
	// Previous 此端和对端上次确认的陈述，仅需复核时返回。
	Previous []string `json:"previous,omitempty"`
	// Other 对端最新版本。
	Other int `json:"other"`
	// Stale 内容纠正后需要复核。
	Stale bool `json:"stale"`
}

// Use 还原一次确认发送和精确版本。
type Use struct {
	// ID 使用记录 ID。
	ID string `json:"id"`
	// Memory 记忆 ID。
	Memory string `json:"memory"`
	// Title 发送时名称。
	Title string `json:"title"`
	// Statement 发送时正文。
	Statement string `json:"statement"`
	// Origin 原任务引用。
	Origin string `json:"origin"`
	// Text 安全任务摘录。
	Text string `json:"text"`
	// At 登记毫秒。
	At int64 `json:"at"`
	// Reason 命中原因。
	Reason retrieval.Reason `json:"reason"`
	// Revision 发送时记忆版本。
	Revision int `json:"revision"`
	// Rating 最新评价。
	Rating Rating `json:"rating"`
	// Version 评价修订。
	Version int `json:"version"`
}

// Totals 同一项目同一周可见提供的统计。
type Totals struct {
	// Week ISO 周。
	Week string `json:"week"`
	// Tasks 收到记忆的任务数。
	Tasks int `json:"tasks"`
	// Count 提供数。
	Count int `json:"count"`
	// Rated 有评价数。
	Rated int `json:"rated"`
	// Useful 有帮助数。
	Useful int `json:"useful"`
}

// Check 按检查和原任务核验的明细。
type Check struct {
	// Origin 原始任务。
	Origin string `json:"origin"`
	// Name 完整检查名。
	Name string `json:"name"`
	// Failed 有真实失败。
	Failed bool `json:"failed"`
	// Questioned 用户质疑成功回执。
	Questioned bool `json:"questioned"`
	// At 证据登记毫秒。
	At int64 `json:"at"`
}

// Decision 仅控制项目对话展示。
type Decision struct {
	// Version 当前决定版本。
	Version int `json:"version"`
	// Until 本地暂缓截止毫秒。
	Until int64 `json:"until"`
	// Ignored 忽略的独立证据摘要。
	Ignored []string `json:"ignored"`
}

// Hidden 同证据重放或减少不再打扰，新独立证据解除忽略。
func (d Decision) Hidden(now time.Time, keys []string) bool {
	if d.Until > now.UnixMilli() {
		return true
	}
	for _, k := range keys {
		if !slices.Contains(d.Ignored, k) {
			return false
		}
	}
	return len(keys) > 0
}

// Week 服务端按登记时刻生成 ISO 周标识。
func Week(at time.Time) string { y, w := at.ISOWeek(); return fmt.Sprintf("%04d-W%02d", y, w) }

// Monday 使用一月四日所在周作为第一周，避免跨年混淆。
func Monday(raw string) (time.Time, bool) {
	var y, w int
	if _, err := fmt.Sscanf(raw, "%04d-W%02d", &y, &w); err != nil || y < 1970 || y > 9999 || w < 1 || w > 53 {
		return time.Time{}, false
	}
	d := time.Date(y, 1, 4, 0, 0, 0, 0, time.Local)
	d = d.AddDate(0, 0, 7*(w-1)-(int(d.Weekday())+6)%7)
	return d, Week(d) == raw
}

// Count 根据提供记录计算覆盖和帮助率的分子分母，不从任务成功推断有用。
func Count(week string, list []Use) Totals {
	t := Totals{Week: week, Count: len(list)}
	seen := map[string]bool{}
	for _, v := range list {
		seen[v.Origin] = true
		if v.Rating != "" {
			t.Rated++
		}
		if v.Rating == Helpful {
			t.Useful++
		}
	}
	t.Tasks = len(seen)
	return t
}
