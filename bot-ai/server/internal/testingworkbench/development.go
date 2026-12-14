package testingworkbench

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ConversationView 是开发侧栏轻量索引，不加载版本正文、浏览器日志和运行报告。
type ConversationView struct {
	Link        Link              `json:"link"`        // 当次读取的会话归属和窗口开关。
	Projects    []Project         `json:"projects"`    // 可选测试项目及环境。
	Tasks       []DevelopmentTask `json:"tasks"`       // 可关联任务及规则状态。
	AutoCollect bool              `json:"autoCollect"` // 全局收集开关。
}

// Conversation 读取当前窗口的测试关联和轻量配置。
func (s *Service) Conversation(ctx context.Context, kind SourceKind, id string) (v ConversationView, err error) {
	if v.Link, err = s.Link(ctx, kind, id); err != nil {
		return
	}
	if v.Projects, err = list[Project](ctx, s.repo, projectDoc, 500); err != nil {
		return
	}
	if v.Tasks, err = list[DevelopmentTask](ctx, s.repo, taskDoc, 250); err != nil {
		return
	}
	v.AutoCollect, err = s.AutoCollect(ctx)
	return
}

// AutoCollect 读取全局开关，新安装默认开启。
func (s *Service) AutoCollect(ctx context.Context) (bool, error) {
	setting, err := s.collectionSettings(ctx)
	return setting.Enabled, err
}

// collectionWindow 是全局收集的有效区间。旧布尔值继续按原设置恢复。
type collectionWindow struct {
	Enabled bool      `json:"enabled"` // 当前是否收集。
	Since   time.Time `json:"since"`   // 最近切换时间，用于排除晚到的终端历史。
}

// collectionSettings 兼容旧版保存的单个布尔值，未配置时跟随默认开启。
func (s *Service) collectionSettings(ctx context.Context) (collectionWindow, error) {
	var raw json.RawMessage
	err := s.repo.get(ctx, settingsDoc, "collect", &raw)
	if errors.Is(err, ErrMissing) {
		return collectionWindow{Enabled: true}, nil
	}
	if err != nil {
		return collectionWindow{}, err
	}
	var state collectionWindow
	if string(raw) == "true" || string(raw) == "false" {
		state.Enabled = string(raw) == "true"
		return state, nil
	}
	err = json.Unmarshal(raw, &state)
	return state, err
}

// SetAutoCollect 更新开关，不恢复停收期间的对话。
func (s *Service) SetAutoCollect(ctx context.Context, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.collectionSettings(ctx)
	if err != nil || current.Enabled == enabled {
		return err
	}
	return s.repo.save(ctx, settingsDoc, "collect", collectionWindow{Enabled: enabled, Since: time.Now().UTC()})
}

// SaveTask 创建同一测试项目下可跨窗口共享的开发任务。
func (s *Service) SaveTask(ctx context.Context, input DevelopmentTask) (DevelopmentTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 240 {
		return DevelopmentTask{}, invalid("请输入开发任务名称")
	}
	var p Project
	if err := s.repo.get(ctx, projectDoc, input.ProjectID, &p); err != nil {
		return DevelopmentTask{}, err
	}
	if _, err := environment(p, input.EnvironmentID); err != nil {
		return DevelopmentTask{}, err
	}
	if input.ID == "" {
		input.ID = newID()
		input.Revision = 0
		input.Requirements = make([]Requirement, 0)
		input.Materials = nil
	} else {
		var old DevelopmentTask
		if err := s.repo.get(ctx, taskDoc, input.ID, &old); err != nil {
			return input, err
		}
		if old.ProjectID != input.ProjectID {
			return input, ErrMissing
		}
		if old.Revision != input.Revision {
			return input, ErrConflict
		}
		input.Requirements = old.Requirements
		input.Materials = old.Materials
	}
	return input, s.repo.save(ctx, taskDoc, input.ID, input)
}

// validSource 判断来源是工作台支持的实际窗口类型。
func validSource(kind SourceKind, id string) bool {
	return (kind == Bot || kind == Agent || kind == Terminal) && id != "" && len(id) <= 180 && strings.TrimSpace(id) == id
}

// Link 查找当前窗口的持久关联。未关联时返回空任务。
func (s *Service) Link(ctx context.Context, kind SourceKind, id string) (Link, error) {
	link := Link{Kind: kind, SessionID: id}
	if !validSource(kind, id) {
		return link, invalid("无效会话来源")
	}
	err := s.repo.get(ctx, linkDoc, string(kind)+":"+id, &link)
	if errors.Is(err, ErrMissing) {
		err = nil
	}
	return link, err
}

// SaveLink 关联已存在的任务，并保留这一窗口独立的收集开关。
func (s *Service) SaveLink(ctx context.Context, link Link) (Link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validSource(link.Kind, link.SessionID) {
		return link, invalid("无效会话来源")
	}
	if link.TaskID != "" {
		var task DevelopmentTask
		if err := s.repo.get(ctx, taskDoc, link.TaskID, &task); err != nil {
			return link, err
		}
	}
	previous, err := s.Link(ctx, link.Kind, link.SessionID)
	if err != nil {
		return link, err
	}
	link.Since = previous.Since
	if previous.TaskID != link.TaskID || previous.Disabled != link.Disabled {
		now := time.Now().UTC()
		link.Since = &now
	}
	return link, s.repo.save(ctx, linkDoc, string(link.Kind)+":"+link.SessionID, link)
}

