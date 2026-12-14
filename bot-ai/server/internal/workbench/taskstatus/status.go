// Package taskstatus 定义桌面任务面板的只读摘要契约。
package taskstatus

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// Source 是任务归属和工作台定位时使用的稳定标识。
type Source string

const (
	// Bot 指向 Bot 会话。
	Bot Source = "bot"
	// Agent 指向 Agent 会话或原生终端归档。
	Agent Source = "agent"
	// Testing 指向 AI 测试的运行报告。
	Testing Source = "testing"
)

// State 是各业务域向状态面板公开的任务阶段。
type State string

const (
	// Permission 表示正在等待用户授权。
	Permission State = "permission"
	// Input 表示正在等待用户回答或填写。
	Input State = "input"
	// Running 表示任务正在执行。
	Running State = "running"
	// Queued 表示任务已受理并在排队。
	Queued State = "queued"
	// Done 表示任务成功结算。
	Done State = "done"
	// Failed 表示任务失败或其前置条件未满足。
	Failed State = "failed"
	// Stopped 表示任务已取消或失去运行确认。
	Stopped State = "stopped"
)

// Task 是一条可以跳转的有界摘要，只包含显示和定位需要的数据。
type Task struct {
	// Source 标识所属工作台。
	Source Source `json:"source"`
	// State 来自实际任务或已确认的后台状态。
	State State `json:"state"`
	// ID 是 Bot 会话键或 Agent、测试运行 UUID。
	ID string `json:"id"`
	// Owner 是 Bot 或测试项目 UUID，Agent 不使用。
	Owner string `json:"owner,omitempty"`
	// Key 是用于区分同一会话不同轮次的任务身份。
	Key string `json:"key"`
	// Title 是任务名称或受限长度的标题。
	Title string `json:"title"`
	// Detail 是 Bot 名称或测试环境。空值由面板显示来源名。
	Detail string `json:"detail,omitempty"`
	// Brand 是已有的模型品牌或助手头像身份。
	Brand string `json:"brand,omitempty"`
	// Updated 是最后进度或终态确认的 Unix 毫秒。
	Updated int64 `json:"updated"`
	// Steps 是冻结计划中的步骤数，未提供时为零。
	Steps int `json:"steps,omitempty"`
	// Completed 是已结算的步骤数。
	Completed int `json:"completed,omitempty"`
}

// SourceLimit 控制每个来源返回的候选条数，活动项优先。
const SourceLimit = 32

// Sort 按待处理、运行中、最近结果排列，并在同组内按更新时间倒序。
//
//	taskstatus.Sort(tasks)
func Sort(tasks []Task) {
	for i := range tasks {
		tasks[i].Title = displayText(tasks[i].Title, 96)
		tasks[i].Detail = displayText(tasks[i].Detail, 80)
	}
	slices.SortFunc(tasks, func(a, b Task) int {
		return cmp.Or(cmp.Compare(priority(a.State), priority(b.State)),
			cmp.Compare(b.Updated, a.Updated), cmp.Compare(a.Key, b.Key))
	})
}

// priority 在同一可操作类别内保留时间排序。
func priority(state State) int {
	switch state {
	case Permission, Input:
		return 0
	case Running, Queued:
		return 1
	default:
		return 2
	}
}

// displayText 规范化来自任务名称的换行与控制字符，避免展开大段命令或正文。
func displayText(value string, limit int) string {
	runes := []rune(strings.Join(strings.FieldsFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	}), " "))
	if len(runes) > limit {
		return string(runes[:limit-1]) + "…"
	}
	return string(runes)
}
