package testingworkbench

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	chat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/requirementchat"
)

// wakeRequirementChat 合并通知，排队状态保存在 SQLite。
func (s *Service) wakeRequirementChat() {
	select {
	case s.requirementChatWake <- struct{}{}:
	default:
	}
}

// requirementChatLoop 限制需求分析为一个后台工作者，模型调用在写锁之外。
func (s *Service) requirementChatLoop() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	s.wakeRequirementChat()
	for {
		select {
		case <-s.lifetime.Done():
			return
		case <-s.requirementChatWake:
		case <-ticker.C:
		}
		for s.lifetime.Err() == nil {
			current, err := s.repo.nextRequirementChat(s.lifetime)
			if err != nil {
				log.Printf("AI 测试需求会话读取失败: %v", err)
				break
			}
			if current.ID == "" {
				break
			}
			reply := slices.IndexFunc(current.Messages, func(item chat.Message) bool { return item.Progress == chat.Queued })
			if reply >= 0 {
				err = s.analyzeRequirementAnswer(current, current.Messages[reply])
			} else if section := slices.IndexFunc(current.Sections, func(item chat.Section) bool { return item.Progress == chat.Queued }); section >= 0 {
				err = s.analyzeRequirementSection(current, current.Sections[section])
			}
			if err != nil {
				if s.lifetime.Err() == nil {
					log.Printf("AI 测试需求分析结算失败: %v", err)
				}
				break
			}
		}
	}
}

// analyzeRequirementSection 读取应用登记的证据，模型完成后仅提交仍在排队的分段。
func (s *Service) analyzeRequirementSection(current chat.Session, section chat.Section) error {
	ctx := s.lifetime
	file, err := s.requirementChatContent(ctx, current.ID, section.SourceID)
	if err != nil {
		return s.settleRequirementSection(current, section, chat.Source{}, "", nil, "无法读取本章节的原件，请重试此章节。")
	}
	var source chat.Source
	for _, item := range current.Sources {
		if item.ID == section.SourceID {
			source = item
			break
		}
	}
	images, selection, scope := s.requirementAnalysisReferences(ctx, current, source, file)
	if section.Connection != nil {
		selection = chat.ModelSelection{Connection: *section.Connection, Preferences: section.Preferences}
	}
	body := ""
	if source.Kind == chat.TextSource {
		if section.Start < 0 || section.End < section.Start || section.End > len(file.Bytes) {
			return s.settleRequirementSection(current, section, source, "", nil, "原文已无法定位，请重新提交这份资料。")
		}
		body = string(file.Bytes[section.Start:section.End])
	}
	type outline struct {
		ID       string `json:"id"`       // 模型可引用的冲突点身份。
		Expected string `json:"expected"` // 有界的已知预期。
	}
	start := max(len(current.Points)-40, 0)
	known := make([]outline, 0, len(current.Points)-start)
	for _, point := range current.Points[start:] {
		known = append(known, outline{point.ID, chat.Short(point.Expected, 450)})
	}
	input := struct {
		Filename string    `json:"filename"` // 当前原件的名称。
		Section  string    `json:"section"`  // 章节标题。
		Text     string    `json:"text"`     // 当前分段完整正文，图片为空。
		Scope    string    `json:"scope"`    // 用户为文件补充的本轮测试范围。
		Known    []outline `json:"known"`    // 可供冲突核对的既有规则。
	}{source.Name, section.Title, body, scope, known}
	var found []chat.Finding
	err = s.analysisWithModel(ctx, selection, chat.AnalyzePrompt, input, images, &found)
	if errors.Is(err, ai.ErrImageInput) && source.Kind == chat.TextSource && len(images) > 0 {
		// 图片自有独立分段。文本连接仍可处理 Markdown，图片保留单项失败和重试。
		err = s.analysisWithModel(ctx, selection, chat.AnalyzePrompt, input, nil, &found)
	}
	failure := ""
	if err != nil {
		failure = "无法分析此章节，请检查 AI 连接并重试。"
	}
	return s.settleRequirementSection(current, section, source, body, found, failure)
}

// settleRequirementSection 独立结算单章，原件或模型失败均不阻塞后续章节。
func (s *Service) settleRequirementSection(current chat.Session, section chat.Section, source chat.Source, body string, found []chat.Finding, failure string) error {
	ctx := s.lifetime
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	latest, errRead := s.requirementChat(ctx, current.ProjectID, current.ID)
	if errRead != nil {
		return errRead
	}
	for i := range latest.Sections {
		part := &latest.Sections[i]
		if part.ID != section.ID || part.Progress != chat.Queued {
			continue
		}
		part.Progress, part.Error = chat.Ready, ""
		switch {
		case failure != "":
			part.Progress, part.Error = chat.Failed, failure
		case found == nil:
			part.Progress, part.Error = chat.Failed, "模型未返回可核对的规则列表，请重试此章节。"
		case len(found) > 16:
			part.Progress, part.Error = chat.Failed, "模型返回的规则过多，请重试此章节。"
		default:
			if err := saveRequirementFindings(&latest, *part, body, source, found); err != nil {
				part.Progress, part.Error = chat.Failed, err.Error()
			}
		}
		return s.saveRequirementChat(ctx, &latest, nil, nil, "")
	}
	return nil
}

