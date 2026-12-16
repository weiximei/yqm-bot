package testingworkbench

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// CaseVariables 是版本化用例的入参和本轮可继承输出。
type CaseVariables struct {
	Inputs  []string `json:"inputs"`  // 在产生同名值前必须读取的变量。
	Outputs []string `json:"outputs"` // 收尾之前可供后续环节读取的变量。
}

// FlowIssueKind 定义编辑器的可编辑缺口与运行时输入提示。
type FlowIssueKind string

const (
	// FlowMissingMember 表示尚未选择同项目已保存用例。
	FlowMissingMember FlowIssueKind = "missing_member"
	// FlowForwardOutput 表示绑定引用只会在后续环节产生的输出。
	FlowForwardOutput FlowIssueKind = "forward_output"
	// FlowRunInput 表示开始试跑时需要从人员输入取得的参数。
	FlowRunInput FlowIssueKind = "run_input"
)

// FlowIssue 定位一个具体缺口，而不阻止保留尚未完成的草稿。
type FlowIssue struct {
	Kind    FlowIssueKind `json:"kind"`    // 缺口类别。
	Message string        `json:"message"` // 对应环节的可操作说明。
}

// FlowMemberInspection 是编辑器每个环节的固定引用、可用上游输出和待补项。
type FlowMemberInspection struct {
	CaseVariables
	Upstream []string    `json:"upstream"` // 环节开始时可绑定的前序输出。
	Issues   []FlowIssue `json:"issues"`   // 仅当前环节的输入缺口。
}

// FlowInspection 是完整有序流程的输入和可见缺口。
type FlowInspection struct {
	Members []FlowMemberInspection `json:"members"` // 按草稿现有顺序逐一对应环节。
	Inputs  []string               `json:"inputs"`  // 开始之前需填写的本轮变量。
}

// caseVariables 复用实际执行顺序，排除只能在流程收尾时产生的输出。
func caseVariables(def Definition) CaseVariables {
	steps := slices.DeleteFunc(ordered(def.Steps), func(step Step) bool { return step.Phase == Cleanup })
	return browserStepVariables(steps)
}

// InspectFlow 读取同项目的固定成员版本，校验指定顺序下的参数来源。
// 工作台通过 POST /api/v1/testing/flows/inspection 对照草稿和版本化用例。
func (s *Service) InspectFlow(ctx context.Context, projectID string, members []Member) (FlowInspection, error) {
	var project Project
	if err := s.repo.get(ctx, projectDoc, projectID, &project); err != nil {
		return FlowInspection{}, err
	}
	if len(members) > 30 {
		return FlowInspection{}, invalid("顺序环节超过数量限制")
	}
	return s.inspectFlow(ctx, projectID, members)
}

// inspectFlow 先取各用例契约，再按执行顺序跟踪输入和输出。
func (s *Service) inspectFlow(ctx context.Context, projectID string, members []Member) (FlowInspection, error) {
	return s.inspectFlowAssets(ctx, projectID, members, nil)
}

// inspectFlowAssets 核对已保存及准备一同提交的用例，沿用运行前的绑定规则。
func (s *Service) inspectFlowAssets(ctx context.Context, projectID string, members []Member, generated map[string]Asset) (FlowInspection, error) {
	result := FlowInspection{Members: make([]FlowMemberInspection, len(members)), Inputs: []string{}}
	lastOutput := map[string]int{}
	for i, member := range members {
		item := &result.Members[i]
		item.CaseVariables, item.Upstream, item.Issues = CaseVariables{Inputs: []string{}, Outputs: []string{}}, []string{}, []FlowIssue{}
		asset, staged := generated[member.ID]
		var err error
		if !staged {
			err = s.repo.get(ctx, assetDoc, member.ID, &asset)
		}
		if err != nil && !errors.Is(err, ErrMissing) {
			return result, err
		}
		if err == nil && asset.ProjectID == projectID && asset.Kind == Case && member.Version >= 0 {
			version := member.Version
			if version == 0 {
				version = currentDefinitionVersion
			}
			if def, err := definition(asset, version); err == nil {
				if def.SourceID != "" {
					def.Steps, err = s.resolveElements(ctx, projectID, def)
					if err != nil {
						return result, err
					}
				}
				item.CaseVariables = caseVariables(def)
				for _, output := range item.Outputs {
					if _, duplicate := lastOutput[output]; duplicate && member.MemberID != "" {
						return result, invalid("前序输出名称重复：" + output)
					}
					lastOutput[output] = i
				}
				continue
			}
		}
		item.Issues = append(item.Issues, FlowIssue{FlowMissingMember, "请选择已保存的同项目用例版本"})
	}
	var outputs []string
	available := make(map[string]bool)
	for i, member := range members {
		item := &result.Members[i]
		item.Upstream = append(item.Upstream, outputs...)
		var bound []string
		for name := range member.Bindings {
			bound = append(bound, name)
		}
		slices.Sort(bound)
		for _, name := range bound {
			for _, part := range stepParameter.FindAllStringSubmatch(member.Bindings[name], -1) {
				result.requireFlowValue(item, part[1], i, available, lastOutput)
			}
		}
		for _, name := range bound {
			available[name] = true
		}
		for _, name := range item.Inputs {
			result.requireFlowValue(item, name, i, available, lastOutput)
		}
		for _, name := range item.Outputs {
			if !slices.Contains(outputs, name) {
				outputs = append(outputs, name)
			}
			available[name] = true
		}
	}
	return result, nil
}

// requireFlowValue 限制绑定只依赖已经可用的值。未知且无后序生产者的值提示为本轮输入。
func (inspection *FlowInspection) requireFlowValue(item *FlowMemberInspection, name string, position int, available map[string]bool, lastOutput map[string]int) {
	if available[name] {
		return
	}
	if producer, found := lastOutput[name]; found && producer >= position {
		item.Issues = append(item.Issues, FlowIssue{FlowForwardOutput, fmt.Sprintf("%s 需要由前序环节输出，请调整绑定或顺序", name)})
		return
	}
	if !slices.Contains(inspection.Inputs, name) {
		inspection.Inputs = append(inspection.Inputs, name)
	}
	item.Issues = append(item.Issues, FlowIssue{FlowRunInput, fmt.Sprintf("开始运行前需要输入 %s", name)})
}
