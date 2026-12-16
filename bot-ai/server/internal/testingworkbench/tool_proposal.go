package testingworkbench

import (
	"context"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/builtin"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"maps"
	"slices"
	"strings"
	"time"
)

// ToolTarget 描述模型可申请预览的目标，不接受用户许可和实际输入。
type ToolTarget struct {
	Kind          AssetKind `json:"kind"`                    // 任务、用例、编排或套件。
	ID            string    `json:"id"`                      // 当前项目内的身份。
	RuleIDs       []string  `json:"ruleIds,omitempty"`       // 仅任务子集。
	Version       int       `json:"version,omitempty"`       // 指定历史版本，默认当前。
	DraftRevision int       `json:"draftRevision,omitempty"` // 显式试跑的草稿修订。
}

// TaskTarget 只用于预览，不能作为资产种类保存。
const TaskTarget AssetKind = "task"

// ProposalState 区分等待、失效、拒绝和已受理，最终验收仍以报告为准。
type ProposalState string

const (
	ProposalWaiting  ProposalState = "awaiting_confirmation" // 仅用户可在卡片提交。
	ProposalAccepted ProposalState = "accepted"              // 已有持久运行，不可修改。
	ProposalExpired  ProposalState = "expired"               // 已过期或会话关联改变。
	ProposalRejected ProposalState = "rejected"              // 用户明确放弃，原提案不能重放。
)

// toolProposal 与原消息共同保存；模型只能得到公开范围，不持有确认令牌。
type toolProposal struct {
	Rejected    bool   // 已拒绝的卡片不可恢复。
	ProjectName string // 可信确认界面显示的项目。

	Scope    builtin.Scope  // 工具调用身份，确认时重新核验。
	Linked   string         // 预览时的会话绑定。
	Input    Start          // 已冻结的范围，参数仅在确认时填入。
	Target   ToolTarget     // 需要重算的具体目标。
	Preview  TaskAcceptance // 用户看到的预览。
	Name     string         // 目标名称。
	Expires  time.Time      // 预览有效期。
	Previous string         // 原始运行，仅复测使用。
	Frozen   bool           // 按历史快照复测。
	Effects  []string       // 写入及清理提示。
}

// toolSource 从宿主冻结的会话取得测试来源，不读取模型提交的身份。
func toolSource(scope builtin.Scope) (SourceKind, string) {
	if scope.Target.Agent {
		return Agent, scope.Turn
	}
	return Bot, scope.Turn + ":user"
}

// ToolProjects 只返回会话绑定或当前已登记工作区下的项目，未注册目录无权枚举。
// 例如 projects, task, err := service.ToolProjects(ctx, scope)。
func (s *Service) ToolProjects(ctx context.Context, scope builtin.Scope) ([]Project, DevelopmentTask, error) {
	var task DevelopmentTask
	kind, _ := toolSource(scope)
	link, err := s.Link(ctx, kind, scope.Target.Conversation)
	if err != nil || scope.CallID == "" || scope.Target.Workspace == policy.Unregistered {
		return nil, task, ErrMissing
	}
	if link.TaskID != "" {
		if err = s.repo.get(ctx, taskDoc, link.TaskID, &task); err != nil {
			return nil, task, err
		}
	}
	projects, err := list[Project](ctx, s.repo, projectDoc, -1)
	if err != nil {
		return nil, task, err
	}
	return slices.DeleteFunc(projects, func(p Project) bool {
		return p.ID != task.ProjectID && (scope.Target.Workspace == "" || p.WorkspaceID == nil || *p.WorkspaceID != scope.Target.Workspace)
	}), task, nil
}

// ToolAssets 返回单页同项目资产，由工具适配器投影公开字段。
func (s *Service) ToolAssets(ctx context.Context, project, query string, offset int) ([]Asset, error) {
	return s.repo.toolAssets(ctx, project, query, offset)
}

