package history

import (
	"encoding/json"
	"strconv"
	"time"
)

// codexEventType 标识 Codex 会话日志中可归档的事件。
type codexEventType string

const (
	codexSessionMeta   codexEventType = "session_meta"   // 原生会话身份与工作目录。
	codexEventMessage  codexEventType = "event_msg"      // 原生事件。
	codexTaskStarted   codexEventType = "task_started"   // 当前模型任务开始。
	codexTurnAborted   codexEventType = "turn_aborted"   // 原生会话确认本轮已中断。
	codexItemCompleted codexEventType = "item_completed" // 当前协议的结构化消息。
	codexUserMessage   codexEventType = "user_message"   // 旧协议用户事件。
	codexAgentMessage  codexEventType = "agent_message"  // 旧协议助手事件。
	codexUserItem      codexEventType = "UserMessage"    // 实际提交的用户文本。
	codexAgentItem     codexEventType = "AgentMessage"   // 助手的公开文本块。
)

// codexHistoryRecord 仅读取文件头及公开消息事件所需字段。
type codexHistoryRecord struct {
	// Type 区分文件头与公开事件。
	Type codexEventType `json:"type"`
	// Timestamp 是原生事件时间，用于核对旧归档来源。
	Timestamp string `json:"timestamp"`
	// Payload 为该类型的有效负载。
	Payload struct {
		// Type 是内部事件种类。
		Type codexEventType `json:"type"`
		// ID 与 CWD 共同核对原生文件头归属。
		ID  string `json:"id"`
		CWD string `json:"cwd"`
		// ThreadID 与 TurnID 标记事件所属原生线程及轮次。
		ThreadID string `json:"thread_id"`
		TurnID   string `json:"turn_id"`
		// Message 是旧版直接保存的公开消息。
		Message string `json:"message"`
		// Item 是新版明确记录的用户或助手消息。
		Item struct {
			Type    codexEventType  `json:"type"`
			ID      string          `json:"id"`
			Content json.RawMessage `json:"content"`
		} `json:"item"`
	} `json:"payload"`
}

// applyCodex 接收真实消息事件；模型输入快照可能含系统提示，仅用于回放而不导入。
func (source *Transcript) applyCodex(line []byte) {
	var entry codexHistoryRecord
	if json.Unmarshal(line, &entry) != nil {
		return
	}
	payload := entry.Payload
	if entry.Type == codexSessionMeta && !source.verified {
		source.verified = payload.ID == source.nativeID && sameTranscriptDirectory(source.session.Directory, payload.CWD)
		return
	}
	if !source.verified || entry.Type != codexEventMessage ||
		(payload.ThreadID != "" && payload.ThreadID != source.nativeID) {
		return
	}
	switch payload.Type {
	case codexTaskStarted:
		if payload.TurnID != source.codexTurnID {
			source.codexUserBody, source.codexReplyBody = "", ""
		}
		source.codexTurnID = payload.TurnID
	case codexTurnAborted:
		if payload.TurnID == "" || payload.TurnID == source.codexTurnID {
			source.interrupt()
		}
	case codexItemCompleted:
		switch payload.Item.Type {
		case codexUserItem:
			source.appendCodexUser(payload.TurnID, payload.Item.ID, publicText(payload.Item.Content), entry.Timestamp)
		case codexAgentItem:
			source.appendCodexReply(payload.Item.ID, publicText(payload.Item.Content))
		}
	case codexUserMessage:
		source.appendCodexUser(source.codexTurnID, "", boundedText(payload.Message), entry.Timestamp)
	case codexAgentMessage:
		source.appendCodexReply("", boundedText(payload.Message))
	}
}

// appendCodexUser 合并旧事件与新版结构消息同时出现时的重复副本。
func (source *Transcript) appendCodexUser(turn, id, body, timestamp string) {
	if turn != "" && turn == source.codexTurnID && source.codexUserBody == body {
		return
	}
	if id == "" {
		id = "offset:" + strconv.FormatInt(source.cursor, 10)
	}
	source.codexTurnID, source.codexUserBody, source.codexReplyBody = turn, body, ""
	at, _ := time.Parse(time.RFC3339Nano, timestamp)
	source.appendUserMessage(id, body, at)
}

// appendCodexReply 跳过相邻协议重复副本，并保留按原顺序到达的不同正文。
func (source *Transcript) appendCodexReply(id, body string) {
	if body == source.codexReplyBody {
		return
	}
	if id == "" {
		id = "offset:" + strconv.FormatInt(source.cursor, 10)
	}
	source.codexReplyBody = body
	source.appendMessage(roleAssistant, id, body)
}
