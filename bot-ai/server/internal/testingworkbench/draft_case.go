package testingworkbench

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// CaseDraftField 枚举 AI 草稿可逐项补齐的内容。
type CaseDraftField string

const (
	CaseDraftSteps    CaseDraftField = "steps"         // 整份步骤列表尚未确定。
	CaseDraftName     CaseDraftField = "name"          // 步骤缺少名称。
	CaseDraftPath     CaseDraftField = "path"          // 导航或断言缺少站内路径。
	CaseDraftTarget   CaseDraftField = "target"        // 操作缺少当前策略使用的定位值。
	CaseDraftExpected CaseDraftField = "expected_text" // 文本断言缺少预期。
	CaseDraftOutput   CaseDraftField = "output"        // 读取步骤缺少输出名。
	CaseDraftFixture  CaseDraftField = "fixture"       // 上传缺少项目夹具名。
)

// CaseDraftGap 定位当前修订的一项待补信息。
type CaseDraftGap struct {
	Step  int            `json:"step"`  // 从 1 开始的步骤号；整份步骤缺失时为 0。
	Field CaseDraftField `json:"field"` // 当前缺少的字段。
}

// CaseDraftAnswer 是用户针对当前草稿缺项确认的值。
type CaseDraftAnswer struct {
	CaseDraftGap        // 原步骤的位置与目标字段。
	Value        string `json:"value"` // 已确认的文本；整份空草稿使用操作与预期描述。
}

// caseDraftGaps 根据实际草稿定位空字段，由服务计算，客户端提交的缺项不能覆盖它。
func caseDraftGaps(d Definition, requireExpected bool) []CaseDraftGap {
	if len(d.Steps) == 0 {
		return []CaseDraftGap{{Step: 0, Field: CaseDraftSteps}}
	}
	var gaps []CaseDraftGap
	for i, st := range d.Steps {
		number := i + 1
		if strings.TrimSpace(st.Name) == "" {
			gaps = append(gaps, CaseDraftGap{number, CaseDraftName})
		}
		switch st.Action {
		case Open, HTTPStatus, HTTPRequest, URLEquals:
			if strings.TrimSpace(st.Value) == "" {
				gaps = append(gaps, CaseDraftGap{number, CaseDraftPath})
			}
		case Click, Fill, SelectOption, ManualInput, Read, Visible, Actionable, TextEquals,
			Hover, DoubleClick, RightClick, Drag, Check, Uncheck, Upload, Download,
			Hidden, ValueEquals, AttributeEquals, CountEquals, Checked, Unchecked, Disabled:
			if strings.TrimSpace(st.Target) == "" {
				gaps = append(gaps, CaseDraftGap{number, CaseDraftTarget})
			}
		}
		if requireExpected && st.Action == TextEquals && strings.TrimSpace(st.Value) == "" {
			gaps = append(gaps, CaseDraftGap{number, CaseDraftExpected})
		}
		if st.Action == Read && !identifier.MatchString(st.Output) {
			gaps = append(gaps, CaseDraftGap{number, CaseDraftOutput})
		}
		if st.Action == Upload && st.Value == "" {
			gaps = append(gaps, CaseDraftGap{number, CaseDraftFixture})
		}
	}
	return gaps
}

// caseAssetGaps 兼容旧草稿的必填缺项。旧用例允许将空文本作为预期，继续沿用该语义。
func caseAssetGaps(asset Asset) []CaseDraftGap {
	if asset.Kind != Case || len(asset.DraftGaps) > 0 {
		return asset.DraftGaps
	}
	return caseDraftGaps(asset.Draft, false)
}

// draftCase 生成新用例，或仅在同一修订下应用本轮用户明确补填的缺项。
func (s *Service) draftCase(ctx context.Context, request CaseDraftRequest, progress draftProgress) (Asset, error) {
	project, goal, connection := request.ProjectID, request.Goal, request.ConnectionID
	source := draftContext{DraftReferences: request.DraftReferences, progress: progress, automatic: true}
	if request.Resume == nil {
		if request.UseExisting == nil || *request.UseExisting {
			if asset, err := s.exactDraftCase(ctx, project, goal, request.Module); err != nil || asset.ID != "" {
				return asset, err
			}
		}
		asset, err := s.propose(ctx, project, goal, request.Module, connection, source)
		if err != nil {
			return Asset{}, err
		}
		if strings.TrimSpace(asset.Draft.Goal) == "" {
			asset.Draft.Goal = goal
		}
		progress.mark(DraftSaving)
		return s.saveAsset(ctx, project, asset, saveAIDraft)
	}
	prior, err := s.resumableDraftAsset(ctx, project, Case, *request.Resume)
	if err != nil {
		return Asset{}, err
	}
	prior.DraftGaps = caseAssetGaps(prior)
	if len(prior.DraftGaps) == 0 {
		return Asset{}, invalid("此用例没有可续生成的缺项")
	}
	answers, err := caseDraftAnswers(prior.DraftGaps, request.CaseAnswers)
	if err != nil {
		return Asset{}, err
	}
	if len(prior.Draft.Steps) == 0 {
		// 整份步骤尚为空时，继续复用现有生成策略，保留其定位证据核验。
		proposal, err := s.propose(ctx, project, goal+"\n用户补充的操作与预期："+answers[0].Value,
			prior.Draft.Module, connection, source)
		if err != nil {
			return Asset{}, err
		}
		if len(proposal.Draft.Steps) == 0 {
			return Asset{}, invalid("还无法生成步骤，请补充明确的页面、操作目标和预期结果")
		}
		if prior.Draft.SourceID == "" {
			prior.Draft.SourceID = proposal.Draft.SourceID
		}
		prior.Draft.Steps, prior.Draft.DataSources = proposal.Draft.Steps, proposal.Draft.DataSources
	} else if err := s.completeCaseFields(ctx, &prior.Draft, answers, connection, progress); err != nil {
		return Asset{}, err
	}
	progress.mark(DraftSaving)
	order := make([]int, len(prior.Draft.Steps))
	for i := range order {
		order[i] = i
		// 空列表续生成时，新增步骤没有对应的旧 YAML 节点。
		if prior.DraftGaps[0].Field == CaseDraftSteps {
			order[i] = -1
		}
	}
	return s.saveAssetSource(ctx, project, prior, saveAIDraft, &AssetYAMLEdit{StepOrder: order})
}