// collectionLink 验证同一窗口仍位于当前的收集区间。调用方持有写入锁。
func (s *Service) collectionLink(ctx context.Context, kind SourceKind, session string, submitted time.Time) (Link, error) {
	current, err := s.collectionSettings(ctx)
	if err != nil || !current.Enabled || submitted.Before(current.Since) {
		return Link{}, err
	}
	link, err := s.Link(ctx, kind, session)
	if err != nil || link.Disabled || (link.Since != nil && submitted.Before(*link.Since)) {
		return Link{}, err
	}
	return link, nil
}

// AddRequirement 保存用户补充的原话和明确预期，不改变任何收集设置。
func (s *Service) AddRequirement(ctx context.Context, taskID string, kind SourceKind, id, source, expected string) (DevelopmentTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	link, err := s.Link(ctx, kind, id)
	if err != nil {
		return DevelopmentTask{}, err
	}
	if link.TaskID != taskID {
		return DevelopmentTask{}, ErrMissing
	}
	return s.addRequirement(ctx, taskID, Requirement{ID: newID(), Kind: kind, SessionID: id, Source: source, Expected: expected})
}

// ConfirmRequirement 将既有待确认条目纳入新的需求版本，保存原来来源。
func (s *Service) ConfirmRequirement(ctx context.Context, taskID, id, expected string) (DevelopmentTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var task DevelopmentTask
	expected = strings.TrimSpace(expected)
	if expected == "" || len(expected) > 8000 {
		return task, invalid("请输入明确的验收预期")
	}
	if err := s.repo.get(ctx, taskDoc, taskID, &task); err != nil {
		return task, err
	}
	for i := range task.Requirements {
		item := &task.Requirements[i]
		if item.ID != id || item.Superseded {
			continue
		}
		if item.Expected == expected {
			if !item.UserConfirmed {
				item.UserConfirmed = true
				return task, s.repo.save(ctx, taskDoc, task.ID, task)
			}
			return task, nil
		}
		if item.Expected != "" {
			item.History = append(item.History, RuleRevision{Revision: item.CoverageRevision, Expected: item.Expected, AssetID: item.AssetID})
		}
		item.Expected = expected
		item.UserConfirmed = true
		task.Revision++
		if item.AssetID != "" {
			item.PriorAssetID = item.AssetID
		}
		item.AssetID = ""
		item.Verification = nil
		item.Candidates = nil
		item.Coverage, item.CoverageRevision = CoveragePending, task.Revision
		if err := s.repo.save(ctx, taskDoc, task.ID, task); err != nil {
			return task, err
		}
		s.notifyCoverage()
		return task, nil
	}
	return task, ErrMissing
}

// CaptureMessage 只处理已持久化的结构化用户消息。技术讨论和 AI 输出不进入需求。
func (s *Service) CaptureMessage(ctx context.Context, kind SourceKind, session, id, text string) error {
	return s.captureMessageAt(ctx, kind, session, id, text, time.Now())
}

// captureMessageAt 处理显式验收标记，并应用原生消息提交时间的有效区间。
func (s *Service) captureMessageAt(ctx context.Context, kind SourceKind, session, id, text string, submitted time.Time) error {
	expected, matched := strings.CutPrefix(strings.TrimSpace(text), "验收规则：")
	if !matched {
		clean := strings.TrimSpace(text)
		for _, prefix := range []string{"确认：", "更正："} {
			if rule, selected := strings.CutPrefix(clean, prefix); selected && userExpectation(rule) {
				expected, matched = rule, true
				break
			}
		}
		if !matched {
			if _, pending := strings.CutPrefix(clean, "待确认："); !pending {
				return nil
			}
			expected = ""
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	link, err := s.collectionLink(ctx, kind, session, submitted)
	if err != nil || link.TaskID == "" {
		return err
	}
	_, err = s.addRequirement(ctx, link.TaskID, Requirement{ID: id, Kind: kind, SessionID: session, Source: strings.TrimSpace(text), Expected: expected})
	return err
}

// addRequirement 幂等登记来源；只有明确的验收预期改变需求版本。
func (s *Service) addRequirement(ctx context.Context, taskID string, item Requirement) (DevelopmentTask, error) {
	var task DevelopmentTask
	if err := s.repo.get(ctx, taskDoc, taskID, &task); err != nil {
		return task, err
	}
	item.Source, item.Expected = strings.TrimSpace(item.Source), strings.TrimSpace(item.Expected)
	if item.Source == "" || len(item.Source) > 8000 || len(item.Expected) > 8000 || len(task.Requirements) >= 200 {
		return task, invalid("来源或预期无效，或任务已达到规则上限")
	}
	for _, current := range task.Requirements {
		if current.ID == item.ID && current.Kind == item.Kind && current.SessionID == item.SessionID {
			return task, nil
		}
	}
	item.Coverage = CoverageClarify
	if item.Expected != "" {
		task.Revision++
		item.Coverage, item.CoverageRevision = CoveragePending, task.Revision
	}
	task.Requirements = append(task.Requirements, item)
	if err := s.repo.save(ctx, taskDoc, taskID, task); err != nil {
		return task, err
	}
	if item.Coverage == CoveragePending {
		s.notifyCoverage()
	}
	return task, nil
}

// userExpectation 只匹配表达预期的明确确认，不把描述现象当作要求。
func userExpectation(content string) bool {
	for _, keyword := range []string{"应显示", "应保持", "应禁止", "不允许", "只允许", "必须", "应当", "应该", "必须返回", "才可以"} {
		if strings.Contains(content, keyword) && !strings.ContainsAny(content, "?？") {
			return true
		}
	}
	return false
}
