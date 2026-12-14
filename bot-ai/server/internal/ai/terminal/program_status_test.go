package terminal

import (
	"strings"
	"testing"

	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
)

// TestProgramStatusScanner 验证四种原生状态、碎片化输出、无关程序和超长报告。
func TestProgramStatusScanner(t *testing.T) {
	for format, app := range map[terminalhistory.HistoryFormat]string{
		terminalhistory.HistoryClaude: "claude-code", terminalhistory.HistoryCodex: "codex", terminalhistory.HistoryAntigravity: "antigravity", terminalhistory.HistoryPi: "pi",
	} {
		t.Run(string(format), func(t *testing.T) {
			scanner := programStatusScanner{format: format}
			if got, probe := scanner.scan("screen output\x1b]75"); got != ProgramUnknown || probe {
				t.Fatalf("不完整前缀不得改变状态：%q %v", got, probe)
			}
			if got, probe := scanner.scan("01;?\x1b\\"); got != ProgramUnknown || !probe {
				t.Fatalf("应识别跨帧能力探测：%q %v", got, probe)
			}
			steps := []struct {
				output string
				want   ProgramActivity
			}{
				{"普通输出 state=working:app=" + app, ProgramUnknown},
				{programStatusPrefix + "state=done:app=other\a", ProgramUnknown},
				{programStatusPrefix + "state=done:id=subtask:app=" + app + "\a", ProgramUnknown},
				{programStatusPrefix + "state=working:app=" + app + "\a", ProgramWorking},
				{programStatusPrefix + "state=blocked:kind=permission:app=" + app + "\x1b", ProgramUnknown},
				{"\\", ProgramPermission},
				{programStatusPrefix + "state=blocked:kind=question:app=" + app + "\a", ProgramQuestion},
				{programStatusPrefix + "state=blocked:kind=auth:app=" + app + "\a", ProgramBlocked},
				{programStatusPrefix + "state=done:app=" + app + ":msg=" + strings.Repeat("a", programStatusLimit) + "\a", ProgramUnknown},
				{programStatusPrefix + "state=done:app=" + app + "\a", ProgramIdle},
			}
			for _, step := range steps {
				if got, probe := scanner.scan(step.output); got != step.want || probe {
					t.Fatalf("程序状态得到 %q %v，期望 %q", got, probe, step.want)
				}
			}
		})
	}
}
