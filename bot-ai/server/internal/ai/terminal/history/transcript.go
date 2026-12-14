package history

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	// transcriptLineLimit 限制单条记录的读取成本，跳过过大的工具结果行。
	transcriptLineLimit = 512 << 10
	// transcriptBatchLimit 限制一次读取的记录数量，公平处理多个终端。
	transcriptBatchLimit = 128
	// transcriptBatchBytes 限制一次事务暂存的原始行总量。
	transcriptBatchBytes = 2 << 20
	// transcriptTextLimit 限制单条问题或回复在内存与数据库中的 UTF-8 字节数。
	transcriptTextLimit = 256 << 10
)

// Transcript 累积单个固定厂商会话的公开文字。一个终端拥有一个读取协程。
type Transcript struct {
	// session 与 namespace 约束持久化归属与幂等轮次 ID。
	session   HistorySession
	namespace uuid.UUID
	// format 选择结构化消息适配器。
	format HistoryFormat
	// discovery 用于识别没有启动会话 ID 参数的厂商。
	discovery *historyDiscovery
	// nativeID 由当前进程日志确认，供厂商记录校验使用。
	nativeID string
	// save 是 Agent 领域的事务处理入口。
	save SaveHistory
	// root、pattern 与 path 限制当前会话文件的查找范围。
	root, pattern, path string
	// cursor 与 current 只在事务成功后推进。
	cursor  int64
	current HistoryTurn
	// currentAt 是已归档用户消息的原生提交时间，供对应进程的确认事件对齐。
	currentAt time.Time
	// cancellations 按原生日志顺序暂存已确认取消、尚待归属的提交时间。
	cancellations []time.Time
	// requestStartedAt 是进程日志确认的当前引擎轮次开始时间。
	requestStartedAt time.Time
	// claudeCancel 等待同轮引擎结算，单独的 UI 取消处理不会改变轮次。
	claudeCancel bool
	// skipping 表示当前行超过限制，直到完整换行前忽略后续片段。
	skipping bool
	// verified 表示厂商记录的会话和启动目录均已核验。
	verified bool
	// lastReplyID 避免厂商重复追加相同的最后一条助手消息。
	lastReplyID string
	// codexTurnID 是 Codex 老版本任务事件提供的轮次标识。
	codexTurnID string
	// codexUserBody 与 codexReplyBody 用于去除新旧 Codex 事件的相邻重复副本。
	codexUserBody, codexReplyBody string
}

// ArchiveID 返回这份厂商记录对应的工作台归档 UUID。
func (source *Transcript) ArchiveID() string {
	return source.session.ID
}

// Format 返回当前记录使用的厂商格式，终端用它识别同一进程的活动报告。
func (source *Transcript) Format() HistoryFormat {
	return source.format
}

// Close 释放当前记录专用的诊断日志目录，保留厂商会话文件。
func (source *Transcript) Close() {
	if source.discovery != nil {
		source.discovery.close()
	}
}

// Sync 按有界批次同步；最终退出时在同一截止时间内追赶剩余记录。
func (source *Transcript) Sync(ctx context.Context, final bool) (bool, error) {
	file, err := source.open()
	if err != nil || file == nil {
		return false, err
	}
	defer file.Close()
	if err := source.readCancellations(time.Now()); err != nil {
		return false, err
	}
	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() < source.cursor {
		return false, errors.New("终端会话记录已被替换或截断")
	}
	if !final && info.Size() == source.cursor && len(source.cancellations) == 0 {
		return false, nil
	}
	if _, err := file.Seek(source.cursor, io.SeekStart); err != nil {
		return false, err
	}
	reader := bufio.NewReaderSize(file, transcriptLineLimit)
	saved := false
	for {
		changed, eof, err := source.syncBatch(ctx, reader, final)
		saved = saved || changed
		if err != nil || eof || !final {
			return saved, err
		}
	}
}