// resumableDraftAsset 检查生成目标的归属、种类和修订。最终保存会再次检查修订。
func (s *Service) resumableDraftAsset(ctx context.Context, project string, kind AssetKind, resume DraftRevision) (Asset, error) {
	var prior Asset
	if err := s.repo.get(ctx, assetDoc, resume.ID, &prior); err != nil {
		return Asset{}, err
	}
	if prior.ProjectID != project || prior.Kind != kind {
		return Asset{}, ErrMissing
	}
	if prior.Revision != resume.Revision {
		return Asset{}, fmt.Errorf("%w: 草稿已修改，请重新读取后再补齐", ErrConflict)
	}
	return prior, nil
}

// caseDraftAnswers 拒绝越界、重复以及覆盖已确认内容的补填请求。
func caseDraftAnswers(gaps []CaseDraftGap, answers []CaseDraftAnswer) ([]CaseDraftAnswer, error) {
	if len(answers) == 0 || len(answers) > len(gaps) {
		return nil, &DraftInputError{Field: DraftInputCaseAnswers, Message: "补填项超出当前草稿的待补信息，请重新核对"}
	}
	seen := make(map[CaseDraftGap]bool, len(answers))
	total := 0
	for i := range answers {
		answer := &answers[i]
		if answer.Field != CaseDraftExpected {
			answer.Value = strings.TrimSpace(answer.Value)
		}
		total += len(answer.Value)
		if strings.TrimSpace(answer.Value) == "" || len(answer.Value) > 4000 || total > 8000 ||
			seen[answer.CaseDraftGap] || !slices.Contains(gaps, answer.CaseDraftGap) {
			return nil, &DraftInputError{Field: DraftInputCaseAnswers, Message: "补填内容为空、过长、重复或对应的缺项已变化，请重新核对"}
		}
		seen[answer.CaseDraftGap] = true
	}
	return answers, nil
}

// completeCaseFields 让模型处理用户已确认的内容，服务只应用原缺项中的有限字段。
func (s *Service) completeCaseFields(ctx context.Context, draft *Definition, answers []CaseDraftAnswer, connection string, progress draftProgress) error {
	progress.mark(DraftReferencesStage)
	type item struct {
		CaseDraftAnswer
		Action Action `json:"action"` // 当前步骤动作，模型不得修改。
	}
	items := make([]item, len(answers))
	allowed := make(map[CaseDraftGap]string, len(answers))
	for i, answer := range answers {
		items[i] = item{CaseDraftAnswer: answer, Action: draft.Steps[answer.Step-1].Action}
		allowed[answer.CaseDraftGap] = answer.Value
	}
	payload, _ := json.Marshal(items) // 仅有具名文本及有限步骤字段。
	prompt := "仅输出 JSON {\"updates\":[{\"step\":1,\"field\":\"target\",\"value\":\"...\"}]}。禁止使用工具。下方是用户已经确认的待补字段；只能精确复制用户提供的 step、field、value，不能改写内容、填其它字段、重排或新增步骤。不适合该动作的项可以省略。"
	var proposed struct {
		Updates []CaseDraftAnswer `json:"updates"` // 仅包含本轮允许的补填项。
	}
	if err := s.requestDraftJSON(ctx, connection, nil, prompt, "单用例待补项："+string(payload), &proposed, progress); err != nil {
		return err
	}
	if len(proposed.Updates) == 0 || len(proposed.Updates) > len(allowed) {
		return invalid("AI 未提供可应用的补填内容，请核对后重试")
	}
	for _, update := range proposed.Updates {
		if value, ok := allowed[update.CaseDraftGap]; !ok || value != update.Value {
			return invalid("AI 返回了未经确认、重复或已确认的字段，草稿完全保留")
		}
		delete(allowed, update.CaseDraftGap)
		step := &draft.Steps[update.Step-1]
		switch update.Field {
		case CaseDraftName:
			step.Name = update.Value
		case CaseDraftTarget:
			step.Target = update.Value
		case CaseDraftExpected:
			step.Value = update.Value
		case CaseDraftPath:
			if !validBrowserPath(stepParameter.ReplaceAllString(update.Value, "value")) {
				return invalid("请填写同源站内路径")
			}
			step.Value = update.Value
		case CaseDraftOutput:
			if !identifier.MatchString(update.Value) {
				return invalid("请填写合法的输出变量名")
			}
			step.Output = update.Value
		case CaseDraftFixture:
			if !fixtureName.MatchString(update.Value) {
				return invalid("请填写项目 fixtures 下的固定文件名")
			}
			step.Value = update.Value
		}
	}
	return validateDraft(Case, *draft, false)
}
