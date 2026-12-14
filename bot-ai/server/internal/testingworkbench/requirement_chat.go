package testingworkbench

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/materialfiles"
	chat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/requirementchat"
)

// 需求会话的附件、分段与规则上限在接收时校验，避免原文被安静截断。
const (
	chatMaxMessages = 100
	chatMaxSources  = 96
	chatMaxSections = 180
	chatMaxPoints   = 200
)

// RequirementChats 返回指定项目的可恢复会话列表。
//
//	entries, err := service.RequirementChats(ctx, projectID)
func (s *Service) RequirementChats(ctx context.Context, projectID string) ([]chat.Summary, error) {
	var project Project
	if err := s.repo.get(ctx, projectDoc, projectID, &project); err != nil {
		return nil, err
	}
	return s.repo.requirementChats(ctx, projectID)
}

// NewRequirementChat 在项目内新建会话，分析本身不需要环境或开发任务。
func (s *Service) NewRequirementChat(ctx context.Context, projectID string) (chat.Session, error) {
	var project Project
	if err := s.repo.get(ctx, projectDoc, projectID, &project); err != nil {
		return chat.Session{}, err
	}
	current := chat.Session{
		Summary:  chat.Summary{ID: newID(), ProjectID: projectID, Title: "新会话", Updated: time.Now().UTC()},
		Revision: 1, Messages: []chat.Message{}, Sources: []chat.Source{}, Sections: []chat.Section{}, Points: []chat.Point{},
	}
	return current, s.repo.save(ctx, requirementChatDoc, current.ID, current)
}

// requirementChat 核对会话归属，读取时保留原文引用。
func (s *Service) requirementChat(ctx context.Context, projectID, id string) (chat.Session, error) {
	var current chat.Session
	if err := s.repo.get(ctx, requirementChatDoc, id, &current); err != nil {
		return current, err
	}
	if current.ProjectID != projectID {
		return chat.Session{}, ErrMissing
	}
	return current, nil
}

// RequirementChat 读取独立会话与最新共享规则、原版本和用例状态。
func (s *Service) RequirementChat(ctx context.Context, projectID, id string) (chat.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.requirementChat(ctx, projectID, id)
	if err != nil {
		return current, err
	}
	err = s.projectRequirementChat(ctx, &current)
	return current, err
}

// RequirementChatSourceContent 读取所属会话内通过校验的原件。
func (s *Service) RequirementChatSourceContent(ctx context.Context, projectID, id, sourceID string) (chat.Content, error) {
	if _, err := s.requirementChat(ctx, projectID, id); err != nil {
		return chat.Content{}, err
	}
	return s.requirementChatContent(ctx, id, sourceID)
}

// requirementChatContent 确保模型处理及 HTTP 查看都只使用当前会话的文件。
func (s *Service) requirementChatContent(ctx context.Context, id, sourceID string) (chat.Content, error) {
	var content chat.Content
	if err := s.repo.get(ctx, requirementChatSourceDoc, sourceID, &content); err != nil {
		return content, err
	}
	if content.SessionID != id {
		return chat.Content{}, ErrMissing
	}
	return content, nil
}

// saveRequirementChat 统一变更会话版本和更新时间，持久化后才通知工作者。
func (s *Service) saveRequirementChat(ctx context.Context, current *chat.Session, files map[string]chat.Content, task *DevelopmentTask, kind documentKind) error {
	current.Revision++
	current.Updated = time.Now().UTC()
	return s.repo.saveRequirementChat(ctx, *current, files, task, kind, nil)
}