// syncBatch 只在事务成功后提交文件游标与当前轮次。未写完的行留到下一次读取。
func (source *Transcript) syncBatch(ctx context.Context, reader *bufio.Reader, final bool) (bool, bool, error) {
	next := *source
	var turns []HistoryTurn
	changed, eof := false, false
	for index := 0; index < transcriptBatchLimit && next.cursor-source.cursor < transcriptBatchBytes; index++ {
		if err := ctx.Err(); err != nil {
			return false, false, err
		}
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, io.EOF) {
			eof = true
			if !final || len(line) == 0 {
				break
			}
			// 正常退出后也可接受末行无换行符的完整 JSON。
			err = nil
		}
		next.cursor += int64(len(line))
		if errors.Is(err, bufio.ErrBufferFull) {
			next.skipping = true
			continue
		}
		if err != nil {
			return false, false, err
		}
		if !next.skipping {
			previous, submitted := next.current, next.currentAt
			next.apply(line)
			if previous.ID != "" && previous.ID != next.current.ID {
				next.confirmCancellation(&previous, submitted, next.currentAt)
				turns = append(turns, previous)
			}
			changed = changed || previous != next.current
		}
		next.skipping = false
		if eof {
			break
		}
	}
	if eof && next.current.ID != "" {
		changed = next.confirmCancellation(&next.current, next.currentAt, time.Time{}) || changed
	}
	if final && eof && next.current.ID != "" && next.current.Reply == "" && !next.current.Interrupted {
		next.current.Interrupted = true
		changed = true
	}
	if changed && next.current.ID != "" {
		turns = append(turns, next.current)
	}
	if len(turns) != 0 {
		if err := source.save(ctx, source.historySession(), turns); err != nil {
			return false, false, err
		}
	}
	*source = next
	return len(turns) != 0, eof, nil
}

// recordKind 区分厂商日志的会话头与公开消息行。
type recordKind string

const (
	claudeUser      recordKind = "user"      // Claude 用户事件。
	claudeAssistant recordKind = "assistant" // Claude 助手事件。
	piSession       recordKind = "session"   // Pi 会话文件头。
	piMessage       recordKind = "message"   // Pi 结构化消息。
)

// messageRole 仅处理用户及助手的真实公开对话。
type messageRole string

const (
	roleUser      messageRole = "user"      // 已提交用户正文。
	roleAssistant messageRole = "assistant" // 已生成公开回复。
)

// transcriptRecord 只解析关联和公共文本所需字段。工具结果、思考及内部元数据不会进入领域层。
type transcriptRecord struct {
	Kind      recordKind `json:"type"`             // 厂商记录类型。
	ID        string     `json:"id"`               // Pi 会话头或消息 ID。
	UUID      string     `json:"uuid"`             // Claude 消息 ID。
	SessionID string     `json:"sessionId"`        // Claude 所属会话 ID。
	CWD       string     `json:"cwd"`              // 厂商写入的工作目录。
	Sidechain bool       `json:"isSidechain"`      // Claude 标记的子代理分支。
	Meta      bool       `json:"isMeta"`           // Claude 标记的内部事件。
	Compact   bool       `json:"isCompactSummary"` // Claude 注入的压缩摘要。
	Timestamp string     `json:"timestamp"`        // 原生公开事件时间，老记录可以省略。
	// Message 是厂商记录中的角色和内容，文件头不含消息。
	Message struct {
		Role       messageRole     `json:"role"`       // 本轮消息角色。
		Content    json.RawMessage `json:"content"`    // 字符串或结构化内容块。
		StopReason piHistoryStop   `json:"stopReason"` // Pi 助手终态，其它厂商省略。
	} `json:"message"`
}