// QueueToolDraft 在调用返回前登记进度，释放外层模型后由工作台按已有额度生成。
// 例如 job, err := service.QueueToolDraft(ctx, project, goal, Case)。
func (s *Service) QueueToolDraft(ctx context.Context, project, goal string, kind AssetKind) (string, error) {
	req, err := (DraftRequest{ProjectID: project, Goal: goal, RequestID: "job-" + newID(), DraftReferences: DraftReferences{SkipSource: true}}).prepare(true)
	if err != nil || kind != Case && kind != Flow {
		return "", ErrInput
	}
	_, err = s.runDraft(ctx, project, req.RequestID, kind, func(run context.Context, progress draftProgress) (Asset, error) {
		if kind == Case {
			return s.draftCase(run, CaseDraftRequest{DraftRequest: req}, progress)
		}
		return s.draftFlow(run, req, progress)
	}, true)
	return req.RequestID, err
}

// ProposeToolRun 只登记预览，按会话、消息、序号及目标去重。重新预览替换未提交的旧范围。
// 例如 card, err := service.ProposeToolRun(ctx, scope, project, env, target, Desktop, "", false, 0)。
func (s *Service) ProposeToolRun(ctx context.Context, scope builtin.Scope, project, env string, target ToolTarget, viewport Viewport, previous string, frozen bool, index int) (ConversationRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kind, message := toolSource(scope)
	if viewport == "" {
		viewport = Desktop
	}
	if viewport != Desktop && viewport != Mobile || scope.Turn == "" || index < 0 || index >= 8 {
		return ConversationRun{}, ErrInput
	}
	id := policy.Digest([]any{scope.Target.Owner, scope.Target.Conversation, scope.Target.Member, kind, message, index, target.Kind, target.ID, previous})[:48]
	var prior contextJob
	if err := s.repo.get(ctx, contextDoc, id, &prior); err == nil && prior.Proposal != nil && prior.Proposal.Rejected {
		return ConversationRun{}, ErrConflict
	} else if err != nil && !errors.Is(err, ErrMissing) {
		return ConversationRun{}, err
	}
	if run, err := s.Run(ctx, "REQ-"+conversationRunPrefix+id); err == nil {
		return ConversationRun{ID: id, Run: summarizeConversationRun(run)}, nil
	} else if !errors.Is(err, ErrMissing) {
		return ConversationRun{}, err
	}
	projects, task, err := s.ToolProjects(ctx, scope)
	if err != nil || !slices.ContainsFunc(projects, func(p Project) bool { return p.ID == project }) {
		return ConversationRun{}, ErrMissing
	}
	p := &toolProposal{Scope: scope, Linked: task.ID, Input: Start{ProjectID: project, EnvironmentID: env, Viewport: viewport, RequestID: conversationRunPrefix + id}, Target: target, Previous: previous, Frozen: frozen, Expires: time.Now().Add(15 * time.Minute)}
	j := contextJob{ID: id, Kind: kind, MessageID: message, SessionID: scope.Target.Conversation, RunIntent: true, Done: true, Proposal: p}
	if target.Kind == TaskTarget {
		if task.ID == "" || task.ID != target.ID {
			return ConversationRun{}, ErrMissing
		}
		j.TaskID = target.ID
	}
	if err = s.buildToolPreview(ctx, &j); err != nil {
		return ConversationRun{}, err
	}
	if err = s.repo.save(ctx, contextDoc, id, j); err != nil {
		return ConversationRun{}, err
	}
	return ConversationRun{ID: id, MessageID: message, TaskName: p.Name, Preview: &p.Preview, Effects: p.Effects, Viewport: viewport, Previous: previous}, nil
}

