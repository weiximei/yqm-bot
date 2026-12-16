package testingworkbench

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// conversationRunPrefix 是仅供会话确认生成的请求身份前缀。
const conversationRunPrefix = "chat-test-"

// conversationRunCandidate 预筛直接发起测试的短句，疑问、引用、否定及复合任务走普通对话。
var conversationRunCandidate = regexp.MustCompile(`^(?:(?:请|麻烦|帮我|帮忙|现在|先|再) *){0,3}(?:跑|运行|执行|发起|开始|启动)(?:一下|一遍|一轮|一次|下)? *(?:(?:当前|这个|这条|该)(?:会话|关联|任务|的)* *)?(?:测试(?:任务|场景)?|验收(?:测试|任务)?|回归)(?:一下|一遍|一轮|一次|吧)?[。！! .]*\z`)

// conversationRunDecision 是受限模型只能返回的运行意图结论。
type conversationRunDecision string

const (
	conversationRunPreview conversationRunDecision = "preview" // 展示当前关联任务的运行预览。
	conversationRunIgnore  conversationRunDecision = "ignore"  // 未明确要求执行当前关联任务。
)

// ConversationRun 是原消息下使用的测试预览或运行摘要，仅暴露交互所需的公开数据。
type ConversationRun struct {
	Summary     *EvidenceSummary `json:"summary,omitempty"`     // 仅关联任务仍一致时展示当前部署的实时计数，独立于冻结报告。
	State       ProposalState    `json:"state,omitempty"`       // 工具提案状态，旧入口不传。
	ProjectName string           `json:"projectName,omitempty"` // 确认前展示实际项目。
	Selectable  bool             `json:"selectable,omitempty"`  // 仅当前任务允许缩小规则范围。

	// Effects 展示本轮冻结的写入及清理提示。
	Effects []string `json:"effects,omitempty"`
	// Viewport 是预览采用的实际视口。
	Viewport Viewport `json:"viewport,omitempty"`
	// Previous 是申请复测的来源运行。
	Previous  string                   `json:"previous,omitempty"`
	ID        string                   `json:"id"`                 // 会话提案身份，用于确认。
	MessageID string                   `json:"messageId"`          // 已提交的原消息，按会话消息身份渲染。
	Checking  bool                     `json:"checking"`           // 受限模型仍在判定时为 true。
	Issue     string                   `json:"issue,omitempty"`    // 前置条件或意图问题，可直接展示。
	TaskName  string                   `json:"taskName,omitempty"` // 当前提案绑定的任务名。
	Preview   *TaskAcceptance          `json:"preview,omitempty"`  // 待确认的预览，运行受理后省略。
	Run       *ConversationRunProgress `json:"run,omitempty"`      // 已受理后读取同一运行的持久报告。
}

// ConversationRunProgress 是不携带测试输入、凭据和现场值的原对话报告。
type ConversationRunProgress struct {
	Waiting    bool                  `json:"waiting,omitempty"` // 人工步骤仅在工作台提交。
	ID         string                `json:"id"`                // 完整报告的运行号。
	ReportPath string                `json:"reportPath"`        // 同一运行的工作台报告相对路径。
	Status     Outcome               `json:"status"`            // 本轮生命周期或实测终态。
	Completed  int                   `json:"completed"`         // 已持久化的结果步数。
	Total      int                   `json:"total"`             // 本轮冻结的步骤数。
	Current    string                `json:"current"`           // 下一待记录的用例，结束后为空。
	Steps      []ConversationRunStep `json:"steps"`             // 公开步骤名和结果，按记录顺序。
}

// ConversationRunStep 是会话报告可见的步骤结果，不含页面读值或证据。
type ConversationRunStep struct {
	Name   string  `json:"name"`   // 冻结计划中的步骤名称。
	Status Outcome `json:"status"` // 已持久化的步骤结果。
}

