package testingworkbench

import (
	"context"
	"encoding/json"
	"strings"
)

// EvidenceSummary 在同一环境和部署按规则合并，覆盖、可运行与已通过独立计数。
type EvidenceSummary struct {
	Total    int `json:"total"`    // 当前有效预期数。
	Covered  int `json:"covered"`  // 已核对执行定义的规则数。
	Ready    int `json:"ready"`    // 可纳入验收数。
	Passed   int `json:"passed"`   // 当前部署具有有效通过证据的数量。
	Excluded int `json:"excluded"` // 最近一次运行未选择或无法纳入的数量。
}

// planDigest 仅接受由领域构造的可序列化快照，包含元素解析结果及环节绑定。
func planDigest(v any) string {
	body, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return sourceFingerprint(string(body))
}

// groupBounds 由浏览器上下文边界定位一整条流程，避免单个成员被拆开结算。
func groupBounds(batches []Batch, i int) (int, int) {
	start, end := i, i+1
	for start > 0 && !batches[start].Reset {
		start--
	}
	for end < len(batches) && !batches[end].Reset {
		end++
	}
	return start, end
}

// verificationFlow 重新解析当前定义、输入和执行顺序。未就绪的依赖不能靠手动输入跳过。
func (s *Service) verificationFlow(ctx context.Context, a Asset) ([]Batch, []string, error) {
	d := activeDefinition(a)
	inspected, err := s.inspectFlow(ctx, a.ProjectID, d.Members)
	if err != nil {
		return nil, nil, err
	}
	for _, m := range inspected.Members {
		for _, issue := range m.Issues {
			if issue.Kind != FlowRunInput {
				return nil, nil, invalid(issue.Message)
			}
		}
	}
	batches, err := s.plan(ctx, a, currentDefinitionVersion)
	if err != nil {
		return nil, nil, err
	}
	for i := range batches {
		batches[i].Steps = ordered(batches[i].Steps)
	}
	return batches, inspected.Inputs, nil
}

// flowItem 核对整条流程而非按显示名称猜测成员。
func (s *Service) flowItem(ctx context.Context, a Asset, env Environment, item TaskAcceptanceItem) (TaskAcceptanceItem, error) {
	binding := item.Requirement.Verification
	batches, inputs, err := s.verificationFlow(ctx, a)
	if err != nil || a.Current == nil || binding.Revision != a.Current.Revision || len(bindAssertionResults(binding, batches)) == 0 {
		item.Reason = "编排、成员或元素已变化，请重新核对流程断言"
		return item, nil
	}
	item.covered = true
	for _, b := range batches {
		if item.Reason = environmentIssue(env, b.DataSources, b.Steps); item.Reason != "" {
			return item, nil
		}
	}
	if len(inputs) > 32 {
		item.Reason = "流程输入超过上限"
		return item, nil
	}
	item.Revision, item.Name, item.Parameters = a.Current.Revision, a.Current.Definition.Name, inputs
	item.Included, item.batches, item.Digest = true, batches, binding.Digest
	return item, nil
}

// environmentIssue 在用例和流程预览中统一检查环境限定，避免把未配置凭据算作可运行。
func environmentIssue(env Environment, data []DraftDataSource, steps []Step) string {
	for _, source := range data {
		if source.Kind == DraftDataFixture && source.Environment != "" && source.Environment != env.ID {
			return "登记的测试夹具不适用本次验收环境"
		}
	}
	for _, step := range steps {
		if strings.HasPrefix(step.Value, "{{credential.") && env.CredentialRef == "" {
			return "测试环境未选择凭据引用"
		}
	}
	return ""
}

