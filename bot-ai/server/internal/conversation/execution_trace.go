package conversation

import (
	"slices"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// MaxExecutionRecords 限制一条回复归档的公开工具和授权记录数。
const MaxExecutionRecords = 64

// ExecutionTrace 按同一回复的事件顺序记录正文位置和公开动作。零值可用，调用方负责串行写入。
//
//	var trace conversation.ExecutionTrace
//	trace.AppendText(delta)
//	action, recorded := trace.Position(nativeEvent)
//	if recorded {
//		records := trace.Records() // 随本轮正文保存
//		_ = records
//	}
//	_ = action // 原生事件继续交付给界面
type ExecutionTrace struct {
	// textUnits 是到目前为止的 UTF-16 正文长度，与浏览器字符串索引一致。
	textUnits int
	// records 按动作首次出现的顺序保存最新快照。
	records []ai.ExecutionRecord
}

// AppendText 计入一块公开正文，补充平面的字符占两个 UTF-16 码元。
func (trace *ExecutionTrace) AppendText(piece string) {
	for _, character := range piece {
		trace.textUnits++
		if character > 0xffff {
			trace.textUnits++
		}
	}
}

// Position 为支持归档的公开动作附上首次位置。更新保留原位置，其他事件和超出限额的新动作如实返回。
func (trace *ExecutionTrace) Position(event ai.NativeEvent) (ai.NativeEvent, bool) {
	if event.Kind != ai.NativeExecution || event.Execution == nil {
		return event, false
	}
	record := *event.Execution
	index := slices.IndexFunc(trace.records, func(old ai.ExecutionRecord) bool { return old.ID == record.ID })
	if index >= 0 {
		record.TextOffset = trace.records[index].TextOffset
		trace.records[index] = record
	} else {
		if len(trace.records) >= MaxExecutionRecords {
			return event, false
		}
		position := trace.textUnits
		record.TextOffset = &position
		trace.records = append(trace.records, record)
	}
	event.Execution = &record
	return event, true
}

// Records 返回当前可归档记录。调用方在下一次写入之前读取，且不修改切片或其字段。
func (trace *ExecutionTrace) Records() []ai.ExecutionRecord { return trace.records }