// requirementAnalysisReferences 取同次上传的图文资料，图片本身还会独立分析。
func (s *Service) requirementAnalysisReferences(ctx context.Context, current chat.Session, source chat.Source, file chat.Content) ([]ai.ImageInput, chat.ModelSelection, string) {
	selection, scope := current.ModelSelection, ""
	for _, message := range current.Messages {
		if message.ID == source.MessageID {
			selection, scope = message.ModelSelection, chat.Short(message.Text, 2500)
			break
		}
	}
	if source.Kind == chat.ImageSource {
		return []ai.ImageInput{{MediaType: file.MIME, Data: file.Bytes}}, selection, scope
	}
	var images []ai.ImageInput
	for _, attached := range current.Sources {
		if attached.MessageID != source.MessageID || attached.Kind != chat.ImageSource || attached.Error != "" {
			continue
		}
		content, err := s.requirementChatContent(ctx, current.ID, attached.ID)
		if err != nil {
			continue // 这一张图的独立分段会报告读取错误。
		}
		images = append(images, ai.ImageInput{MediaType: content.MIME, Data: content.Bytes})
		if len(images) == 2 {
			break
		}
	}
	return images, selection, scope
}

// saveRequirementFindings 按原件定位证据、合并重复预期，并把模型指出的冲突留给人员确认。
func saveRequirementFindings(current *chat.Session, section chat.Section, raw string, source chat.Source, findings []chat.Finding) error {
	proposals := make([]chat.Point, 0, len(findings))
	for _, finding := range findings {
		evidence, expected := chat.Short(finding.Evidence, 1800), chat.Short(finding.Expected, 2000)
		question := chat.Short(finding.Question, 1000)
		if evidence == "" || (expected == "" && question == "") {
			return errorsForRequirementEvidence()
		}
		line := 0
		if source.Kind == chat.TextSource {
			offset := strings.Index(raw, evidence)
			if offset < 0 {
				return errorsForRequirementEvidence()
			}
			line = section.Line + strings.Count(raw[:offset], "\n")
		}
		if slices.ContainsFunc(current.Points, func(item chat.Point) bool {
			return expected != "" && item.Expected == expected
		}) || slices.ContainsFunc(proposals, func(item chat.Point) bool {
			return expected != "" && item.Expected == expected
		}) {
			continue
		}
		title := chat.Short(finding.Title, 160)
		if title == "" {
			title = chat.Short(expected, 110)
		}
		if title == "" {
			title = chat.Short(question, 110)
		}
		point := chat.Point{ID: newID(), SectionID: section.ID, Title: title, Module: chat.Short(finding.Module, 160),
			Evidence: evidence, Expected: expected, Line: line, State: chat.Candidate, Result: chat.NotGenerated}
		if finding.Clarify || source.Kind == chat.ImageSource || expected == "" || question != "" || finding.ConflictWith != "" {
			point.State = chat.Clarify
			if question == "" {
				question = "请确认这条规则可用于验收的具体预期。"
			}
			point.Question = question
		}
		if slices.ContainsFunc(current.Points, func(item chat.Point) bool { return item.ID == finding.ConflictWith }) {
			point.ConflictPointID = finding.ConflictWith
		}
		proposals = append(proposals, point)
	}
	if len(current.Points)+len(proposals) > chatMaxPoints {
		return invalid("测试点达到当前会话容量，请将剩余章节拆到新会话")
	}
	for _, point := range proposals {
		for i := range current.Points {
			old := &current.Points[i]
			if old.ID != point.ConflictPointID || old.State == chat.Confirmed {
				continue
			}
			old.State, old.ConflictPointID = chat.Clarify, point.ID
			old.Question = "与另一处需求存在冲突，请确认适用范围和验收预期。"
		}
	}
	current.Points = append(current.Points, proposals...)
	return nil
}

// errorsForRequirementEvidence 告知用户分段未完成，以免把无法验证的来源显示为已读完。
func errorsForRequirementEvidence() error {
	return invalid("模型返回的证据无法定位到本章节原文，请重试")
}

// analyzeRequirementAnswer 只解析指定测试点的最新回答，较晚结果不能覆盖新提交。
func (s *Service) analyzeRequirementAnswer(current chat.Session, reply chat.Message) error {
	ctx := s.lifetime
	index := slices.IndexFunc(current.Points, func(point chat.Point) bool { return point.ID == reply.ReplyTo })
	var found chat.Clarification
	var failure error
	if index >= 0 && current.Points[index].ReplyID == reply.ID {
		point := current.Points[index]
		input := struct {
			Evidence string `json:"evidence"` // 原始证据。
			Question string `json:"question"` // 用户正在回答的问题。
			Answer   string `json:"answer"`   // 用户提交的答复。
		}{point.Evidence, point.Question, reply.Text}
		failure = s.analysisWithModel(ctx, reply.ModelSelection, chat.AnswerPrompt, input, nil, &found)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	latest, err := s.requirementChat(ctx, current.ProjectID, current.ID)
	if err != nil {
		return err
	}
	for i := range latest.Messages {
		message := &latest.Messages[i]
		if message.ID != reply.ID || message.Progress != chat.Queued {
			continue
		}
		message.Progress, message.Error = chat.Ready, ""
		if failure != nil {
			message.Progress, message.Error = chat.Failed, "未能核对这条回答，请检查 AI 连接或重试。"
		}
		for j := range latest.Points {
			point := &latest.Points[j]
			if point.ID != reply.ReplyTo || point.ReplyID != reply.ID || point.State == chat.Confirmed || failure != nil {
				continue
			}
			if expected := chat.Short(found.Expected, 2000); expected != "" && strings.TrimSpace(found.Question) == "" {
				point.Expected, point.State, point.Question = expected, chat.Candidate, ""
			} else {
				point.State = chat.Clarify
				if question := chat.Short(found.Question, 1000); question != "" {
					point.Question = question
				}
			}
		}
		return s.saveRequirementChat(ctx, &latest, nil, nil, "")
	}
	return nil
}