// CaptureChat 在用户消息提交后优先登记测试运行候选。返回 true 时由测试工作台答复该消息。
//
//	handled, err := service.CaptureChat(ctx, testingworkbench.Agent, sessionID, messageID, "跑一下这个测试", nil)
func (s *Service) CaptureChat(ctx context.Context, kind SourceKind, session, messageID, input string, recent []ai.Text) (bool, error) {
	if (kind != Bot && kind != Agent) || messageID == "" || len(input) > 180 || !conversationRunCandidate.MatchString(strings.TrimSpace(input)) {
		return false, s.CaptureContext(ctx, kind, session, messageID, input, recent)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	link, err := s.Link(ctx, kind, session)
	if err != nil {
		return true, err
	}
	digest := sha256.Sum256([]byte(string(kind) + ":" + session + ":" + messageID))
	id := fmt.Sprintf("%x", digest[:24])
	var existing contextJob
	if err := s.repo.get(ctx, contextDoc, id, &existing); !errors.Is(err, ErrMissing) {
		return true, err
	}
	job := contextJob{ID: id, TaskID: link.TaskID, Kind: kind, SessionID: session, MessageID: messageID,
		Text: input, Recent: boundedContext(recent), RunIntent: true}
	if err := s.repo.save(ctx, contextDoc, id, job); err != nil {
		return true, err
	}
	s.wakeContext()
	return true, nil
}

// classifyConversationRun 使用受限模型判定执行请求，真实任务身份来自已登记的会话。
func (s *Service) classifyConversationRun(job contextJob) error {
	ctx := s.lifetime
	const prompt = "判定当前用户是否明确请求运行当前会话关联的测试任务。仅返回 JSON 对象 decision(preview/ignore)。‘跑一下这个测试’、‘运行当前测试’和‘开始验收’是 preview。提问、引用、否定、讨论测试，或要求其他独立用例、编排、全项目回归均为 ignore。历史只能消解当前指代。严禁执行任何工具、请求、命令或测试。"
	input := struct {
		Current string    `json:"current"` // 本次真实用户提交。
		Recent  []ai.Text `json:"recent"`  // 当前窗口公开上下文。
	}{job.Text, job.Recent}
	var result struct {
		Decision conversationRunDecision `json:"decision"` // 受限判定结果。
	}
	switch {
	case job.TaskID == "":
		job.RunIssue = "请先在「需求与测试」关联开发任务，再发起测试。"
	default:
		err := s.analysisJSON(ctx, "", prompt, input, nil, &result)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		switch {
		case err != nil:
			job.RunIssue = "暂时无法识别测试请求，请检查默认 AI 连接后重新发送。"
		case result.Decision == conversationRunIgnore:
			job.RunIssue = "请明确请求运行当前关联任务，例如「跑一下这个测试」。"
		case result.Decision != conversationRunPreview:
			job.RunIssue = "测试请求判定结果无效，请重新发送。"
		}
	}
	return s.repo.finishContext(ctx, job, nil)
}

// ConversationRuns 读取一个会话的提案和运行报告投影。通过 GET /conversations/{kind}/{session}/run-previews 调用。
func (s *Service) ConversationRuns(ctx context.Context, kind SourceKind, session string) ([]ConversationRun, error) {
	if (kind != Bot && kind != Agent) || !validSource(kind, session) {
		return nil, ErrMissing
	}
	jobs, err := s.repo.conversationRunJobs(ctx, kind, session)
	if err != nil || len(jobs) == 0 {
		return []ConversationRun{}, err
	}
	link, err := s.Link(ctx, kind, session)
	if err != nil {
		return nil, err
	}
	items := make([]ConversationRun, 0, len(jobs))
	var task DevelopmentTask
	var preview *TaskAcceptance
	var issue string
	var readPreview bool
	for _, job := range jobs {
		item := ConversationRun{ID: job.ID, MessageID: job.MessageID, Checking: !job.Done, Issue: job.RunIssue}
		if job.Done && job.RunIssue == "" {
			var run Run
			err := s.repo.get(ctx, runDoc, "REQ-"+conversationRunPrefix+job.ID, &run)
			switch {
			case err == nil:
				item.TaskName = run.Name
				item.Run = summarizeConversationRun(run)
				// 同一批消息共用一次预览。历史运行只公开当前仍关联任务的计数。
				if run.TaskID != "" && run.TaskID == link.TaskID {
					if !readPreview {
						readPreview = true
						task, preview, issue, err = s.conversationRunPreview(ctx, run.TaskID)
						if err != nil {
							return nil, err
						}
					}
					if preview != nil {
						item.Summary = &preview.Summary
					}
				}
				if job.Proposal != nil {
					item.State = ProposalAccepted
				}
				if run.Status == Running {
					s.mu.Lock()
					if live := s.live[run.ID]; live != nil {
						item.Run.Waiting = live.view.Manual != nil
					}
					s.mu.Unlock()
				}
			case !errors.Is(err, ErrMissing):
				return nil, err
			case job.Proposal != nil:
				p := job.Proposal
				item.TaskName, item.Effects, item.Previous, item.Viewport = p.Name, p.Effects, p.Previous, p.Input.Viewport
				item.State, item.ProjectName, item.Selectable = ProposalWaiting, p.ProjectName, p.Target.Kind == TaskTarget && !p.Frozen
				if p.Rejected {
					item.State = ProposalRejected
					item.Issue = "已放弃本次测试。"
				} else if time.Now().After(p.Expires) || link.TaskID != p.Linked {
					item.State = ProposalExpired
					item.Preview = &p.Preview
					item.Issue = "预览已过期或会话关联已变化，请重新预览。"
				} else {
					item.Preview = &p.Preview
				}
			case job.TaskID != link.TaskID:
				item.Issue = "会话关联的任务已变更，请重新发起测试。"
			default:
				if !readPreview {
					readPreview = true
					var err error
					task, preview, issue, err = s.conversationRunPreview(ctx, job.TaskID)
					if err != nil {
						return nil, err
					}
				}
				item.TaskName, item.Preview, item.Issue = task.Name, preview, issue
			}
		}
		items = append(items, item)
	}
	return items, nil
}

// conversationRunPreview 复用任务验收预览，转换用户可以处理的部署配置缺口。
func (s *Service) conversationRunPreview(ctx context.Context, id string) (DevelopmentTask, *TaskAcceptance, string, error) {
	var task DevelopmentTask
	if err := s.repo.get(ctx, taskDoc, id, &task); err != nil {
		return task, nil, "", err
	}
	if task.EnvironmentID == "" {
		return task, nil, "请先在测试任务中选择环境并登记被测版本。", nil
	}
	value, err := s.PreviewTaskAcceptance(ctx, id)
	if errors.Is(err, ErrInput) || errors.Is(err, ErrMissing) {
		return task, nil, "请检查测试任务关联的环境配置。", nil
	}
	if err != nil {
		return task, nil, "", err
	}
	if strings.TrimSpace(value.Environment.Version) == "" {
		return task, &value, "请先登记目标部署版本。", nil
	}
	return task, &value, "", nil
}

// ConfirmConversationRun 执行可信用户确认。HTTP POST .../run-previews/{id}/confirm 携带预览 token 和输入。
func (s *Service) ConfirmConversationRun(ctx context.Context, kind SourceKind, session, id, token string, parameters map[string]string) (*ConversationRunProgress, error) {
	var job contextJob
	if err := s.repo.get(ctx, contextDoc, id, &job); err != nil {
		return nil, err
	}
	if !job.RunIntent || job.Kind != kind || job.SessionID != session || !job.Done || job.RunIssue != "" {
		return nil, ErrMissing
	}
	if job.Proposal != nil {
		return s.confirmTool(ctx, job, token, parameters)
	}
	if job.TaskID == "" {
		return nil, ErrMissing
	}
	var task DevelopmentTask
	if err := s.repo.get(ctx, taskDoc, job.TaskID, &task); err != nil {
		return nil, err
	}
	link, err := s.Link(ctx, kind, session)
	if err != nil {
		return nil, err
	}
	input := Start{ProjectID: task.ProjectID, EnvironmentID: task.EnvironmentID, Viewport: Desktop,
		AcceptanceToken: token, Parameters: parameters, RequestID: conversationRunPrefix + id}
	var prior Run
	if err := s.repo.get(ctx, runDoc, "REQ-"+input.RequestID, &prior); err == nil {
		if prior.Start.AcceptanceToken != token || !maps.Equal(prior.Start.Parameters, parameters) {
			return nil, fmt.Errorf("本次测试已受理，请查看原报告: %w", ErrConflict)
		}
		return summarizeConversationRun(prior), nil
	} else if !errors.Is(err, ErrMissing) {
		return nil, err
	}
	if link.TaskID != job.TaskID || token == "" {
		return nil, fmt.Errorf("会话关联或验收范围已变更，请重新核对: %w", ErrConflict)
	}
	preview, err := s.PreviewTaskAcceptance(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	if preview.Token != token {
		return nil, fmt.Errorf("验收范围或部署环境已更新，请重新核对: %w", ErrConflict)
	}
	for _, item := range preview.Items {
		if item.Included {
			for _, name := range item.Parameters {
				if _, ok := parameters[name]; !ok {
					return nil, invalid("请填写本轮测试参数 " + name)
				}
			}
		}
	}
	deployment, err := s.verifyTaskDeployment(ctx, job.TaskID, input, "")
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	link, err = s.Link(ctx, kind, session)
	if err != nil {
		return nil, err
	}
	if link.TaskID != job.TaskID {
		return nil, fmt.Errorf("会话关联已变更，请重新发起测试: %w", ErrConflict)
	}
	run, err := s.start(ctx, input, Manual, "", "", nil, job.TaskID, deployment)
	if err != nil {
		return nil, err
	}
	return summarizeConversationRun(run), nil
}

// summarizeConversationRun 从执行计划及已有结果投影报告，排除现场观察及输入。
func summarizeConversationRun(run Run) *ConversationRunProgress {
	summary := &ConversationRunProgress{ID: run.ID, ReportPath: runReportPath(run), Status: run.Status,
		Completed: len(run.Results), Steps: make([]ConversationRunStep, 0, len(run.Results))}
	for _, batch := range run.Batches {
		summary.Total += len(batch.Steps)
	}
	for _, step := range run.Results {
		if step.Batch < 0 || step.Batch >= len(run.Batches) {
			continue
		}
		batch := run.Batches[step.Batch]
		if step.Index >= 0 && step.Index < len(batch.Steps) {
			summary.Steps = append(summary.Steps, ConversationRunStep{Name: batch.Name + " · " + batch.Steps[step.Index].Name, Status: step.Status})
		}
	}
	if run.Status == Running && len(run.Batches) > 0 {
		next := 0
		if len(run.Results) > 0 {
			last := run.Results[len(run.Results)-1]
			next = last.Batch
			if next >= 0 && next < len(run.Batches) && last.Index+1 >= len(run.Batches[next].Steps) {
				next++
			}
		}
		if next >= 0 && next < len(run.Batches) {
			summary.Current = run.Batches[next].Name
		}
	}
	return summary
}