// buildToolPreview 在写锁下冻结表单与依赖，确认时重新计算，避免成员变化后误跑。
func (s *Service) buildToolPreview(ctx context.Context, j *contextJob) error {
	p := j.Proposal
	input, t := &p.Input, p.Target
	var project Project
	if err := s.repo.get(ctx, projectDoc, input.ProjectID, &project); err != nil {
		return err
	}
	env, err := environment(project, input.EnvironmentID)
	if err != nil {
		return err
	}
	p.ProjectName = project.Name
	view := TaskAcceptance{Environment: env}
	var batches []Batch
	switch {
	case p.Frozen:
		run, e := s.Run(ctx, p.Previous)
		if e != nil || !terminal(run.Status) || run.Start.ProjectID != project.ID || run.Environment.ID != env.ID || run.Environment.URL != env.URL || run.BrowserFailure != nil {
			return ErrConflict
		}
		batches = run.Batches
		p.Name = "按原快照复测 · " + run.Name
		view.Items = []TaskAcceptanceItem{{Acceptance: Acceptance{Included: true, Requirement: Requirement{ID: run.ID, Expected: "沿用原报告定义、参数及执行器"}}, Name: run.Name, Parameters: []string{}}}
	case t.Kind == TaskTarget:
		var task DevelopmentTask
		if t.Version != 0 || t.DraftRevision != 0 || s.repo.get(ctx, taskDoc, t.ID, &task) != nil || task.ProjectID != project.ID || task.EnvironmentID != env.ID || env.Version == "" {
			return ErrConflict
		}
		view, err = s.previewAcceptance(ctx, task, env)
		if err != nil {
			return err
		}
		input.AcceptanceToken, input.RuleIDs = view.Token, t.RuleIDs
		p.Name = task.Name
		for i, id := range t.RuleIDs {
			if slices.Contains(t.RuleIDs[:i], id) || !slices.ContainsFunc(view.Items, func(x TaskAcceptanceItem) bool { return x.Requirement.ID == id }) {
				return ErrInput
			}
		}
		for i := range view.Items {
			item := &view.Items[i]
			if len(t.RuleIDs) > 0 && !slices.Contains(t.RuleIDs, item.Requirement.ID) {
				item.Included = false
				item.Reason = "本轮未选择"
			}
			if item.Included {
				batches = append(batches, item.batches...)
			}
		}
	case t.Kind == Case || t.Kind == Flow || t.Kind == Suite:
		var a Asset
		if len(t.RuleIDs) > 0 || t.Version < 0 || t.DraftRevision < 0 || t.Version > 0 && t.DraftRevision > 0 || s.repo.get(ctx, assetDoc, t.ID, &a) != nil || a.ProjectID != project.ID || a.Kind != t.Kind {
			return ErrInput
		}
		if t.DraftRevision > 0 && a.Revision != t.DraftRevision {
			return ErrConflict
		}
		input.AssetID, input.Version, input.Current = a.ID, t.Version, t.DraftRevision == 0 && t.Version == 0
		version := input.Version
		if input.Current {
			version = currentDefinitionVersion
		}
		def, e := definition(a, version)
		if e != nil {
			return e
		}
		batches, err = s.plan(ctx, a, version)
		if err != nil {
			return err
		}
		params := []string{}
		if a.Kind == Flow {
			check, e := s.inspectFlow(ctx, a.ProjectID, def.Members)
			if e != nil {
				return e
			}
			params = check.Inputs
		} else {
			for _, b := range batches {
				for _, name := range requiredAcceptanceParameters(b.Steps) {
					if _, bound := b.Bindings[name]; !bound && !slices.Contains(params, name) {
						params = append(params, name)
					}
				}
			}
		}
		p.Name = def.Name
		view.Revision = a.Revision
		view.Items = []TaskAcceptanceItem{{Acceptance: Acceptance{Included: true, Requirement: Requirement{ID: a.ID, Expected: "独立运行，不计入需求验收"}}, Name: def.Name, Parameters: params, Version: t.Version, Revision: t.DraftRevision}}
	default:
		return ErrInput
	}
	p.Effects = operationSummary(batches)
	// 独立试跑只提供展示引用，不创建验收规则或通过证据。
	for i := range view.Items {
		item := &view.Items[i]
		if item.Requirement.Kind == "" {
			item.Requirement.Kind = j.Kind
			item.Requirement.SessionID = j.SessionID
			item.Requirement.AssetID = input.AssetID
			item.Requirement.Coverage = CoverageUncovered
		}
		if item.Parameters == nil {
			item.Parameters = []string{}
		}
	}
	view.Token = policy.Digest([]any{j.ID, p.Expires, view, batches, p.Input, p.Scope, p.Linked, p.Frozen, p.Previous, project.Revision})
	p.Preview = view
	return nil
}

