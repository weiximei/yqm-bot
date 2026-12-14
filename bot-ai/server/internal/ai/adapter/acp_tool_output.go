package adapter

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

const (
	// acpLogBytes 是单个命令保留的 UTF-8 输出尾部字节数。
	acpLogBytes = 8 << 10
	// acpFileChanges 是每个工具保留的公开文件变更数。
	acpFileChanges = 4
	// acpFilePreviewBytes 是每个文件变更前或变更后的 UTF-8 预览字节数。
	acpFilePreviewBytes = 2 << 10
)

// terminalOutputState 是跨分片识别 ANSI 控制序列的状态。
type terminalOutputState uint8

const (
	// terminalText 表示正在读取普通文本。
	terminalText terminalOutputState = 0
	// terminalEscapeStart 表示已读取 ESC，等待控制序列类型。
	terminalEscapeStart terminalOutputState = 1
	// terminalCSI 表示等待 CSI 的终止字符。
	terminalCSI terminalOutputState = 2
	// terminalControlString 表示等待 OSC、DCS 等控制字符串的结束符。
	terminalControlString terminalOutputState = 3
	// terminalStringEscape 表示控制字符串内收到 ESC，等待字符串终止符。
	terminalStringEscape terminalOutputState = 4
)

// acpTerminalChunk 是 CLI 发送的公开终端输出增量。
type acpTerminalChunk struct {
	// Data 是将追加到绑定工具的显示内容，可能包含 ANSI 控制序列。
	Data string `json:"data"`
}

// acpTerminalExit 是 CLI 公布的退出信息，只投影退出码和信号。
type acpTerminalExit struct {
	// ExitCode 是可缺省的实际退出码，零表示命令成功。
	ExitCode *int `json:"exit_code"`
	// Signal 是厂商提供的信号名称、信号编号或 null。
	Signal json.RawMessage `json:"signal"`
}

// applyOutput 累积 ACP 终端增量，兼容使用普通文本快照的命令。
// 原始参数和其余原始输出留在适配器协议内。
func (tool *acpExecutionRecord) applyOutput(meta acp.Meta, raw json.RawMessage, content []acp.ToolCallContent) {
	record := &tool.record
	if record.Operation == ai.ExecutionRun || len(meta["terminal_output_delta"]) > 0 || len(meta["terminal_output"]) > 0 || len(meta["terminal_exit"]) > 0 {
		var chunk acpTerminalChunk
		for _, key := range []string{"terminal_output_delta", "terminal_output"} {
			if data := meta[key]; len(data) > 0 && json.Unmarshal(data, &chunk) == nil && chunk.Data != "" {
				if !tool.streamedLog {
					record.Log, record.LogTruncated = "", false
					tool.streamedLog = true
				}
				text := tool.terminalState.plainText(chunk.Data)
				var truncated bool
				record.Log, truncated = logTail(record.Log + text)
				record.LogTruncated = record.LogTruncated || truncated
				break
			}
		}
		tool.applyExit(meta["terminal_exit"], raw)
	}
	for _, entry := range content {
		if entry.Content == nil || entry.Content.Content.Text == nil {
			continue
		}
		text := entry.Content.Content.Text.Text
		if strings.TrimSpace(text) == "" {
			continue
		}
		if record.Operation == ai.ExecutionRun && record.State != ai.ExecutionPending {
			if !tool.streamedLog {
				var state terminalOutputState
				record.Log, record.LogTruncated = logTail(state.plainText(text))
			}
		} else {
			record.Output = publicToolText(text, 640)
		}
		break
	}
}

// applyExit 提取结构化终端信息。部分执行器仅在原始结果里提供退出码。
func (tool *acpExecutionRecord) applyExit(meta, raw json.RawMessage) {
	var exit acpTerminalExit
	if len(meta) > 0 && json.Unmarshal(meta, &exit) == nil {
		if validExitCode(exit.ExitCode) {
			tool.record.ExitCode = exit.ExitCode
		}
		var signal string
		if len(exit.Signal) > 0 && string(exit.Signal) != "null" {
			if json.Unmarshal(exit.Signal, &signal) != nil {
				var number int
				if json.Unmarshal(exit.Signal, &number) == nil {
					signal = strconv.Itoa(number)
				}
			}
			tool.record.ExitSignal = publicToolText(signal, 48)
		}
		return
	}
	if tool.record.ExitCode == nil && len(raw) > 0 && json.Unmarshal(raw, &exit) == nil && validExitCode(exit.ExitCode) {
		tool.record.ExitCode = exit.ExitCode
	}
}

// validExitCode 覆盖 POSIX 退出码及 Windows 进程的 32 位退出状态。
func validExitCode(code *int) bool {
	return code != nil && int64(*code) >= -1<<31 && int64(*code) <= (1<<32)-1
}

