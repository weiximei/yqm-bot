package ai

import (
	"context"
	"errors"
	"time"
)

// ExecutionKind 区分工具实际动作与一次性授权决定。
type ExecutionKind string

const (
	// ExecutionTool 来自适配器实际报告的工具动作。
	ExecutionTool ExecutionKind = "tool"
	// ExecutionPermission 来自用户对绑定到当前回复的请求作出的决定。
	ExecutionPermission ExecutionKind = "permission"
)

// ExecutionOperation 是适配器公开确认的工具动作分类。分类缺省时仍可展示原始标题。
type ExecutionOperation string

const (
	// ExecutionRead 表示读取文件或数据。
	ExecutionRead ExecutionOperation = "read"
	// ExecutionEdit 表示修改文件或内容。
	ExecutionEdit ExecutionOperation = "edit"
	// ExecutionDelete 表示删除文件或数据。
	ExecutionDelete ExecutionOperation = "delete"
	// ExecutionMove 表示移动或重命名。
	ExecutionMove ExecutionOperation = "move"
	// ExecutionSearch 表示搜索资料。
	ExecutionSearch ExecutionOperation = "search"
	// ExecutionRun 表示运行命令或代码。
	ExecutionRun ExecutionOperation = "execute"
	// ExecutionFetch 表示获取外部资料。
	ExecutionFetch ExecutionOperation = "fetch"
)

// ExecutionState 记录授权或动作的公开状态，授权结果和执行结果使用不同取值。
type ExecutionState string

const (
	// ExecutionPending 表示工具已登记，等待开始。
	ExecutionPending ExecutionState = "pending"
	// ExecutionRunning 表示工具确认执行中。
	ExecutionRunning ExecutionState = "running"
	// ExecutionCompleted 表示工具确认完成。
	ExecutionCompleted ExecutionState = "completed"
	// ExecutionFailed 表示工具确认失败。
	ExecutionFailed ExecutionState = "failed"
	// ExecutionAllowed 表示用户明确允许本次操作。
	ExecutionAllowed ExecutionState = "allowed"
	// ExecutionDenied 表示用户明确拒绝本次操作。
	ExecutionDenied ExecutionState = "denied"
	// ExecutionCancelled 表示授权等待或尚无完整确认的工具动作随回复结束。
	ExecutionCancelled ExecutionState = "cancelled"
	// ExecutionExpired 表示等待用户决定时已超过回复期限。
	ExecutionExpired ExecutionState = "expired"
)

// ExecutionFileChange 是 CLI 公布的文件变更，只有位置时不推断文件内容。
type ExecutionFileChange struct {
	// Path 是 CLI 公布的文件路径，仅用于展示，不由服务读取或执行。
	Path string `json:"path"`
	// Before 是变更前的文本预览，新增文件或只有位置时省略。
	Before *string `json:"before,omitempty"`
	// After 是变更后的文本预览，只有位置时省略；空字符串表示已知的空内容。
	After *string `json:"after,omitempty"`
	// Truncated 表示至少一侧超出预览上限。
	Truncated bool `json:"truncated,omitempty"`
}

// ExecutionRecord 是回复下可显示的动作与决定，字段只包含工具公开内容。
type ExecutionRecord struct {
	// ID 在一条回复内定位同一个操作。
	ID string `json:"id"`
	// Kind 区分授权和实际工具动作，使用各自的状态集。
	Kind ExecutionKind `json:"kind"`
	// State 是适配器或用户确认的实际状态。
	State ExecutionState `json:"state"`
	// Operation 是工具上报的公开动作分类，授权、未分类工具和旧记录省略。
	Operation ExecutionOperation `json:"operation,omitempty"`
	// Title 是操作或授权的简短说明。
	Title string `json:"title"`
	// Detail 是公开的操作范围或参数摘要。
	Detail string `json:"detail,omitempty"`
	// Output 是工具公开通知中的有限文本，缺失时省略。
	Output string `json:"output,omitempty"`
	// Log 是命令已经公开的输出尾部，保留换行，缺失时省略。
	Log string `json:"log,omitempty"`
	// LogTruncated 表示较早的输出超出保存上限。
	LogTruncated bool `json:"logTruncated,omitempty"`
	// ExitCode 是 CLI 实际报告的退出码，未报告时省略。
	ExitCode *int `json:"exitCode,omitempty"`
	// ExitSignal 是 CLI 实际报告的退出信号，未报告时省略。
	ExitSignal string `json:"exitSignal,omitempty"`
	// FileChanges 是 CLI 公布的有界文件变更，旧记录和没有变更的动作省略。
	FileChanges []ExecutionFileChange `json:"fileChanges,omitempty"`
	// Actor 是明确操作的用户，系统取消时省略。
	Actor string `json:"actor,omitempty"`
	// StartedAt 是收到工具动作或授权的问题时刻，单位 Unix 毫秒。
	StartedAt int64 `json:"startedAt"`
	// UpdatedAt 是收到最近一次确认的时刻，单位 Unix 毫秒。
	UpdatedAt int64 `json:"updatedAt"`
	// TextOffset 是首次收到该动作前已收到的正文长度，单位为 UTF-16 码元。没有记下位置时省略。
	TextOffset *int `json:"textOffset,omitempty"`
}

// permissionReceipt 归档授权决定，不把用户允许推断为工具成功。
func permissionReceipt(q NativeQuestion, answer NativeAnswer, err error, started time.Time) ExecutionRecord {
	receipt := ExecutionRecord{ID: q.ID, Kind: ExecutionPermission, State: ExecutionCancelled,
		Title: q.Prompt, Detail: q.Detail, StartedAt: started.UnixMilli(), UpdatedAt: time.Now().UnixMilli()}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		receipt.State = ExecutionExpired
	case err == nil:
		receipt.Actor = "你"
		if len(answer.Selected) == 1 {
			index := answer.Selected[0]
			option := q.Options[index]
			switch option.Permission {
			case NativeAllowOnce, NativeAllowAlways:
				receipt.State = ExecutionAllowed
			case NativeRejectOnce, NativeRejectAlways:
				receipt.State = ExecutionDenied
			default:
				// 旧适配器的一位允许、二位拒绝仍按原有约定结算。
				if index == 0 {
					receipt.State = ExecutionAllowed
				} else if index == 1 {
					receipt.State = ExecutionDenied
				}
			}
		}
	}
	return receipt
}
