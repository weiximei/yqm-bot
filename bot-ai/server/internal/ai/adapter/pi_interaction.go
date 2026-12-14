package adapter

import (
	"context"
	"encoding/json"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// piDialogMethod 是需要 RPC 客户端明确响应的 Pi 扩展交互类型。
type piDialogMethod string

const (
	// piSelect 让用户从扩展提供的选项中选择一项。
	piSelect piDialogMethod = "select"
	// piConfirm 让用户明确确认或拒绝。
	piConfirm piDialogMethod = "confirm"
	// piInput 让用户输入单行内容。
	piInput piDialogMethod = "input"
	// piEditor 让用户返回编辑后的文字。
	piEditor piDialogMethod = "editor"
)

// piDialog 保存扩展请求中允许映射为工作台交互的数据。
type piDialog struct {
	// Method 指示响应使用选项、确认还是文本字段。
	Method piDialogMethod `json:"method"`
	// Title 是扩展提供的标题或问题。
	Title string `json:"title"`
	// Body 是确认类交互的附加说明。
	Body string `json:"-"`
	// Options 保留原候选及顺序，答复按下标对应原值。
	Options []string `json:"options"`
	// TimeoutMS 是 Pi 使用的超时时长，0 表示沿用整轮生命周期。
	TimeoutMS int64 `json:"timeout"`
}

// respond 将原生交互绑定到本轮，取消或无法投影时回送取消，避免扩展一直阻塞。
func (dialog piDialog) respond(ctx context.Context, encoder *json.Encoder, id string, control *ai.NativeControl) error {
	switch dialog.Method {
	case piSelect, piConfirm, piInput, piEditor:
	default:
		return nil // 状态、标题等展示通知不需要扩展 UI 回执。
	}
	if id == "" || len(id) > 256 {
		return ai.ErrNativeInput
	}
	response := map[string]any{"type": piDialogResponse, "id": id, "cancelled": true}
	question, valid := dialog.question()
	if control == nil || !valid {
		return encoder.Encode(response)
	}
	if dialog.TimeoutMS > 0 && dialog.TimeoutMS < int64((2*time.Minute)/time.Millisecond) {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(dialog.TimeoutMS)*time.Millisecond)
		defer cancel()
	}
	answer, err := control.Ask(ctx, question)
	if err == nil && !answer.Cancel {
		delete(response, "cancelled")
		switch dialog.Method {
		case piConfirm:
			response["confirmed"] = len(answer.Selected) == 1 && answer.Selected[0] == 0
		case piSelect:
			response["value"] = dialog.Options[answer.Selected[0]]
		case piInput, piEditor:
			response["value"] = answer.Text
		}
	}
	return encoder.Encode(response)
}

// question 只把有限正文交给工作台，原候选仍由 respond 按索引交还 Pi。
func (dialog piDialog) question() (ai.NativeQuestion, bool) {
	question := ai.NativeQuestion{Title: "Pi 扩展", Prompt: publicToolText(dialog.Title, 512)}
	if question.Prompt == "" {
		question.Prompt = "Pi 扩展需要你回答"
	}
	if detail := publicToolText(dialog.Body, 1024); detail != "" {
		question.Prompt += "\n" + detail
	}
	switch dialog.Method {
	case piConfirm:
		question.Options = []ai.NativeOption{{Label: "确认"}, {Label: "拒绝"}}
	case piSelect:
		if len(dialog.Options) == 0 || len(dialog.Options) > 12 {
			return question, false
		}
		for _, option := range dialog.Options {
			label := publicToolText(option, 240)
			if label == "" {
				return question, false
			}
			question.Options = append(question.Options, ai.NativeOption{Label: label})
		}
	case piInput, piEditor:
		question.Other = true
	}
	return question, true
}

// publishTool 保存 Pi 工具的开始和结算，只公开工具名称与状态。
func (event piRecord) publishTool(control *ai.NativeControl, active map[string]ai.ExecutionRecord) error {
	if control == nil || event.ToolCallID == "" || len(event.ToolCallID) > 230 {
		return nil
	}
	now := time.Now().UnixMilli()
	record, exists := active[event.ToolCallID]
	if event.Kind == piToolStart {
		if exists || len(active) >= 32 {
			return nil
		}
		name := publicToolText(event.ToolName, 100)
		if name == "" {
			name = "Pi 工具操作"
		}
		record = ai.ExecutionRecord{ID: "pi-tool:" + event.ToolCallID, Kind: ai.ExecutionTool, State: ai.ExecutionRunning, Title: name, StartedAt: now}
		active[event.ToolCallID] = record
	} else {
		if !exists {
			return nil
		}
		delete(active, event.ToolCallID)
		record.State = ai.ExecutionCompleted
		if event.ToolError {
			record.State = ai.ExecutionFailed
		}
	}
	record.UpdatedAt = now
	return control.Publish(ai.NativeEvent{Kind: ai.NativeExecution, Execution: &record})
}
