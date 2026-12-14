package adapter

import (
	"encoding/json"
	"reflect"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

// acpToolLogInterval 限制纯日志快照推送频率，状态和文件更新即时交付。
const acpToolLogInterval = 150 * time.Millisecond

// acpExecutionRecord 保留单个工具的公开快照及跨通知的终端解析状态。
type acpExecutionRecord struct {
	// record 是最近一次通知后的公开快照。
	record ai.ExecutionRecord
	// terminalState 记录跨帧的终端控制序列。
	terminalState terminalOutputState
	// streamedLog 表示日志取自明确的终端输出通道。
	streamedLog bool
	// locations 暂存工具上报的路径，供确认完成的文件动作显示。
	locations []string
}

// publicToolOperations 只将 ACP 明确声明的实际工具动作写入公开记录。
var publicToolOperations = map[acp.ToolKind]ai.ExecutionOperation{
	acp.ToolKindRead:    ai.ExecutionRead,
	acp.ToolKindEdit:    ai.ExecutionEdit,
	acp.ToolKindDelete:  ai.ExecutionDelete,
	acp.ToolKindMove:    ai.ExecutionMove,
	acp.ToolKindSearch:  ai.ExecutionSearch,
	acp.ToolKindExecute: ai.ExecutionRun,
	acp.ToolKindFetch:   ai.ExecutionFetch,
}

// recordToolUpdate 转换 ACP 已公开的工具通知，由调用方持有客户端锁。
func (c *textACPClient) recordToolUpdate(update acp.SessionUpdate) error {
	now := time.Now().UnixMilli()
	var id acp.ToolCallId
	var name, title string
	var kind acp.ToolKind
	var status acp.ToolCallStatus
	var content []acp.ToolCallContent
	var locations []acp.ToolCallLocation
	var meta acp.Meta
	var rawOutput json.RawMessage
	if call := update.ToolCall; call != nil {
		id, title, status, content = call.ToolCallId, call.Title, call.Status, call.Content
		locations, meta, rawOutput = call.Locations, call.Meta, call.RawOutput
		kind = call.Kind
		if call.Name != nil {
			name = *call.Name
		}
	} else if change := update.ToolCallUpdate; change != nil {
		id = change.ToolCallId
		name, _ = change.Name.Value()
		title, _ = change.Title.Value()
		kind, _ = change.Kind.Value()
		status, _ = change.Status.Value()
		content, _ = change.Content.Value()
		locations, _ = change.Locations.Value()
		meta, _ = change.Meta.Value()
		rawOutput, _ = change.RawOutput.Value()
	} else {
		return nil
	}
	if id == "" || len(id) > 256 {
		return nil
	}
	tool, exists := c.records[id]
	if !exists {
		if len(c.records) >= 32 || update.ToolCall == nil {
			return nil
		}
		tool.record = ai.ExecutionRecord{ID: "tool:" + string(id), Kind: ai.ExecutionTool, State: ai.ExecutionPending, StartedAt: now}
	}
	previous := tool.record
	record := &tool.record
	if label := publicToolText(title, 512); label != "" {
		record.Title = label
	}
	if operation := publicToolOperations[kind]; operation != "" {
		record.Operation = operation
	}
	if record.Title == "" {
		record.Title = "工具操作"
	}
	if tool := publicToolText(name, 100); tool != "" {
		record.Detail = tool
	}
	if record.State != ai.ExecutionCompleted && record.State != ai.ExecutionFailed {
		switch status {
		case acp.ToolCallStatusInProgress:
			record.State = ai.ExecutionRunning
		case acp.ToolCallStatusCompleted:
			record.State = ai.ExecutionCompleted
		case acp.ToolCallStatusFailed:
			record.State = ai.ExecutionFailed
		}
	}
	tool.applyOutput(meta, rawOutput, content)
	tool.applyFileChanges(locations, content)
	if c.records == nil {
		c.records = make(map[acp.ToolCallId]acpExecutionRecord)
	}
	if exists && reflect.DeepEqual(previous, *record) {
		// 可能只收到半段控制序列，仍需保存解析状态。
		c.records[id] = tool
		return nil
	}
	previous.Log, previous.LogTruncated = record.Log, record.LogTruncated
	onlyLog := exists && reflect.DeepEqual(previous, *record)
	record.UpdatedAt = now
	c.records[id] = tool
	if onlyLog && record.State == ai.ExecutionRunning {
		c.scheduleToolLog(id)
		return nil
	}
	delete(c.logPending, id)
	return c.consent.Publish(ai.NativeEvent{Kind: ai.NativeExecution, Execution: record})
}

// scheduleToolLog 合并短时间内的日志片段，调用方持有客户端锁。
func (c *textACPClient) scheduleToolLog(id acp.ToolCallId) {
	if c.logPending == nil {
		c.logPending = make(map[acp.ToolCallId]struct{})
	}
	c.logPending[id] = struct{}{}
	if c.logTimer == nil {
		c.logTimer = time.AfterFunc(acpToolLogInterval, func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.logTimer = nil
			c.flushToolLogs()
		})
	}
}

// flushToolLogs 刷新等待中的公开快照，保留已经发生的交付错误。调用方持有客户端锁。
func (c *textACPClient) flushToolLogs() {
	for id := range c.logPending {
		if c.closed || c.failure != nil {
			break
		}
		record := c.records[id].record
		c.failure = c.consent.Publish(ai.NativeEvent{Kind: ai.NativeExecution, Execution: &record})
	}
	clear(c.logPending)
}
