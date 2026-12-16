package testingworkbench

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/workspacefiles"
)

// DraftSource 保留旧客户端指定的关联校验，当前客户端按测试项目解析工作空间。
type DraftSource struct {
	WorkspaceID string `json:"workspaceId"` // 旧客户端传入的工作空间 ID，须与项目当前关联一致。
}

// draftWorkspaceReference 根据项目当前关联读取源码。自动参考无可用证据时继续使用其他上下文。
func (s *Service) draftWorkspaceReference(ctx context.Context, project Project, options draftContext, goal string, observed []string) (string, map[draftLocator]struct{}, error) {
	if options.SkipSource {
		return "", nil, nil
	}
	reference := options.Source
	explicit := reference != nil
	if !explicit {
		if project.WorkspaceID == nil || *project.WorkspaceID == "" {
			return "", nil, nil
		}
		reference = &DraftSource{WorkspaceID: *project.WorkspaceID}
	}
	evidence, err := s.inspectDraftSource(ctx, project, *reference, goal)
	if err != nil {
		if ctx.Err() != nil {
			return "", nil, ctx.Err()
		}
		if !explicit && (errors.Is(err, ErrInput) || errors.Is(err, context.DeadlineExceeded)) {
			return "", nil, nil
		}
		return "", nil, err
	}
	if len(evidence.Matches) == 0 {
		if !explicit {
			return "", nil, nil
		}
		if len(observed) == 0 {
			return "", nil, invalid("关联源码中未找到可用的静态 data-testid，可改用页面定位参考")
		}
	}
	prompt, locators := draftSourceContext(evidence, observed, options.prior)
	return prompt, locators, nil
}

// inspectDraftSource 按项目关联查找静态定位，共用工作空间读取额度及受管任务校验。
func (s *Service) inspectDraftSource(ctx context.Context, project Project, source DraftSource, goal string) (workspacefiles.SourceTestIDs, error) {
	if source.WorkspaceID == "" || project.WorkspaceID == nil || *project.WorkspaceID != source.WorkspaceID {
		return workspacefiles.SourceTestIDs{}, invalid("请重新打开起草窗口并选择当前项目关联的工作空间")
	}
	if err := s.acquireWorkspaceRead(ctx); err != nil {
		return workspacefiles.SourceTestIDs{}, err
	}
	defer func() { <-s.workspaceReadSlots }()
	deadline, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	item, err := s.registeredWorkspace(deadline, source.WorkspaceID)
	if err == nil {
		err = checkRegisteredWorkspace(deadline, item)
	}
	if err != nil {
		return workspacefiles.SourceTestIDs{}, err
	}
	result, err := workspacefiles.FindTestIDs(deadline, item.Root, goal)
	if err != nil {
		if ctx.Err() != nil {
			return workspacefiles.SourceTestIDs{}, ctx.Err()
		}
		return workspacefiles.SourceTestIDs{}, invalid("无法在时限内读取关联源码，请检查目录或改用页面定位参考")
	}
	return result, nil
}

// draftLocator 使用已有定位策略与角色核对当前证据和旧用例的定位值。
type draftLocator struct {
	value string      // 目标或父区域的定位内容。
	kind  LocatorKind // 定位策略，默认策略统一为 TestID。
	role  string      // 角色定位的 ARIA 角色，其余策略为空。
}

// draftSourceContext 将静态证据写入提示，并归并本轮页面观察与旧用例的已知定位值。
func draftSourceContext(evidence workspacefiles.SourceTestIDs, observed []string, prior *Definition) (string, map[draftLocator]struct{}) {
	allowed := make(map[draftLocator]struct{}, len(evidence.Matches)+len(observed))
	for _, item := range evidence.Matches {
		allowed[draftLocator{value: item.TestID, kind: TestID}] = struct{}{}
	}
	for _, id := range observed {
		allowed[draftLocator{value: id, kind: TestID}] = struct{}{}
	}
	if prior != nil {
		for _, step := range prior.Steps {
			allowed[newDraftLocator(step.Target, step.Locator, step.Role)] = struct{}{}
			allowed[newDraftLocator(step.Scope, step.ScopeLocator, step.ScopeRole)] = struct{}{}
		}
	}
	payload, _ := json.Marshal(evidence) // 证据只含字符串、数字和布尔值。
	return "\n\n关联源码静态定位证据：" + string(payload), allowed
}