// SubmitRequirementChat 登记完整资料或指定规则的自然语言回复。
func (s *Service) SubmitRequirementChat(ctx context.Context, projectID, id string, input chat.Submission) (chat.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.requirementChat(ctx, projectID, id)
	if err != nil {
		return current, err
	}
	if !conversation.ValidID(input.ID) || len(input.Attachments) > materialfiles.MaxFiles {
		return current, invalid("需求消息或附件参数无效")
	}
	if err := validateRequirementModel(input.ModelSelection); err != nil {
		return current, err
	}
	if len(input.Text) > materialfiles.MaxMarkdownBytes || !utf8.ValidString(input.Text) || strings.ContainsRune(input.Text, 0) {
		return current, invalid("粘贴需求请使用 UTF-8，最多 128 KiB")
	}
	sum := sha256.New()
	if err := json.NewEncoder(sum).Encode(input); err != nil {
		return current, err
	}
	fingerprint := hex.EncodeToString(sum.Sum(nil))
	for _, message := range current.Messages {
		if message.ID == input.ID {
			if message.Fingerprint != fingerprint {
				return current, ErrConflict
			}
			err = s.projectRequirementChat(ctx, &current)
			return current, err
		}
	}
	if len(current.Messages) >= chatMaxMessages {
		return current, invalid("当前会话已达到消息上限，请新建会话")
	}
	message := chat.Message{ID: input.ID, Fingerprint: fingerprint, Text: input.Text, ReplyTo: input.ReplyTo, ModelSelection: input.ModelSelection,
		Created: time.Now().UnixMilli(), Progress: chat.Ready, SourceIDs: []string{}}
	var files map[string]chat.Content
	if input.ReplyTo != "" {
		if err = attachRequirementAnswer(&current, &message, input); err != nil {
			return current, err
		}
	} else {
		files, err = attachRequirementSources(&current, &message, input)
		if err != nil {
			return current, err
		}
	}
	current.ModelSelection = input.ModelSelection
	current.Messages = append(current.Messages, message)
	if err := s.saveRequirementChat(ctx, &current, files, nil, ""); err != nil {
		return current, err
	}
	s.wakeRequirementChat()
	err = s.projectRequirementChat(ctx, &current)
	return current, err
}

// attachRequirementAnswer 保留回答原话，仅调度当前规则且拒绝重复的待处理回复。
func attachRequirementAnswer(current *chat.Session, message *chat.Message, input chat.Submission) error {
	if strings.TrimSpace(input.Text) == "" || len(input.Attachments) != 0 || len(input.Text) > 8<<10 {
		return invalid("回复请填写不超过 8 KiB 的规则说明")
	}
	index := slices.IndexFunc(current.Points, func(point chat.Point) bool { return point.ID == input.ReplyTo })
	if index < 0 {
		return ErrMissing
	}
	point := &current.Points[index]
	if point.State == chat.Confirmed {
		return invalid("这条规则已确认")
	}
	for _, previous := range current.Messages {
		if previous.ID == point.ReplyID && previous.Progress == chat.Queued {
			return ErrConflict
		}
	}
	point.ReplyID = message.ID
	point.State = chat.Clarify
	if point.Question == "" {
		point.Question = "请核对本次补充的验收预期。"
	}
	message.Progress = chat.Queued
	return nil
}

