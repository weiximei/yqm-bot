package consolidation

import (
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// TestReceipts 检查显式成功、失败优先、权限事件和未知命令隔离。
func TestReceipts(t *testing.T) {
	zero, one := 0, 1
	good := ai.ExecutionRecord{ID: "one", Title: string(GoTest), Kind: ai.ExecutionTool, Operation: ai.ExecutionRun, State: ai.ExecutionCompleted, ExitCode: &zero}
	for _, check := range []Check{GoTest, NPMTest, NPMTypes, NPMLint, PNPMTest, PNPMTypes, PNPMLint} {
		r := good
		r.Title = string(check)
		if out := Receipts([]ai.ExecutionRecord{r, r}); len(out) != 1 || !out[check] {
			t.Fatal(out)
		}
	}
	unknown, permission, read, missing, cancelled, empty := good, good, good, good, good, good
	unknown.Title += " && echo extra"
	permission.Kind = ai.ExecutionPermission
	read.Operation = ai.ExecutionRead
	missing.ExitCode = nil
	cancelled.State = ai.ExecutionCancelled
	empty.ID = ""
	if out := Receipts([]ai.ExecutionRecord{unknown, permission, read, missing, cancelled, empty}); len(out) != 0 {
		t.Fatal(out)
	}
	failed, nonzero, signal := good, good, good
	failed.State = ai.ExecutionFailed
	nonzero.ExitCode = &one
	signal.ExitSignal = "TERM"
	for _, bad := range []ai.ExecutionRecord{failed, nonzero, signal} {
		bad.ID = "two"
		for _, items := range [][]ai.ExecutionRecord{{bad, good}, {good, bad}} {
			if passed, ok := Receipts(items)[GoTest]; !ok || passed {
				t.Fatal(items)
			}
		}
	}
}
