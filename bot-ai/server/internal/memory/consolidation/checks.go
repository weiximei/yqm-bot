package consolidation

import (
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// Check 仅允许已知开发检查的完整标题。匹配结果只作为说明文字，不能用于执行命令。
type Check string

const (
	// GoTest 代表当前项目 Go 包回归。
	GoTest Check = "go test ./..."
	// NPMTest 代表 npm 测试脚本。
	NPMTest Check = "npm test"
	// NPMTypes 代表 npm 类型检查。
	NPMTypes Check = "npm run typecheck"
	// NPMLint 代表 npm 规范检查。
	NPMLint Check = "npm run lint"
	// PNPMTest 代表 pnpm 测试脚本。
	PNPMTest Check = "pnpm test"
	// PNPMTypes 代表 pnpm 类型检查。
	PNPMTypes Check = "pnpm typecheck"
	// PNPMLint 代表 pnpm 规范检查。
	PNPMLint Check = "pnpm lint"
)

// Topic 以固定映射隔离脚本名称和用户自由文本，空值拒绝采纳。
func (c Check) Topic() string {
	switch c {
	case GoTest:
		return "Go 回归测试"
	case NPMTest, PNPMTest:
		return "项目测试"
	case NPMTypes, PNPMTypes:
		return "类型检查"
	case NPMLint, PNPMLint:
		return "代码规范检查"
	default:
		return ""
	}
}

// Receipts 按一次原始任务归并工具回执。键不存在表示没有明确结论，失败优先。
// 不从聊天文字、工具日志或命令片段猜测成功，也不读取文件。
//
//	results := consolidation.Receipts(turn.ExecutionRecords)
func Receipts(records []ai.ExecutionRecord) map[Check]bool {
	out := map[Check]bool{}
	for _, r := range records {
		c := Check(r.Title)
		if c.Topic() == "" || r.ID == "" || r.Kind != ai.ExecutionTool || r.Operation != ai.ExecutionRun {
			continue
		}
		switch r.State {
		case ai.ExecutionFailed:
			out[c] = false
		case ai.ExecutionCompleted:
			if r.ExitSignal != "" || r.ExitCode != nil && *r.ExitCode != 0 {
				out[c] = false
			} else if r.ExitCode != nil {
				if _, seen := out[c]; !seen {
					out[c] = true
				}
			}
		}
	}
	return out
}
