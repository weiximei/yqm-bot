package testingworkbench

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// TaskAcceptance 是运行前可复核的任务快照，令牌固定派生的用例版本和目标环境。
type TaskAcceptance struct {
	Summary     EvidenceSummary      `json:"summary"`     // 当前部署的逐规则合并计数。
	Token       string               `json:"token"`       // 提交时重新校验，不作为身份凭据。
	Revision    int                  `json:"revision"`    // 本轮已确认的需求版本。
	Environment Environment          `json:"environment"` // 任务关联的部署环境，无登录凭据明文。
	Items       []TaskAcceptanceItem `json:"items"`       // 现行规则、对应资产及暂时待验收的原因。
}

// TaskAcceptanceItem 表示规则能否纳入验收，以及可用于本轮的版本与输入名称。
type TaskAcceptanceItem struct {
	Acceptance
	Name       string   `json:"name"`              // 对应用例名称，尚未覆盖时为空。
	Version    int      `json:"version"`           // 可用的正式用例版本，草稿快照为 0。
	Revision   int      `json:"revision"`          // 草稿修订号，正式版本或不可运行时为 0。
	Parameters []string `json:"parameters"`        // 现场需要提供的输入名称，实际值不参与预览。
	LastRun    string   `json:"lastRun,omitempty"` // 同一范围最近的有效报告。
	Outcome    Outcome  `json:"outcome,omitempty"` // 本规则最近实测结果，空值待测。
	covered    bool     // 核对过的断言和依赖仍然有效，环境未就绪时也可计入覆盖。
	batches    []Batch  // 验收确认后复制到执行队列，不在预览披露步骤。
}

// stepParameter 与浏览器的表达式语法一致，只提取命名参数。
var stepParameter = regexp.MustCompile(`\{\{([A-Za-z_][A-Za-z0-9_.-]*)\}\}`)

// PreviewTaskAcceptance 读取任务和关联环境，无副作用。返回值可交给 StartRun 提交。
// 参考 GET /api/v1/testing/tasks/{id}/acceptance，再向 POST /api/v1/testing/runs 提交 start.acceptanceToken 和 taskId。
func (s *Service) PreviewTaskAcceptance(ctx context.Context, taskID string) (TaskAcceptance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var task DevelopmentTask
	if err := s.repo.get(ctx, taskDoc, taskID, &task); err != nil {
		return TaskAcceptance{}, err
	}
	var project Project
	if err := s.repo.get(ctx, projectDoc, task.ProjectID, &project); err != nil {
		return TaskAcceptance{}, err
	}
	env, err := environment(project, task.EnvironmentID)
	if err != nil {
		return TaskAcceptance{}, err
	}
	return s.previewAcceptance(ctx, task, env)
}

// previewAcceptance 计算现行规则覆盖，调用方持有工作台写入锁。
func (s *Service) previewAcceptance(ctx context.Context, task DevelopmentTask, env Environment) (TaskAcceptance, error) {
	preview := TaskAcceptance{Revision: task.Revision, Environment: env, Items: make([]TaskAcceptanceItem, 0, len(task.Requirements))}
	for _, rule := range task.Requirements {
		if rule.Superseded {
			continue
		}
		item, err := s.acceptanceItem(ctx, task.ProjectID, env, rule)
		if err != nil {
			return TaskAcceptance{}, err
		}
		preview.Items = append(preview.Items, item)
	}
	data, err := json.Marshal(preview)
	if err != nil {
		return TaskAcceptance{}, err
	}
	digest := sha256.New()
	digest.Write([]byte(task.ID))
	digest.Write(data)
	preview.Token = hex.EncodeToString(digest.Sum(nil))
	return preview, s.summarize(ctx, task, &preview)
}

// acceptanceItem 使用最近准确匹配该预期的正式版本，或当前可执行的独立草稿。
func (s *Service) acceptanceItem(ctx context.Context, projectID string, env Environment, rule Requirement) (TaskAcceptanceItem, error) {
	item := TaskAcceptanceItem{Acceptance: Acceptance{Requirement: rule}, Parameters: []string{}}
	switch {
	case rule.Expected == "":
		item.Reason = "等待确认验收预期"
	case rule.Coverage == CoveragePending:
		item.Reason = "正在核对或生成用例"
	case rule.Coverage == CoverageFailed:
		item.Reason = "用例生成失败，可单独重试"
	case rule.AssetID == "":
		item.Reason = "尚未关联用例"
	}
	if item.Reason != "" {
		return item, nil
	}
	var asset Asset
	err := s.repo.get(ctx, assetDoc, rule.AssetID, &asset)
	if errors.Is(err, ErrMissing) || (err == nil && (asset.ProjectID != projectID || asset.Kind != Case && asset.Kind != Flow)) {
		item.Reason = "关联用例已不可用"
		return item, nil
	}
	if err != nil {
		return item, err
	}
	revision := asset.Revision
	def := asset.Draft
	item.Name = def.Name
	binding := rule.Verification
	if binding == nil || binding.AssetID != asset.ID || binding.RuleRevision != rule.CoverageRevision {
		item.Reason = "待核对该规则对应的断言"
		return item, nil
	}
	if asset.Kind == Flow {
		return s.flowItem(ctx, asset, env, item)
	}
	if binding.Version > 0 {
		def, err = definition(asset, binding.Version)
		if err != nil {
			item.Reason = "已核对的用例版本不可用"
			return item, nil
		}
		item.Version, revision = binding.Version, 0
	}
	if revision != binding.Revision || !validAssertionSteps(ordered(def.Steps), binding.Steps) {
		item.Reason = "用例已变化，需重新核对断言"
		return item, nil
	}
	item.Name = def.Name
	if err := validateDraft(Case, def, true); err != nil {
		item.Reason = "用例需补齐步骤后才能验收"
		return item, nil
	}
	resolved, err := s.resolveElements(ctx, projectID, def)
	if err != nil || binding.Digest != "" && binding.Digest != planDigest(resolved) {
		item.Reason = "共享元素已变化，请重新核对断言"
		return item, nil
	}
	steps := ordered(resolved)
	item.covered = true
	if item.Reason = environmentIssue(env, def.DataSources, steps); item.Reason != "" {
		return item, nil
	}
	item.Parameters = requiredAcceptanceParameters(steps)
	if len(item.Parameters) > 32 {
		item.Reason = "本轮输入过多，请拆分用例"
		return item, nil
	}
	item.Included, item.Revision = true, revision
	item.batches = []Batch{{Name: item.Name, Reset: true, AssetID: asset.ID, Steps: steps, Version: item.Version, Revision: revision, DataSources: def.DataSources}}
	item.Digest = planDigest(item.batches)
	return item, nil
}

