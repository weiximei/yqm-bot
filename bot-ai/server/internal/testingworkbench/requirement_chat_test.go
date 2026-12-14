package testingworkbench

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	chat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/requirementchat"
)

// TestRequirementSubmissionKeepsLegacyFingerprint 验证旧提交可续接，改变模型时按提交身份拒绝重放。
func TestRequirementSubmissionKeepsLegacyFingerprint(t *testing.T) {
	s, _, project, _ := setupService(t)
	ctx := t.Context()
	current, err := s.NewRequirementChat(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	input := chat.Submission{ID: "0fd90e19-2f59-4c85-b493-d301c4a52799", Text: "订单应显示编号。", ModelSelection: chat.ModelSelection{Connection: string(ai.ProviderCodex)}}
	legacy := struct {
		ID          string            `json:"id"`          // 旧请求生成的消息身份。
		Text        string            `json:"text"`        // 原始需求正文。
		ReplyTo     string            `json:"replyTo"`     // 旧请求的可选补充目标。
		Connection  string            `json:"connection"`  // 原有的连接键。
		Attachments []chat.Attachment `json:"attachments"` // 当时提交的附件。
	}{input.ID, input.Text, input.ReplyTo, input.Connection, input.Attachments}
	sum := sha256.New()
	if err := json.NewEncoder(sum).Encode(legacy); err != nil {
		t.Fatal(err)
	}
	current.Messages = append(current.Messages, chat.Message{
		ID: input.ID, Text: input.Text, Progress: chat.Ready, ModelSelection: input.ModelSelection,
		Fingerprint: hex.EncodeToString(sum.Sum(nil)), SourceIDs: []string{},
	})
	if err := s.repo.save(ctx, requirementChatDoc, current.ID, current); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SubmitRequirementChat(ctx, project.ID, current.ID, input); err != nil {
		t.Fatalf("重复请求应读回旧消息：%v", err)
	}
	input.Preferences = &ai.Preferences{Model: "fixture-pro", Effort: ai.EffortHigh}
	if _, err := s.SubmitRequirementChat(ctx, project.ID, current.ID, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("相同身份改变偏好应返回冲突：%v", err)
	}
	input.Preferences = &ai.Preferences{Model: "无效\n模型"}
	if _, err := s.SubmitRequirementChat(ctx, project.ID, current.ID, input); !errors.Is(err, ErrInput) {
		t.Fatalf("无效模型标识应在入队前拒绝：%v", err)
	}
}

// waitForChatPoint 等待后台队列写入可读的实际用例状态。
func waitForChatPoint(t *testing.T, s *Service, projectID, sessionID string, status chat.ResultState) chat.Session {
	t.Helper()
	for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); {
		latest, err := s.RequirementChat(t.Context(), projectID, sessionID)
		if err != nil {
			t.Fatal(err)
		}
		if latest.Points[0].Result == status {
			return latest
		}
		time.Sleep(8 * time.Millisecond)
	}
	t.Fatalf("需求会话未进入 %s", status)
	return chat.Session{}
}