// apply 将两种厂商消息映射为同一轮次。CLI 自动注入的消息、工具动作和子代理记录均跳过。
func (source *Transcript) apply(line []byte) {
	switch source.format {
	case HistoryCodex:
		source.applyCodex(line)
		return
	case HistoryAntigravity:
		source.applyAntigravity(line)
		return
	}
	var entry transcriptRecord
	if json.Unmarshal(line, &entry) != nil {
		return
	}
	id := entry.ID
	switch source.format {
	case HistoryClaude:
		if entry.SessionID != source.session.ID || entry.Sidechain || entry.Meta || entry.Compact ||
			(entry.Kind != claudeUser && entry.Kind != claudeAssistant) ||
			(entry.Kind == claudeUser && entry.Message.Role != roleUser) ||
			(entry.Kind == claudeAssistant && entry.Message.Role != roleAssistant) {
			return
		}
		if !source.verified {
			source.verified = sameTranscriptDirectory(source.session.Directory, entry.CWD)
		}
		id = entry.UUID
	case HistoryPi:
		if entry.Kind == piSession {
			source.verified = entry.ID == source.session.ID && sameTranscriptDirectory(source.session.Directory, entry.CWD)
			return
		}
		if entry.Kind != piMessage {
			return
		}
	}
	if !source.verified || id == "" {
		return
	}
	body := publicText(entry.Message.Content)
	if source.format == HistoryClaude && entry.Message.Role == roleUser &&
		(body == "[Request interrupted by user]" || body == "[Request interrupted by user for tool use]") {
		source.interrupt()
		return
	}
	if entry.Message.Role == roleUser {
		at, _ := time.Parse(time.RFC3339Nano, entry.Timestamp)
		source.appendUserMessage(id, body, at)
	} else {
		source.appendMessage(entry.Message.Role, id, body)
	}
	if source.format == HistoryPi && entry.Message.Role == roleAssistant && entry.Message.StopReason == piHistoryAborted {
		source.interrupt()
	}
}

// appendUserMessage 仅在切换到新提交时更新取消事件的归属起点。
func (source *Transcript) appendUserMessage(id, body string, at time.Time) {
	current := source.current.ID
	source.appendMessage(roleUser, id, body)
	if current != source.current.ID {
		source.currentAt = at
		source.current.SubmittedAt = at
	}
}

// piHistoryStop 区分已确认的 Pi 助手停止原因。
type piHistoryStop string

const piHistoryAborted piHistoryStop = "aborted" // Pi 确认本轮被取消。

// interrupt 保留当时已收到的公开回复，并结算当前厂商轮次。
func (source *Transcript) interrupt() {
	if source.current.ID != "" {
		source.current.Interrupted = true
	}
}

// appendMessage 将已验证的厂商公开消息归入当前问题及回复。
func (source *Transcript) appendMessage(role messageRole, id, body string) {
	if id == "" || body == "" {
		return
	}
	switch role {
	case roleUser:
		if strings.HasPrefix(body, "<local-command-") || strings.HasPrefix(body, "<command-name>") {
			return
		}
		turnID := uuid.NewSHA1(source.namespace, []byte(id)).String()
		if source.current.ID != turnID {
			source.current = HistoryTurn{ID: turnID, Request: body}
			source.lastReplyID = ""
		}
	case roleAssistant:
		if source.current.ID == "" || source.lastReplyID == id {
			return
		}
		source.lastReplyID = id
		if source.current.Reply == "" {
			source.current.Reply = body
		} else {
			source.current.Reply = boundedText(source.current.Reply + "\n\n" + body)
		}
	}
}

// sameTranscriptDirectory 允许厂商返回同一目录的符号链接路径或平台别名。
func sameTranscriptDirectory(expected, actual string) bool {
	if !filepath.IsAbs(actual) {
		return false
	}
	if filepath.Clean(expected) == filepath.Clean(actual) {
		return true
	}
	original, err := os.Stat(expected)
	if err != nil {
		return false
	}
	recorded, err := os.Stat(actual)
	return err == nil && os.SameFile(original, recorded)
}

// publicText 只提取内容中的 text block 或厂商直接保存的字符串。
func publicText(raw json.RawMessage) string {
	var body string
	if json.Unmarshal(raw, &body) != nil {
		var parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(raw, &parts) != nil {
			return ""
		}
		var texts []string
		for _, part := range parts {
			if strings.EqualFold(part.Type, "text") && strings.TrimSpace(part.Text) != "" {
				texts = append(texts, part.Text)
			}
		}
		body = strings.Join(texts, "\n\n")
	}
	return boundedText(strings.TrimSpace(body))
}

// boundedText 截断过长正文并保持 UTF-8 字符边界。
func boundedText(value string) string {
	if len(value) <= transcriptTextLimit {
		return value
	}
	offset := transcriptTextLimit
	for !utf8.RuneStart(value[offset]) {
		offset--
	}
	return value[:offset]
}