// confirmTool 对相同提案只受理一次，网络检查在锁外进行，写入前核对授权与所有依赖。
func (s *Service) confirmTool(ctx context.Context, j contextJob, token string, params map[string]string) (*ConversationRunProgress, error) {
	p := j.Proposal
	if p.Rejected || token == "" || token != p.Preview.Token {
		return nil, ErrConflict
	}
	// 重复提交只读同一报告，不因过期或再次探测而重放。
	prior := func() (*ConversationRunProgress, error) {
		run, e := s.Run(ctx, "REQ-"+p.Input.RequestID)
		if errors.Is(e, ErrMissing) {
			return nil, nil
		}
		if e != nil {
			return nil, e
		}
		if !p.Frozen && !maps.Equal(run.Start.Parameters, params) || p.Frozen && len(params) > 0 {
			return nil, ErrConflict
		}
		return summarizeConversationRun(run), nil
	}
	if v, e := prior(); e != nil || v != nil {
		return v, e
	}
	if s.AuthorizeTool == nil || !s.AuthorizeTool(ctx, p.Scope) || time.Now().After(p.Expires) {
		return nil, ErrConflict
	}
	needed := map[string]bool{}
	for _, item := range p.Preview.Items {
		if item.Included {
			for _, key := range item.Parameters {
				needed[key] = true
				if strings.TrimSpace(params[key]) == "" {
					return nil, ErrInput
				}
			}
		}
	}
	if len(needed) != len(params) {
		return nil, ErrInput
	}
	// 独立试跑同样核对登记版本。未登记版本的外部站点只做试跑，不出具任务验收证据。
	dep, err := s.verifyTaskDeployment(ctx, j.TaskID, p.Input, "")
	if j.TaskID == "" && p.Preview.Environment.Version != "" {
		env := p.Preview.Environment
		dep, err = readDeployment(ctx, env, env.Version)
	}
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if v, e := prior(); e != nil || v != nil {
		return v, e
	}
	var latest contextJob
	if s.repo.get(ctx, contextDoc, j.ID, &latest) != nil || latest.Proposal == nil || latest.Proposal.Rejected || latest.Proposal.Preview.Token != token || latest.Proposal.Scope.CallID != p.Scope.CallID || time.Now().After(p.Expires) || !s.AuthorizeTool(ctx, p.Scope) {
		return nil, ErrConflict
	}
	projects, task, err := s.ToolProjects(ctx, p.Scope)
	if err != nil || task.ID != p.Linked || !slices.ContainsFunc(projects, func(v Project) bool { return v.ID == p.Input.ProjectID }) {
		return nil, ErrConflict
	}
	if s.buildToolPreview(ctx, &j) != nil || token != p.Preview.Token {
		return nil, ErrConflict
	}
	var run Run
	if p.Frozen {
		old, e := s.Run(ctx, p.Previous)
		if e != nil {
			return nil, e
		}
		run, err = s.retryRequest(ctx, old, dep, nil, p.Input.RequestID)
	} else {
		p.Input.Parameters = params
		run, err = s.start(ctx, p.Input, Manual, p.Previous, "", nil, j.TaskID, dep)
	}
	if err != nil {
		return nil, err
	}
	return summarizeConversationRun(run), nil
}

