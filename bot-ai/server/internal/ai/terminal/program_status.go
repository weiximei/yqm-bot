package terminal

import (
	"strings"

	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
)

const (
	// programStatusPrefix 是原生程序状态报告和能力探测共用的 OSC 序号。
	programStatusPrefix = "\x1b]7501;"
	// programStatusReply 只宣告工作台实际处理的状态和待操作类别。
	programStatusReply = programStatusPrefix + "?:states=idle,working,done,blocked,error:kinds=permission,question,auth\x1b\\"
	// programStatusLimit 有界处理跨输出帧的状态报告。
	programStatusLimit = 4096
)

// ProgramActivity 是已绑定原生终端报告的会话活动，只为侧栏提供实时显示。
type ProgramActivity string

const (
	// ProgramUnknown 表示尚未收到当前 CLI 的有效状态，可沿用归档状态。
	ProgramUnknown ProgramActivity = ""
	// ProgramIdle 表示 CLI 已停止当前操作，包括完成、失败和取消。
	ProgramIdle ProgramActivity = "idle"
	// ProgramWorking 表示 CLI 仍在执行，公开正文到达后仍可继续。
	ProgramWorking ProgramActivity = "working"
	// ProgramPermission 表示 CLI 正在等待用户授权。
	ProgramPermission ProgramActivity = "permission"
	// ProgramQuestion 表示 CLI 正在等待用户回答。
	ProgramQuestion ProgramActivity = "question"
	// ProgramBlocked 表示 CLI 正在等待用户处理其他交互。
	ProgramBlocked ProgramActivity = "blocked"
)

// programStatusScanner 只处理当前 PTY 的根状态协议，屏幕内容不参与状态推断。
type programStatusScanner struct {
	// format 限定可接受的原生程序身份。
	format terminalhistory.HistoryFormat
	// tail 保存尚未收齐的协议前缀或报告，受长度限制。
	tail string
}

// scan 检查原生输出中的完整协议帧，返回最后一个有效状态及是否需要应答探测。
func (scanner *programStatusScanner) scan(output string) (ProgramActivity, bool) {
	data := scanner.tail + output
	scanner.tail = ""
	activity, probe := ProgramUnknown, false
	for data != "" {
		start := strings.Index(data, programStatusPrefix)
		if start < 0 {
			for size := min(len(data), len(programStatusPrefix)-1); size > 0; size-- {
				if strings.HasSuffix(data, programStatusPrefix[:size]) {
					scanner.tail = programStatusPrefix[:size]
					break
				}
			}
			break
		}
		body := data[start+len(programStatusPrefix):]
		end := strings.IndexAny(body, "\x07\x1b")
		if end < 0 || (end == len(body)-1 && body[end] == '\x1b') {
			if len(body)+len(programStatusPrefix) < programStatusLimit {
				scanner.tail = strings.Clone(data[start:])
			} else if end >= 0 {
				scanner.tail = "\x1b"
			}
			break
		}
		terminator := 1
		if body[end] == '\x1b' {
			if body[end+1] != '\\' {
				data = body[end:]
				continue
			}
			terminator = 2
		}
		if len(programStatusPrefix)+end+terminator <= programStatusLimit {
			if body[:end] == "?" {
				probe = true
			} else if current := scanner.report(body[:end]); current != ProgramUnknown {
				activity = current
			}
		}
		data = body[end+terminator:]
	}
	return activity, probe
}

// report 只读取根程序状态和待操作类别，忽略报告附带的文本、标题和进度。
func (scanner *programStatusScanner) report(body string) ProgramActivity {
	var app, id, state, kind string
	for pair := range strings.SplitSeq(body, ":") {
		key, value, _ := strings.Cut(pair, "=")
		switch key {
		case "app":
			app = value
		case "id":
			id = value
		case "state":
			state = value
		case "kind":
			kind = value
		}
	}
	if id != "" || !scanner.ownsApp(app) {
		return ProgramUnknown
	}
	switch state {
	case "idle", "done", "error", "clear":
		return ProgramIdle
	case "working":
		return ProgramWorking
	case "blocked":
		switch kind {
		case "permission":
			return ProgramPermission
		case "question":
			return ProgramQuestion
		default:
			return ProgramBlocked
		}
	default:
		return ProgramUnknown
	}
}

// ownsApp 避免把本终端内其他程序的报告映射成当前 Agent 的活动。
func (scanner *programStatusScanner) ownsApp(app string) bool {
	switch scanner.format {
	case terminalhistory.HistoryClaude:
		return app == "claude-code" || app == "claude"
	case terminalhistory.HistoryCodex:
		return app == "codex"
	case terminalhistory.HistoryAntigravity:
		return app == "antigravity" || app == "antigravity-cli" || app == "agy"
	case terminalhistory.HistoryPi:
		return app == "pi"
	default:
		return false
	}
}