// attachRequirementSources 复用资料校验，保存完整原件并切分模型工作项。
func attachRequirementSources(current *chat.Session, message *chat.Message, input chat.Submission) (map[string]chat.Content, error) {
	if strings.TrimSpace(input.Text) == "" && len(input.Attachments) == 0 {
		return nil, invalid("请粘贴需求或选择需求资料")
	}
	uploads := input.Attachments
	hasText := slices.ContainsFunc(uploads, func(file chat.Attachment) bool {
		return (strings.EqualFold(path.Ext(file.Name), ".md") || strings.EqualFold(path.Ext(file.Name), ".markdown")) &&
			len(file.Data) != 0 && len(file.Data) <= materialfiles.MaxMarkdownBytes && utf8.Valid(file.Data) &&
			!strings.ContainsRune(string(file.Data), 0) && strings.TrimSpace(string(file.Data)) != ""
	})
	if !hasText && strings.TrimSpace(input.Text) != "" {
		uploads = append(slices.Clone(uploads), chat.Attachment{Name: "粘贴需求.md", Data: []byte(input.Text)})
	}
	total := int64(0)
	for _, upload := range uploads {
		total += int64(len(upload.Data))
	}
	for _, file := range current.Sources {
		total += int64(file.Size)
	}
	if total > materialfiles.MaxBytes || len(current.Sources)+len(uploads) > chatMaxSources {
		return nil, invalid("需求资料超过会话容量，请新建会话")
	}
	files := make(map[string]chat.Content)
	for _, upload := range uploads {
		name := strings.TrimSpace(upload.Name)
		if name == "." || name == "" || path.Base(name) != name || strings.ContainsAny(name, "\\\r\n\x00") || len(name) > 240 {
			return nil, invalid("需求附件名称无效")
		}
		checked, content := checkMaterial(current.ID, input.Connection, MaterialUpload{Name: name, Data: upload.Data})
		source := chat.Source{ID: checked.ID, MessageID: message.ID, Name: name, Kind: chat.TextSource, Error: checked.Error}
		if checked.Kind == Prototype {
			source.Kind = chat.ImageSource
		}
		var sections []chat.Section
		if source.Error == "" {
			if source.Kind == chat.TextSource {
				sections = chat.Split(string(content.Data), name)
				if len(sections) == 0 {
					source.Error = "需求正文为空"
				}
			} else {
				sections = []chat.Section{{Title: name, Progress: chat.Queued}}
			}
		}
		if source.Error == "" {
			files[source.ID] = chat.Content{SessionID: current.ID, Bytes: content.Data, MIME: content.MediaType}
			source.Size = len(content.Data)
			for i := range sections {
				sections[i].ID, sections[i].SourceID = newID(), source.ID
			}
			if len(current.Sections)+len(sections) > chatMaxSections {
				return nil, invalid("章节超过会话容量，请拆分到新的会话")
			}
			current.Sections = append(current.Sections, sections...)
			if current.Title == "新会话" {
				current.Title = chat.Short(strings.TrimSuffix(name, path.Ext(name)), 120)
				if name == "粘贴需求.md" {
					current.Title = chat.Short(strings.TrimLeft(strings.SplitN(input.Text, "\n", 2)[0], "# "), 120)
					if current.Title == "" {
						current.Title = "粘贴需求"
					}
				}
			}
		}
		current.Sources = append(current.Sources, source)
		message.SourceIDs = append(message.SourceIDs, source.ID)
	}
	return files, nil
}

// requirementChatTask 取关联开发任务或独立核对记录。独立记录不会出现在任务列表。
func (s *Service) requirementChatTask(ctx context.Context, current chat.Session) (DevelopmentTask, documentKind, error) {
	var task DevelopmentTask
	if current.TaskID != "" {
		err := s.repo.get(ctx, taskDoc, current.TaskID, &task)
		if err == nil && task.ProjectID != current.ProjectID {
			err = ErrMissing
		}
		return task, taskDoc, err
	}
	err := s.repo.get(ctx, requirementChatTaskDoc, current.ID, &task)
	if errors.Is(err, ErrMissing) {
		return DevelopmentTask{ID: current.ID, ProjectID: current.ProjectID, Name: current.Title, Requirements: []Requirement{}}, requirementChatTaskDoc, nil
	}
	return task, requirementChatTaskDoc, err
}

// chatRule 找到测试点对应的生效规则。更正后规则 ID 可变，测试点身份保持稳定。
func chatRule(task *DevelopmentTask, id string) *Requirement {
	for i := len(task.Requirements) - 1; i >= 0; i-- {
		rule := &task.Requirements[i]
		if rule.ChatPointID == id && !rule.Superseded {
			return rule
		}
	}
	return nil
}

