package testingworkbench

import (
	"context"
	"slices"
)

// verifiesRule 判定能作为业务证据的验证动作。打开页面、读值和截图自身不形成断言。
func verifiesRule(step Step) bool {
	if step.Phase != Verify {
		return false
	}
	switch step.Action {
	case TextEquals:
		return step.Value != ""
	case Download:
		return step.Value != "" || step.ExpectedSHA256 != "" || step.ExpectedDownloadText != nil
	case Visible, Actionable, HTTPStatus, URLEquals, Hidden, ValueEquals, AttributeEquals, CountEquals, Checked, Unchecked, Disabled, HTTPRequest:
		return true
	default:
		return false
	}
}

// validAssertionSteps 在已冻结执行顺序上检查引用存在、唯一且均为实际断言。
func validAssertionSteps(steps []Step, chosen []int) bool {
	if len(chosen) == 0 || len(chosen) > len(steps) {
		return false
	}
	previous := -1
	for _, index := range chosen {
		if index <= previous || index >= len(steps) || !verifiesRule(steps[index]) {
			return false
		}
		previous = index
	}
	return true
}

// BindVerification 保存人员选中的规则断言。版本或业务预期已经变化时返回冲突。
// 通过 PUT /api/v1/testing/tasks/{id}/requirements/{requirement}/verification 提交断言索引。
func (s *Service) BindVerification(ctx context.Context, taskID, requirementID string, input RuleVerification) (DevelopmentTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var task DevelopmentTask
	if err := s.repo.get(ctx, taskDoc, taskID, &task); err != nil {
		return task, err
	}
	for i := range task.Requirements {
		rule := &task.Requirements[i]
		if rule.ID != requirementID || rule.Superseded {
			continue
		}
		if rule.Expected == "" || rule.CoverageRevision != input.RuleRevision {
			return task, ErrConflict
		}
		var asset Asset
		if err := s.repo.get(ctx, assetDoc, input.AssetID, &asset); err != nil {
			return task, err
		}
		if asset.ProjectID != task.ProjectID || asset.Kind != Case && asset.Kind != Flow {
			return task, ErrMissing
		}
		if input.Version < 0 || (input.Version == 0 && input.Revision != asset.Revision) || (input.Version > 0 && input.Revision != 0) {
			return task, ErrConflict
		}
		def, err := definition(asset, input.Version)
		if err != nil {
			return task, err
		}
		expected := input.Digest
		input.Digest = ""
		input.Assertions = nil
		if asset.Kind == Flow {
			if input.Version != 0 || asset.Current == nil || asset.Current.Revision != asset.Revision {
				return task, invalid("请先保存当前编排")
			}
			batches, _, err := s.verificationFlow(ctx, asset)
			if err != nil {
				return task, err
			}
			pos := slices.IndexFunc(batches, func(b Batch) bool { return b.MemberID == input.MemberID })
			if pos < 0 {
				return task, invalid("请指定流程中的验证环节")
			}
			def = Definition{Name: asset.Draft.Name, Steps: batches[pos].Steps}
			input.Digest = planDigest(batches)
			if expected == "" || expected != input.Digest {
				return task, ErrConflict
			}
		} else if input.MemberID != "" {
			return task, ErrInput
		} else if def.SourceID != "" {
			steps, err := s.resolveElements(ctx, task.ProjectID, def)
			if err != nil {
				return task, err
			}
			input.Digest = planDigest(steps)
		}
		if _, err := validateBrowserSteps(def.Steps, "", 0, true); err != nil {
			return task, err
		}
		input.Steps = slices.Clone(input.Steps)
		slices.Sort(input.Steps)
		if !validAssertionSteps(ordered(def.Steps), input.Steps) {
			return task, invalid("请选择验证阶段的实际断言；打开页面或截图不能作为规则验收依据")
		}
		for _, n := range input.Steps {
			if id := ordered(def.Steps)[n].ID; id != "" {
				input.Assertions = append(input.Assertions, id)
			}
		}
		rule.AssetID, rule.Verification = asset.ID, &input
		rule.Coverage = CoverageExisting
		if input.Version == 0 {
			rule.Coverage = CoverageDraft
		}
		return task, s.repo.save(ctx, taskDoc, task.ID, task)
	}
	return task, ErrMissing
}

// bindAssertionResults 将人员绑定转换为本次计划坐标。套件重复运行同一版本时，均需完成对应断言。
func bindAssertionResults(binding *RuleVerification, batches []Batch) []AssertionResultRef {
	if binding == nil {
		return nil
	}
	var evidence []AssertionResultRef
	for index, batch := range batches {
		if binding.MemberID != "" {
			if batch.FlowID != binding.AssetID || batch.MemberID != binding.MemberID {
				continue
			}
			start, end := groupBounds(batches, index)
			if planDigest(batches[start:end]) != binding.Digest {
				continue
			}
		} else if batch.AssetID != binding.AssetID || batch.Version != binding.Version || batch.Revision != binding.Revision {
			continue
		}
		if !validAssertionSteps(batch.Steps, binding.Steps) {
			continue
		}
		for _, step := range binding.Steps {
			evidence = append(evidence, AssertionResultRef{Batch: index, Index: step})
		}
	}
	return evidence
}