// summarize 按最新匹配的实测部署逐条收集证据。只比较实际依赖的参数，避免拼接不同输入组的成功结果。
func (s *Service) summarize(ctx context.Context, task DevelopmentTask, p *TaskAcceptance) error {
	totals := EvidenceSummary{Total: len(p.Items)}
	pending := map[string]*TaskAcceptanceItem{}
	for i := range p.Items {
		item := &p.Items[i]
		item.Outcome, item.LastRun = "", ""
		if item.covered {
			totals.Covered++
		}
		if item.Included {
			totals.Ready++
			pending[item.Requirement.ID] = item
		}
	}
	inputs := map[string]string{}
	latest := true
	err := s.repo.taskEvidence(ctx, task.ID, p.Environment.ID, func(run Run) bool {
		if run.Deployment == nil || run.Deployment.Version != p.Environment.Version || run.Environment != p.Environment || run.Start.ProjectID != task.ProjectID {
			return true
		}
		if latest {
			totals.Excluded = totals.Total
			latest = false
			for _, entry := range run.Acceptance {
				if entry.Included && pending[entry.Requirement.ID] != nil {
					totals.Excluded--
				}
			}
		}
		for _, entry := range run.Acceptance {
			item := pending[entry.Requirement.ID]
			if !entry.Included || item == nil || entry.Digest != item.Digest || entry.Requirement.Expected != item.Requirement.Expected || planDigest(entry.Requirement.Verification) != planDigest(item.Requirement.Verification) {
				continue
			}
			matches := true
			for _, key := range item.Parameters {
				value, ok := run.Start.Parameters[key]
				if other, seen := inputs[key]; !ok || seen && other != value {
					matches = false
					break
				}
			}
			if !matches {
				continue
			}
			for _, key := range item.Parameters {
				inputs[key] = run.Start.Parameters[key]
			}
			item.LastRun = run.ID
			item.Outcome = ruleOutcome(run, entry)
			if item.Outcome == Passed {
				totals.Passed++
			}
			delete(pending, entry.Requirement.ID)
		}
		return len(pending) > 0
	})
	p.Summary = totals
	return err
}

// ruleOutcome 只认完整的断言结果，同一共享上下文内的前置和收尾失败阻止通过。
func ruleOutcome(run Run, a Acceptance) Outcome {
	if len(a.Evidence) == 0 || run.Status == Interrupted || run.Status == Canceled {
		return Blocked
	}
	for _, ref := range a.Evidence {
		if ref.Batch < 0 || ref.Batch >= len(run.Batches) {
			return Blocked
		}
		start, end := groupBounds(run.Batches, ref.Batch)
		found := false
		completed := map[[2]int]bool{}
		for _, r := range run.Results {
			if r.Batch < start || r.Batch >= end {
				continue
			}
			if r.Batch == ref.Batch && r.Index == ref.Index {
				if r.Status == Failed {
					return Failed
				}
				found = r.Status == Passed
			}
			if r.Index < 0 || r.Index >= len(run.Batches[r.Batch].Steps) {
				return Blocked
			}
			completed[[2]int{r.Batch, r.Index}] = r.Status == Passed
			if r.Status != Passed && run.Batches[r.Batch].Steps[r.Index].Phase != Verify {
				return Blocked
			}
		}
		// 进程异常退出可能只有断言结果，没有清理记录。
		for batch := start; batch < end; batch++ {
			for index, step := range run.Batches[batch].Steps {
				if step.Phase == Cleanup && !completed[[2]int{batch, index}] {
					return Blocked
				}
			}
		}
		if !found {
			return Blocked
		}
	}
	return Passed
}

// FlowAssertions 返回当前正式流程中可核对的断言，浏览器提交时须回传摘要。
// 示例 POST /api/v1/testing/flow-assertions，传 projectId 和 id。
func (s *Service) FlowAssertions(ctx context.Context, project, id string) ([]FlowAssertion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var a Asset
	if err := s.repo.get(ctx, assetDoc, id, &a); err != nil {
		return nil, err
	}
	if a.ProjectID != project || a.Kind != Flow {
		return nil, ErrMissing
	}
	if a.Current == nil || a.Current.Revision != a.Revision {
		return nil, invalid("请先保存当前编排")
	}
	batches, _, err := s.verificationFlow(ctx, a)
	if err != nil {
		return nil, err
	}
	digest := planDigest(batches)
	out := []FlowAssertion{}
	for _, b := range batches {
		for i, step := range b.Steps {
			if verifiesRule(step) {
				out = append(out, FlowAssertion{b.MemberID, b.Name, step.ID, step.Name, i, digest})
			}
		}
	}
	return out, nil
}

// FlowAssertion 仅披露核对需要的业务名称与稳定坐标。
type FlowAssertion struct {
	MemberID    string `json:"memberId"`    // 编排内身份。
	MemberName  string `json:"memberName"`  // 用例名称。
	AssertionID string `json:"assertionId"` // V1 步骤为空。
	Name        string `json:"name"`        // 断言名称。
	Index       int    `json:"index"`       // 实际冻结下标。
	Digest      string `json:"digest"`      // 当前计划校验值。
}
