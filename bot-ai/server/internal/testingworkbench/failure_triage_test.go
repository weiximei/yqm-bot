package testingworkbench

import (
	"strings"
	"testing"
	"time"
)

// TestFailureGroupNeedsMatchingRetest 确保通过发生在最新失败之后，且实际覆盖失败步骤与同一环境。
func TestFailureGroupNeedsMatchingRetest(t *testing.T) {
	base := Run{
		ID: "first", Created: time.Unix(1, 0), Status: Failed,
		Start: Start{ProjectID: "project", EnvironmentID: "qa", AssetID: "case"},
		Batches: []Batch{{AssetID: "case", Steps: []Step{
			{Name: "第一步", Action: Visible, Phase: Verify},
			{Name: "核对状态", Action: TextEquals, Phase: Verify},
		}}},
		Results: []StepResult{{Index: 1, Status: Failed, Diagnostic: &LocatorDiagnostic{Issue: LocatorMismatch}}},
	}
	later := base
	later.ID, later.Created = "later", time.Unix(2, 0)
	different := base
	different.ID, different.Start.EnvironmentID = "different", "other-env"
	retest := base
	retest.ID, retest.Previous, retest.Created, retest.Status = "retry", later.ID, time.Unix(3, 0), Passed
	retest.Results = []StepResult{{Index: 0, Status: Passed}}
	groups := groupFailures([]Run{base, later, different, retest})
	if len(groups) != 2 || len(groups[0].Occurrences) != 2 || groups[0].Resolved != nil {
		t.Fatalf("不同环境单独归组，复测必须实际通过失败步骤：%+v", groups)
	}
	retest.Results = append(retest.Results, StepResult{Index: 1, Status: Passed})
	groups = groupFailures([]Run{base, later, different, retest})
	if groups[0].Resolved == nil || groups[0].Resolved.RunID != "retry" {
		t.Fatalf("应关联已通过的复测报告：%+v", groups[0])
	}
	reopened := later
	reopened.ID, reopened.Created = "reopened", time.Unix(4, 0)
	groups = groupFailures([]Run{base, later, different, retest, reopened})
	if groups[0].Resolved != nil || groups[0].Occurrences[0].RunID != reopened.ID {
		t.Fatalf("同类失败再出现时需要重新验证：%+v", groups[0])
	}
}

// TestDefectSummaryUsesAllowlistedFields 检查分享文本保留必要位置和证据提示，避免现场内容泄漏。
func TestDefectSummaryUsesAllowlistedFields(t *testing.T) {
	run := Run{
		ID: "run", Status: Failed, Environment: Environment{Name: "QA private-input", Version: "qa-9"},
		Start:   Start{ProjectID: "project", Parameters: map[string]string{"name": "private-input"}},
		Batches: []Batch{{Steps: []Step{{Name: "private-input", Action: TextEquals, Value: "protected-expectation"}}}},
		Results: []StepResult{{
			Status: Failed, Actual: "protected-site-response", Diagnostic: &LocatorDiagnostic{Issue: LocatorMismatch},
		}},
	}
	summary := defectText(run, failurePoints(run)[0])
	for _, sensitive := range []string{"private-input", "protected-expectation", "protected-site-response"} {
		if strings.Contains(summary, sensitive) {
			t.Fatalf("摘要包含受保护内容：%s", sensitive)
		}
	}
	for _, field := range []string{"qa-9", "断言不符", "环节 1，步骤 1", "原报告 run"} {
		if !strings.Contains(summary, field) {
			t.Fatalf("摘要缺少关键信息：%s", field)
		}
	}
}
