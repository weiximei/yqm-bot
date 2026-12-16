package testingworkbench

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	chat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/requirementchat"
)

// RetryRequirementChat 只重新入队已失败的章节或当前回答，其他结果保持可用。
func (s *Service) RetryRequirementChat(ctx context.Context, projectID, id, itemID string, model chat.ModelSelection) (chat.Session, error) {
	if err := validateRequirementModel(model); err != nil {
		return chat.Session{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.requirementChat(ctx, projectID, id)
	if err != nil {
		return current, err
	}
	for i := range current.Sections {
		part := &current.Sections[i]
		if part.ID == itemID {
			if part.Progress != chat.Failed {
				return current, ErrConflict
			}
			part.Progress, part.Error, part.Connection, part.Preferences = chat.Queued, "", &model.Connection, model.Preferences
			return s.persistRequirementRetry(ctx, current)
		}
	}
	for i := range current.Messages {
		message := &current.Messages[i]
		if message.ID == itemID && message.ReplyTo != "" {
			currentReply := slices.ContainsFunc(current.Points, func(point chat.Point) bool {
				return point.ID == message.ReplyTo && point.ReplyID == message.ID && point.State != chat.Confirmed
			})
			if message.Progress != chat.Failed || !currentReply {
				return current, ErrConflict
			}
			message.Progress, message.Error, message.ModelSelection = chat.Queued, "", model
			return s.persistRequirementRetry(ctx, current)
		}
	}
	return current, ErrMissing
}

// persistRequirementRetry 先保存重试，再唤醒分析队列。
func (s *Service) persistRequirementRetry(ctx context.Context, current chat.Session) (chat.Session, error) {
	if err := s.saveRequirementChat(ctx, &current, nil, nil, ""); err != nil {
		return current, err
	}
	s.wakeRequirementChat()
	err := s.projectRequirementChat(ctx, &current)
	return current, err
}

// selectedChatPoints 校验显示时的版本和选择，按原顺序返回真实测试点。
func selectedChatPoints(current *chat.Session, picked chat.Selection) ([]*chat.Point, error) {
	if current.Revision != picked.Revision {
		return nil, ErrConflict
	}
	if len(picked.IDs) == 0 || len(picked.IDs) > chatMaxPoints {
		return nil, invalid("请选择需要处理的测试点")
	}
	wanted := make(map[string]struct{}, len(picked.IDs))
	for _, id := range picked.IDs {
		if _, duplicate := wanted[id]; duplicate || id == "" {
			return nil, invalid("测试点选择重复或无效")
		}
		wanted[id] = struct{}{}
	}
	items := make([]*chat.Point, 0, len(wanted))
	for i := range current.Points {
		point := &current.Points[i]
		if _, ok := wanted[point.ID]; ok {
			items = append(items, point)
		}
	}
	if len(items) != len(wanted) {
		return nil, ErrMissing
	}
	return items, nil
}

// ConfirmRequirementChat 确认具有明确预期的当前选择，生成操作独立提交。
func (s *Service) ConfirmRequirementChat(ctx context.Context, projectID, id string, picked chat.Selection) (chat.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.requirementChat(ctx, projectID, id)
	if err != nil {
		return current, err
	}
	points, err := selectedChatPoints(&current, picked)
	if err != nil {
		return current, err
	}
	var linked *DevelopmentTask
	if current.TaskID != "" {
		task, _, err := s.requirementChatTask(ctx, current)
		if err != nil {
			return current, err
		}
		linked = &task
	}
	for _, point := range points {
		if point.State != chat.Candidate || point.Expected == "" {
			return current, invalid("请先回答或核对选中规则的验收预期")
		}
		point.State, point.ConfirmationID = chat.Confirmed, point.ReplyID
		if linked != nil && chatRule(linked, point.ID) == nil {
			if len(linked.Requirements) >= chatMaxPoints {
				return current, invalid("开发任务已达到规则容量")
			}
			appendChatRule(linked, current, *point, CoverageUncovered)
		}
	}
	if err := s.saveRequirementChat(ctx, &current, nil, linked, taskDoc); err != nil {
		return current, err
	}
	err = s.projectRequirementChat(ctx, &current)
	return current, err
}

// GenerateRequirementChat 只将已确认且需要生成的选择移交给现有用例核对队列。
func (s *Service) GenerateRequirementChat(ctx context.Context, projectID, id string, picked chat.Selection, model chat.ModelSelection) (chat.Session, error) {
	if err := validateRequirementModel(model); err != nil {
		return chat.Session{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.requirementChat(ctx, projectID, id)
	if err != nil {
		return current, err
	}
	points, err := selectedChatPoints(&current, picked)
	if err != nil {
		return current, err
	}
	task, kind, err := s.requirementChatTask(ctx, current)
	if err != nil {
		return current, err
	}
	queued := false
	current.ModelSelection = model
	for _, point := range points {
		rule := chatRule(&task, point.ID)
		if point.State != chat.Confirmed && (rule == nil || rule.Expected == "") {
			return current, invalid("只有确认后的测试点可以生成用例")
		}
		switch {
		case rule == nil:
			if len(task.Requirements) >= chatMaxPoints {
				return current, invalid("开发任务已达到规则容量")
			}
			appendChatRule(&task, current, *point, CoveragePending)
			queued = true
		case rule.Coverage == CoverageUncovered || rule.Coverage == CoverageFailed:
			rule.Coverage, rule.ChatConnection, rule.ChatPreferences = CoveragePending, model.Connection, model.Preferences
			queued = true
		case rule.AssetID != "" && (rule.Coverage == CoverageExisting || rule.Coverage == CoverageDraft):
			var asset Asset
			if err := s.repo.get(ctx, assetDoc, rule.AssetID, &asset); errors.Is(err, ErrMissing) {
				rule.AssetID, rule.Coverage, rule.ChatConnection, rule.ChatPreferences = "", CoveragePending, model.Connection, model.Preferences
				queued = true
			} else if err != nil {
				return current, err
			}
		}
	}
	if queued {
		if err := s.saveRequirementChat(ctx, &current, nil, &task, kind); err != nil {
			return current, err
		}
		s.notifyCoverage()
	}
	err = s.projectRequirementChat(ctx, &current)
	return current, err
}

// LinkRequirementChat 将已经确认的规则合并到同项目任务，避免生成中移动队列记录。
func (s *Service) LinkRequirementChat(ctx context.Context, projectID, id, taskID string) (chat.Session, error) {
	return s.linkChat(ctx, projectID, id, taskID, "", "")
}

// CreateChatTask 从需求会话创建同项目的任务并一次提交确认规则。示例 PUT 会话 /task 传 name、environmentId。
func (s *Service) CreateChatTask(ctx context.Context, projectID, id, name, env string) (chat.Session, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 240 || env == "" {
		return chat.Session{}, ErrInput
	}
	return s.linkChat(ctx, projectID, id, "", name, env)
}

// linkChat 关联与新建共享事务，重试不得重复创建任务。
func (s *Service) linkChat(ctx context.Context, projectID, id, taskID, name, env string) (chat.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.requirementChat(ctx, projectID, id)
	if err != nil {
		return current, err
	}
	if current.TaskID != "" {
		if taskID != "" && current.TaskID != taskID {
			return current, invalid("当前需求会话已关联开发任务")
		}
		err = s.projectRequirementChat(ctx, &current)
		return current, err
	}
	var shared DevelopmentTask
	if name != "" {
		var project Project
		if err := s.repo.get(ctx, projectDoc, projectID, &project); err != nil {
			return current, err
		}
		if _, err := environment(project, env); err != nil {
			return current, err
		}
		taskID = newID()
		shared = DevelopmentTask{ID: taskID, Name: name, ProjectID: projectID, EnvironmentID: env, Requirements: []Requirement{}}
	} else if err := s.repo.get(ctx, taskDoc, taskID, &shared); err != nil {
		return current, err
	}
	if shared.ProjectID != projectID {
		return current, ErrMissing
	}
	independent, _, err := s.requirementChatTask(ctx, current)
	if err != nil {
		return current, err
	}
	if slices.ContainsFunc(independent.Requirements, func(rule Requirement) bool { return rule.Coverage == CoveragePending }) {
		return current, invalid("请等待本轮用例生成完成后关联任务")
	}
	for _, point := range current.Points {
		if point.State != chat.Confirmed {
			continue
		}
		if len(shared.Requirements) >= chatMaxPoints {
			return current, invalid("开发任务已达到规则容量")
		}
		old := chatRule(&independent, point.ID)
		if old == nil {
			appendChatRule(&shared, current, point, CoverageUncovered)
			continue
		}
		shared.Revision++
		rule := *old
		rule.CoverageRevision = shared.Revision
		rule.Verification = nil
		shared.Requirements = append(shared.Requirements, rule)
	}
	current.TaskID = taskID
	if err := s.saveRequirementChat(ctx, &current, nil, &shared, taskDoc); err != nil {
		return current, err
	}
	err = s.projectRequirementChat(ctx, &current)
	return current, err
}

// RequirementChatCorrection 是已关联 Bot／Agent 会话明确提交的一次规则更正。
type RequirementChatCorrection struct {
	Kind      SourceKind `json:"kind"`      // Bot 或 Agent 会话类型。
	SessionID string     `json:"sessionId"` // 当前已关联的会话。
	RuleID    string     `json:"ruleId"`    // 明确引用的任务规则。
	Revision  int        `json:"revision"`  // 看到的最新规则版本。
	Source    string     `json:"source"`    // 用户提交的确认原话。
	Expected  string     `json:"expected"`  // 确认后的业务预期。
}

// CorrectRequirementFromConversation 更正同一个任务的引用规则。显式提交独立于自动收集开关。
func (s *Service) CorrectRequirementFromConversation(ctx context.Context, correction RequirementChatCorrection) (DevelopmentTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var task DevelopmentTask
	link, err := s.Link(ctx, correction.Kind, correction.SessionID)
	if err != nil {
		return task, err
	}
	correction.Expected, correction.Source = strings.TrimSpace(correction.Expected), strings.TrimSpace(correction.Source)
	if link.TaskID == "" || correction.Expected == "" || correction.Source == "" || len(correction.Expected) > 2000 || len(correction.Source) > 8000 {
		return task, invalid("请关联开发任务并填写确认原话和明确的验收预期")
	}
	if err := s.repo.get(ctx, taskDoc, link.TaskID, &task); err != nil {
		return task, err
	}
	for i := range task.Requirements {
		rule := &task.Requirements[i]
		if rule.ID != correction.RuleID || rule.Superseded || rule.ChatPointID == "" {
			continue
		}
		if rule.Expected == correction.Expected {
			return task, nil
		}
		if rule.CoverageRevision != correction.Revision {
			return task, ErrConflict
		}
		rule.History = append(rule.History, RuleRevision{Revision: rule.CoverageRevision, Expected: rule.Expected, AssetID: rule.AssetID})
		if rule.AssetID != "" {
			rule.PriorAssetID = rule.AssetID
		}
		rule.AssetID, rule.Verification, rule.Candidates = "", nil, nil
		rule.Reference, rule.Expected = correction.Source, correction.Expected
		rule.CorrectedKind, rule.CorrectedSession = correction.Kind, correction.SessionID
		task.Revision++
		rule.Coverage, rule.CoverageRevision = CoveragePending, task.Revision
		if err := s.repo.save(ctx, taskDoc, task.ID, task); err != nil {
			return task, err
		}
		s.notifyCoverage()
		return task, nil
	}
	return task, ErrMissing
}

// ApplyRequirementChatRevision 将当前建议稿保存为原用例的新版本，与规则关联同事务提交。
func (s *Service) ApplyRequirementChatRevision(ctx context.Context, projectID, id, pointID string, ruleRevision, draftRevision int) (chat.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.requirementChat(ctx, projectID, id)
	if err != nil {
		return current, err
	}
	task, kind, err := s.requirementChatTask(ctx, current)
	if err != nil {
		return current, err
	}
	rule := chatRule(&task, pointID)
	if rule == nil || rule.CoverageRevision != ruleRevision || rule.Coverage != CoverageDraft || rule.PriorAssetID == "" || len(rule.Attempts) == 0 {
		return current, ErrConflict
	}
	attempt := rule.Attempts[len(rule.Attempts)-1]
	var original, draft Asset
	if err := s.repo.get(ctx, assetDoc, rule.PriorAssetID, &original); err != nil {
		return current, err
	}
	if err := s.repo.get(ctx, assetDoc, rule.AssetID, &draft); err != nil {
		return current, err
	}
	if original.ProjectID != projectID || draft.ProjectID != projectID || original.Kind != Case || draft.Kind != Case ||
		attempt.PriorRevision != original.Revision || attempt.AssetID != draft.ID || draft.Revision != draftRevision {
		return current, ErrConflict
	}
	if len(original.Versions) >= 100 || len(caseAssetGaps(draft)) > 0 || draft.Draft.Goal != rule.Expected {
		return current, invalid("请补齐草稿并保持已确认的预期，或检查用例版本上限")
	}
	if err := validateDraft(Case, draft.Draft, true); err != nil {
		return current, err
	}
	var project Project
	if err := s.repo.get(ctx, projectDoc, projectID, &project); err != nil {
		return current, err
	}
	if err := s.ensureProjectDirectory(ctx, &project); err != nil {
		return current, err
	}
	if source, _, err := s.readAssetSource(project.Directory, draft); err != nil {
		return current, err
	} else if source.Changed {
		return current, invalid("草稿源文件已更新，请在编辑器重新读取并保存草稿")
	}
	saved := original
	saved.Revision++
	saved.Draft, saved.DraftGaps = draft.Draft, nil
	rollback, err := s.stageAssetSource(project.Directory, original, &saved, nil)
	if err != nil {
		return current, err
	}
	saved.Current = &CurrentDefinition{Revision: saved.Revision, Definition: saved.Draft}
	saved.Versions = append(saved.Versions, Version{Number: len(saved.Versions) + 1, Created: time.Now().UTC(), Definition: saved.Draft})
	rule.AssetID, rule.PriorAssetID, rule.Coverage, rule.Verification = saved.ID, "", CoverageExisting, nil
	current.Revision++
	current.Updated = time.Now().UTC()
	if err := s.repo.saveRequirementChat(ctx, current, nil, &task, kind, &saved); err != nil {
		rollback()
		return current, err
	}
	s.archiveAsset(project.Directory, saved)
	err = s.projectRequirementChat(ctx, &current)
	return current, err
}