// applyFileChanges 保存明确公布的 diff，已完成的文件动作也可单独展示路径。
func (tool *acpExecutionRecord) applyFileChanges(locations []acp.ToolCallLocation, content []acp.ToolCallContent) {
	if locations != nil {
		tool.locations = nil
		for _, location := range locations {
			if path := publicToolText(location.Path, 512); path != "" && !slices.Contains(tool.locations, path) {
				tool.locations = append(tool.locations, path)
				if len(tool.locations) == acpFileChanges {
					break
				}
			}
		}
	}
	var changes []ai.ExecutionFileChange
	for _, entry := range content {
		if diff := entry.Diff; diff != nil {
			if path := publicToolText(diff.Path, 512); path != "" {
				if changes == nil {
					changes = slices.Clone(tool.record.FileChanges)
				}
				changes = addFileChange(changes, path, diff)
			}
		}
	}
	if len(changes) > 0 {
		tool.record.FileChanges = changes
	}
	if tool.record.State == ai.ExecutionCompleted && len(tool.record.FileChanges) == 0 {
		switch tool.record.Operation {
		case ai.ExecutionEdit, ai.ExecutionDelete, ai.ExecutionMove:
			for _, path := range tool.locations {
				tool.record.FileChanges = append(tool.record.FileChanges, ai.ExecutionFileChange{Path: path})
			}
		}
	}
}

// addFileChange 按稳定路径替换同一工具的重复文件变更。
func addFileChange(changes []ai.ExecutionFileChange, path string, diff *acp.ToolCallContentDiff) []ai.ExecutionFileChange {
	if index := slices.IndexFunc(changes, func(item ai.ExecutionFileChange) bool { return item.Path == path }); index >= 0 {
		changes[index] = fileChangePreview(path, diff.OldText, diff.NewText)
	} else if len(changes) < acpFileChanges {
		changes = append(changes, fileChangePreview(path, diff.OldText, diff.NewText))
	}
	return changes
}

// fileChangePreview 省略两侧相同的文件开头和结尾，预览优先保留变化文字。
func fileChangePreview(path string, before *string, after string) ai.ExecutionFileChange {
	change := ai.ExecutionFileChange{Path: path}
	if before != nil {
		old, next := changedLines(*before, after)
		preview, truncated := filePreview(old)
		change.Before, change.Truncated = &preview, truncated
		after = next
	}
	preview, truncated := filePreview(after)
	change.After, change.Truncated = &preview, change.Truncated || truncated
	return change
}

// changedLines 取两侧不同的整行，保留行尾，避免在长文件开头截断实际变更。
func changedLines(before, after string) (string, string) {
	oldLines, newLines := strings.SplitAfter(before, "\n"), strings.SplitAfter(after, "\n")
	for len(oldLines) > 0 && len(newLines) > 0 && oldLines[0] == newLines[0] {
		oldLines, newLines = oldLines[1:], newLines[1:]
	}
	for len(oldLines) > 0 && len(newLines) > 0 && oldLines[len(oldLines)-1] == newLines[len(newLines)-1] {
		oldLines, newLines = oldLines[:len(oldLines)-1], newLines[:len(newLines)-1]
	}
	return strings.Join(oldLines, ""), strings.Join(newLines, "")
}

// filePreview 按 UTF-8 字节截断展示文本，避免在多字节字符中间结束。
func filePreview(value string) (string, bool) {
	if len(value) <= acpFilePreviewBytes {
		return value, false
	}
	end := acpFilePreviewBytes
	for !utf8.RuneStart(value[end]) {
		end--
	}
	return strings.Clone(value[:end]), true
}

// logTail 保留最近的公开输出，既有行间空白和 Unicode 字符继续可读。
func logTail(text string) (string, bool) {
	if len(text) <= acpLogBytes {
		return text, false
	}
	start := len(text) - acpLogBytes
	for !utf8.RuneStart(text[start]) {
		start++
	}
	return strings.Clone(text[start:]), true
}

// plainText 去除 ANSI 控制序列，并保持状态以处理跨通知拆开的序列。
func (state *terminalOutputState) plainText(chunk string) string {
	var text strings.Builder
	for _, r := range chunk {
		switch *state {
		case terminalEscapeStart:
			switch r {
			case '[':
				*state = terminalCSI
			case ']', 'P', 'X', '^', '_':
				*state = terminalControlString
			default:
				*state = terminalText
			}
		case terminalCSI:
			if r >= 0x40 && r <= 0x7e {
				*state = terminalText
			}
		case terminalControlString:
			switch r {
			case '\x07', '\u009c':
				*state = terminalText
			case '\x1b':
				*state = terminalStringEscape
			}
		case terminalStringEscape:
			if r == '\\' {
				*state = terminalText
			} else {
				*state = terminalControlString
			}
		default:
			switch r {
			case '\x1b':
				*state = terminalEscapeStart
			case '\u009b':
				*state = terminalCSI
			case '\u0090', '\u0098', '\u009d', '\u009e', '\u009f':
				*state = terminalControlString
			default:
				if r == '\n' || r == '\t' || (!unicode.IsControl(r) && !unicode.Is(unicode.Cf, r)) {
					text.WriteRune(r)
				}
			}
		}
	}
	return text.String()
}
