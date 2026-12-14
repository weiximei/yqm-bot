package history

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// antigravityStepType 标识 Antigravity 轨迹中可显示的消息步骤。
type antigravityStepType string

const (
	antigravityUserInput antigravityStepType = "USER_INPUT"       // 明确提交的用户消息。
	antigravityResponse  antigravityStepType = "PLANNER_RESPONSE" // 主助手的公开回复。
)

// antigravityStepSource 用于排除系统、子任务与自动注入。
type antigravityStepSource string

const (
	antigravityUserSource  antigravityStepSource = "USER_EXPLICIT" // 用户通过终端明确提交。
	antigravityModelSource antigravityStepSource = "MODEL"         // 厂商记录的主助手文本。
)

// antigravityStepStatus 是轨迹记录中的真实步骤终态。
type antigravityStepStatus string

const (
	antigravityCanceled    antigravityStepStatus = "CANCELED"    // 厂商取消当前生成。
	antigravityCancelled   antigravityStepStatus = "CANCELLED"   // 兼容厂商另一取消拼写。
	antigravityInterrupted antigravityStepStatus = "INTERRUPTED" // 厂商确认当前生成中断。
)

// antigravityHistoryRecord 是公开轨迹中归档需要的最小字段。
type antigravityHistoryRecord struct {
	// StepIndex 为会话原生步骤次序，0 是首条消息，缺失则忽略。
	StepIndex *int `json:"step_index"`
	// Type 和 Source 共同确定公开角色。
	Type   antigravityStepType   `json:"type"`
	Source antigravityStepSource `json:"source"`
	// Status 是厂商报告的步骤状态，旧记录可能省略。
	Status antigravityStepStatus `json:"status"`
	// Content 为步骤正文，用户输入可能包含厂商额外元数据包装。
	Content string `json:"content"`
	// CreatedAt 为厂商记录的用户消息提交时刻。
	CreatedAt string `json:"created_at"`
}

// applyAntigravity 从已绑定的项目轨迹保存主会话文本，跳过工具和内部步骤。
func (source *Transcript) applyAntigravity(line []byte) {
	var entry antigravityHistoryRecord
	if json.Unmarshal(line, &entry) != nil || entry.StepIndex == nil || *entry.StepIndex < 0 {
		return
	}
	id := strconv.Itoa(*entry.StepIndex)
	switch {
	case entry.Type == antigravityUserInput && entry.Source == antigravityUserSource:
		at, _ := time.Parse(time.RFC3339Nano, entry.CreatedAt)
		source.appendUserMessage(id, antigravityPrompt(entry.Content), at)
	case entry.Type == antigravityResponse && entry.Source == antigravityModelSource:
		source.appendMessage(roleAssistant, id, boundedText(strings.TrimSpace(entry.Content)))
		switch entry.Status {
		case antigravityCanceled, antigravityCancelled, antigravityInterrupted:
			source.interrupt()
		}
	}
}

// antigravityPrompt 只提取 CLI 包装的原始用户请求，附加时间、设置和系统提示不归档。
func antigravityPrompt(content string) string {
	value := strings.TrimSpace(content)
	if body, wrapped := strings.CutPrefix(value, "<USER_REQUEST>"); wrapped {
		index := strings.Index(body, "\n</USER_REQUEST>\n<")
		if index < 0 {
			index = strings.LastIndex(body, "</USER_REQUEST>")
		}
		if index < 0 {
			return ""
		}
		value = strings.TrimSpace(body[:index])
	}
	return boundedText(value)
}