// TestRequirementChatReusesAndPublishesOriginal 验证独立生成可复用已发布用例，关联后更正并发布原用例的新版本。
func TestRequirementChatReusesAndPublishesOriginal(t *testing.T) {
	s, _, project, _ := setupService(t)
	ctx := t.Context()
	before, after := "付款后 30 分钟内可取消", "付款后 15 分钟内可取消"
	original, err := s.SaveAsset(ctx, project.ID, Asset{Kind: Case, Draft: Definition{Name: "取消时间边界", Goal: before,
		Steps: []Step{{Name: "核对原时限", Phase: Verify, Action: TextEquals, Target: "order.limit", Value: "30 分钟"}}}}, true)
	if err != nil {
		t.Fatal(err)
	}
	current, err := s.NewRequirementChat(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	current.Points = []chat.Point{{ID: "order-limit", Title: "订单取消时限", Evidence: before, Expected: before, State: chat.Candidate, Result: chat.NotGenerated}}
	if err := s.repo.save(ctx, requirementChatDoc, current.ID, current); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GenerateRequirementChat(ctx, project.ID, current.ID, chat.Selection{Revision: current.Revision, IDs: []string{"order-limit"}}, chat.ModelSelection{}); !errors.Is(err, ErrInput) {
		t.Fatalf("未确认规则不应入队：%v", err)
	}
	current, err = s.ConfirmRequirementChat(ctx, project.ID, current.ID, chat.Selection{Revision: current.Revision, IDs: []string{"order-limit"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.GenerateRequirementChat(ctx, project.ID, current.ID, chat.Selection{Revision: current.Revision, IDs: []string{"order-limit"}}, chat.ModelSelection{}); err != nil {
		t.Fatal(err)
	}
	current = waitForChatPoint(t, s, project.ID, current.ID, chat.Existing)
	if current.Points[0].AssetID != original.ID {
		t.Fatalf("相同预期应复用已保存用例：%+v", current.Points[0])
	}
	task, err := s.SaveTask(ctx, DevelopmentTask{ProjectID: project.ID, Name: "订单验收", EnvironmentID: project.Environments[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	current, err = s.LinkRequirementChat(ctx, project.ID, current.ID, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveLink(ctx, Link{Kind: Agent, SessionID: "agent-window", TaskID: task.ID, Disabled: true}); err != nil {
		t.Fatal(err)
	}
	point := current.Points[0]
	if err := s.repo.get(ctx, taskDoc, task.ID, &task); err != nil {
		t.Fatal(err)
	}
	// 这条规则曾从 Bot 自动收集，后续 Agent 手工确认需要显示自己的原话。
	prior := chatRule(&task, point.ID)
	prior.Kind, prior.SessionID = Bot, "bot-window"
	if err := s.repo.save(ctx, taskDoc, task.ID, task); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CorrectRequirementFromConversation(ctx, RequirementChatCorrection{
		Kind: Agent, SessionID: "agent-window", RuleID: point.ID,
		Revision: point.RuleRevision, Source: "确认调整为 15 分钟", Expected: after,
	}); err != nil {
		t.Fatal(err)
	}
	// 此夹具未配置模型，等待失败后写入固定建议稿以单独核对采用及旧版本保留。
	current = waitForChatPoint(t, s, project.ID, current.ID, chat.GenerationFailed)
	if current.Points[0].Expected != after || current.Points[0].PriorAssetID != original.ID ||
		current.Points[0].CorrectionSource != "确认调整为 15 分钟" || current.Points[0].CorrectionKind != string(Agent) {
		t.Fatalf("已确认更正应回显原用例和确认原话：%+v", current.Points[0])
	}
	draft, err := s.SaveAsset(ctx, project.ID, Asset{Kind: Case, Draft: Definition{Name: "取消时间边界修订", Goal: after,
		Steps: []Step{{Name: "核对新时限", Phase: Verify, Action: TextEquals, Target: "order.limit", Value: "15 分钟"}}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.repo.get(ctx, taskDoc, task.ID, &task); err != nil {
		t.Fatal(err)
	}
	rule := chatRule(&task, point.ID)
	rule.Coverage, rule.AssetID = CoverageDraft, draft.ID
	rule.Attempts = append(rule.Attempts, CoverageAttempt{ID: "fixture-revision", AssetID: draft.ID,
		PriorAssetID: original.ID, PriorRevision: original.Revision, RuleRevision: rule.CoverageRevision, State: CoverageAttemptReady})
	if err := s.repo.save(ctx, taskDoc, task.ID, task); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyRequirementChatRevision(ctx, project.ID, current.ID, point.ID, rule.CoverageRevision, draft.Revision+1); !errors.Is(err, ErrConflict) {
		t.Fatalf("过期建议稿不应保存：%v", err)
	}
	current, err = s.ApplyRequirementChatRevision(ctx, project.ID, current.ID, point.ID, rule.CoverageRevision, draft.Revision)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.ProjectAsset(ctx, project.ID, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Versions) != 2 || saved.Versions[0].Definition.Goal != before || saved.Current.Definition.Goal != after ||
		current.Points[0].AssetID != original.ID || current.Points[0].Result != chat.Existing {
		t.Fatalf("修订应应用到同一用例并保留旧版本：%+v / %+v", saved, current.Points[0])
	}
}
