package testingworkbench

import (
	"context"
	"encoding/json"
	"errors"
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