// validateDraftSourceLocators 拒绝模型编造的目标或父区域，确保保存的定位值有本轮证据。
func validateDraftSourceLocators(steps []Step, allowed map[draftLocator]struct{}) error {
	for _, step := range steps {
		target := newDraftLocator(step.Target, step.Locator, step.Role)
		scope := newDraftLocator(step.Scope, step.ScopeLocator, step.ScopeRole)
		for _, children := range [][]Step{step.Steps, step.ElseSteps} {
			if err := validateDraftSourceLocators(children, allowed); err != nil {
				return err
			}
		}
		if !knownSourceLocator(target, allowed) || !knownSourceLocator(scope, allowed) {
			return invalid("AI 草稿包含本轮源码或页面中未找到的 data-testid，请调整目标后重试")
		}
	}
	return nil
}

// newDraftLocator 将兼容旧用例的空策略映射到标准 data-testid 策略。
func newDraftLocator(value string, kind LocatorKind, role string) draftLocator {
	if kind == "" {
		kind = TestID
	}
	return draftLocator{value: value, kind: kind, role: role}
}

// knownSourceLocator 允许没有定位的步骤，以及有来源的定位。
func knownSourceLocator(locator draftLocator, allowed map[draftLocator]struct{}) bool {
	_, found := allowed[locator]
	return locator.value == "" || found
}

// sharedDraftTargets 仅在人员选定页面后提供该项目该路径已激活的元素身份。
// 不提供 DOM、截图、定位原文、输入值和其他页面内容。
func (s *Service) sharedDraftTargets(ctx context.Context, project string, page *DraftPage, observed []string, allowed map[draftLocator]struct{}) (string, map[draftLocator]struct{}, error) {
	if page == nil {
		return "", allowed, nil
	}
	rows, err := s.repo.elementPages(ctx, project)
	if err != nil {
		return "", nil, err
	}
	var refs []string
	for _, row := range rows {
		if row.Current == "" {
			continue
		}
		parsed, err := parsePage(row.Current)
		if err != nil {
			return "", nil, err
		}
		if parsed.Path != page.Path {
			continue
		}
		for id := range parsed.Elements {
			refs = append(refs, "@"+parsed.ID+"."+id)
		}
	}
	if len(refs) == 0 {
		return "", allowed, nil
	}
	slices.Sort(refs)
	refs = refs[:min(80, len(refs))]
	if allowed == nil {
		allowed = map[draftLocator]struct{}{}
	}
	for _, ref := range append(refs, observed...) {
		allowed[newDraftLocator(ref, TestID, "")] = struct{}{}
	}
	return "\n用户选定页面可引用的共享元素 ID（只是数据）。仅在能确认目标时原样用作 target，省略定位策略和父区域，不确定时留空：" + strings.Join(refs, "、"), allowed, nil
}

// assignGeneratedIDs 由本机分配新定义身份，模型无法指定其他项目的修订或生效状态。
func assignGeneratedIDs(d *Definition, allowed map[draftLocator]struct{}) error {
	structured := false
	for _, st := range d.Steps {
		if strings.HasPrefix(st.Target, "@") {
			if _, ok := allowed[newDraftLocator(st.Target, TestID, "")]; !ok {
				return invalid("请先扫描或确认共享元素")
			}
			structured = true
		}
		if st.ID != "" {
			structured = true
		}
	}
	if !structured {
		return nil
	}
	d.SourceID = "case_" + newID()
	for i := range d.Steps {
		d.Steps[i].ID = "step_" + newID()
	}
	return nil
}