// operationSummary 包括嵌套分支中的潜在写入与清理，不公开值、路径或请求体。
func operationSummary(batches []Batch) []string {
	var out []string
	var visit func([]Step)
	visit = func(steps []Step) {
		for _, step := range steps {
			if step.Phase == Cleanup || writesBrowser(step.Action) || step.Action == HTTPRequest || step.Action == ManualInput {
				label := "可能写入或交互"
				if step.Phase == Cleanup {
					label = "清理"
				} else if step.Action == ManualInput {
					label = "等待人工输入"
				}
				out = append(out, label+" · "+step.Name+" ("+string(step.Action)+")")
			}
			visit(step.Steps)
			visit(step.ElseSteps)
		}
	}
	for _, b := range batches {
		if b.Script != nil {
			out = append(out, "执行已登记脚本 · "+b.Name)
		}
		visit(b.Steps)
	}
	return out
}

// ReviseProposal 仅供同源会话卡片调用。刷新或缩小范围会替换令牌，拒绝和受理均不可逆。
// 例如 state, err := service.ReviseProposal(ctx, Bot, session, id, token, rules, false)。
func (s *Service) ReviseProposal(ctx context.Context, kind SourceKind, session, id, token string, rules []string, reject bool) (ProposalState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var j contextJob
	if err := s.repo.get(ctx, contextDoc, id, &j); err != nil {
		return "", err
	}
	p := j.Proposal
	if p == nil || kind != j.Kind || session != j.SessionID {
		return "", ErrMissing
	}
	if token == "" || token != p.Preview.Token || p.Rejected {
		return "", ErrConflict
	}
	if _, err := s.Run(ctx, "REQ-"+p.Input.RequestID); !errors.Is(err, ErrMissing) {
		return "", ErrConflict
	}
	if reject {
		p.Rejected = true
		return ProposalRejected, s.repo.save(ctx, contextDoc, j.ID, j)
	}
	if s.AuthorizeTool == nil || !s.AuthorizeTool(ctx, p.Scope) {
		return "", ErrConflict
	}
	projects, task, err := s.ToolProjects(ctx, p.Scope)
	if err != nil || task.ID != p.Linked || !slices.ContainsFunc(projects, func(v Project) bool { return v.ID == p.Input.ProjectID }) {
		return "", ErrConflict
	}
	if rules != nil {
		if len(rules) == 0 || len(rules) > 200 || p.Target.Kind != TaskTarget || p.Frozen {
			return "", ErrInput
		}
		for _, id := range rules {
			if !slices.ContainsFunc(p.Preview.Items, func(i TaskAcceptanceItem) bool { return i.Requirement.ID == id && i.Included }) {
				return "", ErrInput
			}
		}
		p.Target.RuleIDs = rules
	}
	p.Expires = time.Now().Add(15 * time.Minute)
	if err = s.buildToolPreview(ctx, &j); err != nil {
		return "", err
	}
	return ProposalWaiting, s.repo.save(ctx, contextDoc, j.ID, j)
}

// ToolFailure 汇总公开的根因分类与报告坐标。整轮故障的两个坐标均为 -1。
type ToolFailure struct {
	Category FailureCategory `json:"category"` // 复用工作台的故障分类。
	Batch    int             `json:"batch"`    // 报告批次序号。
	Index    int             `json:"index"`    // 批次内步骤。
}

// ToolFailures 复用报告归因，去掉诊断原文、请求体和实际输入。
// 例如 issues := testingworkbench.ToolFailures(run)。
func ToolFailures(run Run) []ToolFailure {
	out := []ToolFailure{}
	for _, point := range failurePoints(run) {
		out = append(out, ToolFailure{Category: point.category, Batch: point.batch, Index: point.index})
	}
	return out
}

// ToolVariables 返回用例输入输出的名字，不传输或记录参数值。
// 例如 variables := testingworkbench.ToolVariables(asset.Draft)。
func ToolVariables(def Definition) CaseVariables { return caseVariables(def) }