// appendChatRule 记录共享任务版本，是否进入生成队列由调用者控制。
func appendChatRule(task *DevelopmentTask, current chat.Session, point chat.Point, coverage Coverage) {
	task.Revision++
	rule := Requirement{ID: point.ID, Kind: RequirementChatSource, SessionID: current.ID, ChatPointID: point.ID,
		ChatConnection: current.Connection, ChatPreferences: current.Preferences, ChatModule: point.Module, Source: point.Evidence,
		Expected: point.Expected, Candidate: point.Expected, UserConfirmed: true,
		Coverage: coverage, CoverageRevision: task.Revision}
	for _, part := range current.Sections {
		if part.ID == point.SectionID {
			rule.MaterialLine = point.Line
			for _, file := range current.Sources {
				if file.ID == part.SourceID {
					rule.MaterialName = file.Name
					break
				}
			}
			break
		}
	}
	task.Requirements = append(task.Requirements, rule)
}

// projectRequirementChat 合并现行规则与产物。外部确认只覆盖读回视图中的候选字段。
func (s *Service) projectRequirementChat(ctx context.Context, current *chat.Session) error {
	task, _, err := s.requirementChatTask(ctx, *current)
	if err != nil {
		return err
	}
	for i := range current.Points {
		point := &current.Points[i]
		if rule := chatRule(&task, point.ID); rule != nil {
			if err := s.projectRequirementPoint(ctx, point, *rule); err != nil {
				return err
			}
		}
	}
	return nil
}

// projectRequirementPoint 读取对应的实际用例与生成状态，资产已移除时允许重新生成。
func (s *Service) projectRequirementPoint(ctx context.Context, point *chat.Point, rule Requirement) error {
	if rule.Expected != "" {
		point.Expected, point.State, point.Question = rule.Expected, chat.Confirmed, ""
	}
	point.RuleRevision, point.AssetID, point.PriorAssetID = rule.CoverageRevision, rule.AssetID, rule.PriorAssetID
	if n := len(rule.History); n > 0 {
		point.PriorExpected = rule.History[n-1].Expected
	}
	if rule.CorrectedKind != "" && rule.Reference != "" {
		point.CorrectionSource, point.CorrectionKind, point.CorrectionSession = rule.Reference, string(rule.CorrectedKind), rule.CorrectedSession
	} else if rule.Kind == Bot || rule.Kind == Agent || rule.Kind == Terminal {
		point.CorrectionSource, point.CorrectionKind = rule.Source, string(rule.Kind)
		point.CorrectionSession, point.CorrectionMessage = rule.SessionID, rule.ID
	}
	if len(rule.Attempts) > 0 {
		point.PriorRevision = rule.Attempts[len(rule.Attempts)-1].PriorRevision
	}
	switch rule.Coverage {
	case CoveragePending:
		point.Result = chat.Generating
	case CoverageFailed:
		point.Result = chat.GenerationFailed
		point.ResultHint = "本次未生成可用的用例，请检查 AI 连接并重试。"
	case CoverageExisting, CoverageDraft:
		var asset Asset
		if err := s.repo.get(ctx, assetDoc, rule.AssetID, &asset); err != nil {
			if errors.Is(err, ErrMissing) {
				point.Result, point.AssetID = chat.GenerationFailed, ""
				point.ResultHint = "原关联的用例已被移除，可以重新生成。"
				return nil
			}
			return err
		}
		point.AssetName = asset.Draft.Name
		gaps := caseAssetGaps(asset)
		switch {
		case rule.Coverage == CoverageExisting:
			point.Result = chat.Existing
		case len(gaps) != 0 || validateDraft(Case, asset.Draft, true) != nil:
			point.Result = chat.Incomplete
			for _, gap := range gaps {
				point.DraftGaps = append(point.DraftGaps, chat.DraftGap{Step: gap.Step, Field: string(gap.Field)})
			}
			if len(gaps) == 0 {
				point.ResultHint = "请在编辑器核对用例步骤和参数。"
			}
		default:
			point.Result = chat.Draft
		}
	}
	return nil
}