// requiredAcceptanceParameters 按实际动作和执行顺序排除已有前序输出及环境凭据。
func requiredAcceptanceParameters(steps []Step) []string {
	return browserStepVariables(steps).Inputs
}

// acceptanceForPlan 计算指定回归套件实际运行的规则，只认与现行预期对应的精确用例版本。
func (s *Service) acceptanceForPlan(ctx context.Context, task DevelopmentTask, env Environment, batches []Batch) ([]Acceptance, error) {
	preview, err := s.previewAcceptance(ctx, task, env)
	if err != nil {
		return nil, err
	}
	entries := make([]Acceptance, 0, len(preview.Items))
	for _, item := range preview.Items {
		entry := item.Acceptance
		if entry.Included {
			entry.Evidence = bindAssertionResults(entry.Requirement.Verification, batches)
			if len(entry.Evidence) == 0 {
				entry.Included, entry.Reason = false, "本轮执行清单没有纳入已核对的用例版本"
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// startAcceptance 按预览建立独立浏览器成员计划，条件不足的规则仍进入历史快照。
func (s *Service) startAcceptance(ctx context.Context, project Project, env Environment, input Start, runID, taskID, previous string, deployment DeploymentEvidence) (Run, error) {
	if taskID == "" || input.AssetID != "" || input.Version != 0 {
		return Run{}, invalid("任务验收不能同时指定独立用例")
	}
	var task DevelopmentTask
	if err := s.repo.get(ctx, taskDoc, taskID, &task); err != nil {
		return Run{}, err
	}
	if task.ProjectID != project.ID || task.EnvironmentID != env.ID {
		return Run{}, ErrMissing
	}
	if strings.TrimSpace(env.Version) == "" {
		return Run{}, invalid("验收前请先登记目标部署版本")
	}
	preview, err := s.previewAcceptance(ctx, task, env)
	if err != nil {
		return Run{}, err
	}
	if input.AcceptanceToken != preview.Token {
		return Run{}, fmt.Errorf("验收范围或部署环境已更新，请返回任务重新核对: %w", ErrConflict)
	}
	run := Run{ID: runID, Previous: previous, Start: input, Name: task.Name + " · 任务验收", Environment: env, Status: Queued,
		Trigger: Manual, Created: time.Now().UTC(), TaskID: task.ID, TaskRevision: task.Revision,
		Deployment: &deployment, Results: []StepResult{}, Acceptance: make([]Acceptance, 0, len(preview.Items)), Suite: true}
	requested := make(map[string]bool, len(input.RuleIDs))
	for _, id := range input.RuleIDs {
		if id == "" || requested[id] || !slices.ContainsFunc(preview.Items, func(item TaskAcceptanceItem) bool { return item.Requirement.ID == id }) {
			return Run{}, invalid("部分复测只能选择当前任务中的规则")
		}
		requested[id] = true
	}
	// 同一个用例的不同版本分别运行，避免对两个规则误用同一份证据。
	type caseSnapshot struct {
		id                string
		version, revision int
	}
	selected := make(map[caseSnapshot]bool)
	stepCount := 0
	for _, item := range preview.Items {
		entry := item.Acceptance
		if entry.Included && len(requested) > 0 && !requested[entry.Requirement.ID] {
			entry.Included, entry.Reason = false, "本轮未选择该规则"
		}
		key := caseSnapshot{entry.Requirement.AssetID, item.Version, item.Revision}
		if entry.Included && !selected[key] {
			missing := slices.DeleteFunc(slices.Clone(item.Parameters), func(name string) bool {
				_, supplied := input.Parameters[name]
				return supplied
			})
			size := 0
			for _, b := range item.batches {
				count, err := validateBrowserSteps(b.Steps, "", 0, true)
				if err != nil {
					return Run{}, err
				}
				size += count
			}
			switch {
			case len(missing) > 0:
				entry.Included, entry.Reason = false, "缺少本轮输入："+strings.Join(missing, "、")
			case len(run.Batches)+len(item.batches) > 100 || stepCount+size > 200:
				entry.Included, entry.Reason = false, "超出单次验收的执行上限"
			default:
				selected[key] = true
				stepCount += size
				run.Batches = append(run.Batches, item.batches...)
			}
		}
		run.Acceptance = append(run.Acceptance, entry)
	}
	if len(run.Batches) == 0 {
		return Run{}, invalid("没有可执行的用例，请补齐验收条件或本轮输入")
	}
	for i := range run.Acceptance {
		entry := &run.Acceptance[i]
		if entry.Included {
			entry.Evidence = bindAssertionResults(entry.Requirement.Verification, run.Batches)
		}
	}
	if err := s.ensureProjectDirectory(ctx, &project); err != nil {
		return Run{}, err
	}
	run.ProjectDirectory = project.Directory
	return s.enqueue(ctx, run)
}
