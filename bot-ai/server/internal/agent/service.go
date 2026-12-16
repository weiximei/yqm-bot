package agent

import (
	"context"
	"errors"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/center"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/chatresources"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"github.com/google/uuid"
)

// Service 受理 Agent 会话与草稿，编排 ACP 执行、停止和落库结算。
type Service struct {
	// resources 由 Go 启动时绑定 MCP 与 Skill 设置。
	resources *chatresources.Service
	// testingCollector 在用户任务提交后登记验收规则，由 Server 启动时装配。
	testingCollector conversation.TestingCollector
	// terminalTestingCollector 仅接收归档首次提交的结构化终端输入。
	terminalTestingCollector conversation.TerminalTestingCollector
	// repository 是 Agent 数据的唯一读写入口。
	repository *Repository
	// profiles 为新会话解析已保存的命名连接。
	profiles *aiprofile.Service
	// runtime 由本机服务统一提供连接、权限与额度。
	runtime *aiprofile.Runtime
	// budget 由公共服务提供，管理轮次和项目目录占用。
	budget *conversation.Budget
	// active 只管理本 Agent Service 已受理的任务。
	active conversation.ActiveReplies
}

// NewService 组装 Agent 的数据访问、ACP 策略与并发配额。
//
//	service := agent.NewService(agent.NewRepository(db), adapters, budget)
func NewService(repository *Repository, models map[ai.Provider]ai.Model, budget *conversation.Budget, profiles ...*aiprofile.Service) *Service {
	var named *aiprofile.Service
	if len(profiles) != 0 {
		named = profiles[0]
	}
	return NewWithRuntime(repository, aiprofile.NewRuntime(named, models, budget))
}

// NewWithRuntime 使用公共 AI 服务，项目和会话操作仍由 Agent 维护。
//
//	service := agent.NewWithRuntime(repository, runtime)
func NewWithRuntime(repository *Repository, runtime *aiprofile.Runtime) *Service {
	return &Service{repository: repository, profiles: runtime.Profiles(), runtime: runtime, budget: runtime.Budget()}
}

// Providers 返回 Web 可用于项目标签选择的固定 ACP 品牌。
//
//	values, err := service.Providers(ctx)
func (service *Service) Providers(ctx context.Context) ([]Connection, error) {
	db := service.repository.db
	available, err := service.runtime.Available(ctx, db, ai.AccessConfigured)
	if err != nil {
		return nil, err
	}
	models := make(map[aiprofile.Selection]ai.Model, len(available))
	for _, item := range available {
		models[item.Selection] = item.Model
	}
	result := make([]Connection, 0, 4)
	for _, provider := range ai.Providers() {
		model := models[aiprofile.Selection{Provider: provider}]
		value := Connection{Provider: provider, Available: model != nil, LocalWorkspace: adapter.HasWorkspace(model)}
		if service.profiles != nil {
			_, launchErr := service.runtime.BuiltinTerminal(ctx, db, provider)
			value.TerminalAvailable = launchErr == nil
		}
		if value.Available {
			value.ManualApprovalSelectable = adapter.SupportsManualApproval(model)
			value.Preferences, _, err = service.runtime.BuiltinPreferences(ctx, db, provider, model.Mode())
			if err != nil {
				return nil, err
			}
			if value.Preferences.Model == "" {
				value.Preferences.Model = model.Name()
			}
		}
		result = append(result, value)
	}
	if service.profiles == nil {
		return result, nil
	}
	named, err := service.profiles.Load(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range named.Profiles {
		model := models[aiprofile.Selection{ID: item.ID, Provider: item.Provider}]
		_, pi := model.(adapter.PiModel)
		result = append(result, Connection{ID: item.ID, Name: item.Name, Preferred: named.DefaultID == item.ID,
			Provider: item.Provider, Available: model != nil, LocalWorkspace: adapter.HasWorkspace(model),
			TerminalAvailable:        item.Enabled && item.Mode == ai.ModeACP && (item.Provider != ai.ProviderExternal || pi),
			ManualApprovalSelectable: adapter.SupportsManualApproval(model),
			Preferences:              item.Preferences})
	}
	return result, nil
}

// Sessions 返回 ACP 聊天及原生终端的会话目录，按最近活动倒序排列。
//
//	sessions, err := service.Sessions(ctx)
func (service *Service) Sessions(ctx context.Context) ([]Session, error) {
	return service.projectSessions(ctx, "")
}

// Session 返回当前一个会话的真实目录投影，用于流结算和恢复。
//
//	item, err := service.Session(ctx, sessionID)
func (service *Service) Session(ctx context.Context, id string) (Session, error) {
	item, err := service.repository.session(ctx, id)
	if err == nil {
		service.projectTerminalActivity(&item)
	}
	return item, err
}

// Turns 返回最近 40 个完整或部分轮次，按发生顺序排列。
//
//	turns, err := service.Turns(ctx, sessionID)
func (service *Service) Turns(ctx context.Context, id string) ([]Turn, error) {
	page, err := service.TurnPage(ctx, id, "")
	return page.Items, err
}

// SearchHistory 按标题、已保存的整轮正文与已确认的追加内容查询历史。
func (service *Service) SearchHistory(ctx context.Context, query string) ([]Session, error) {
	if len(utf16.Encode([]rune(query))) > 100 {
		return nil, conversation.ErrInput
	}
	return service.projectSessions(ctx, strings.ToLower(strings.TrimSpace(query)))
}

// projectSessions 为目录及历史搜索补上终端活动，不读取或遍历历史正文。
func (service *Service) projectSessions(ctx context.Context, query string) ([]Session, error) {
	items, err := service.repository.sessions(ctx, query)
	if err != nil {
		return nil, err
	}
	for i := range items {
		service.projectTerminalActivity(&items[i])
	}
	return items, nil
}

// projectTerminalActivity 用存活进程的原生事件投影运行和待处理，旧 CLI 沿用待回复状态。
func (service *Service) projectTerminalActivity(item *Session) {
	if item.Kind != conversation.AgentSessionTerminal || service.profiles == nil {
		return
	}
	activity, active := service.profiles.Terminals().HistoryActivity(item.ID)
	if !active {
		return
	}
	switch activity {
	case terminal.ProgramWorking:
		item.Activity = ActivityRunning
		item.TerminalHasReply = !item.latestWaitingReply
	case terminal.ProgramPermission:
		item.Activity = ActivityWaitingPermission
	case terminal.ProgramQuestion:
		item.Activity = ActivityWaitingAnswer
	case terminal.ProgramBlocked:
		item.Activity = ActivityWaitingInput
	case terminal.ProgramUnknown:
		if item.latestWaitingReply {
			item.Activity = ActivityRunning
		}
	}
}

// terminalHistoryActive 查询归档所绑定的原生进程是否仍在运行。
func (service *Service) terminalHistoryActive(id string) bool {
	return service.profiles != nil && service.profiles.Terminals().HistoryActive(id)
}

// EarlierTurns 基于精确轮次游标读取更早的正文，游标必须属于当前会话。
func (service *Service) EarlierTurns(ctx context.Context, id, before string) ([]Turn, error) {
	if before == "" {
		return nil, conversation.ErrInput
	}
	page, err := service.TurnPage(ctx, id, before)
	return page.Items, err
}

// TurnPage 返回指定 Agent 会话的一页轮次及精确的更早位置，空游标读取最近一页。
//
//	page, err := service.TurnPage(ctx, sessionID, "")
func (service *Service) TurnPage(ctx context.Context, id, before string) (TurnPage, error) {
	if before != "" && !conversation.ValidID(before) && !validTerminalTurnID(before) {
		return TurnPage{}, conversation.ErrInput
	}
	page, err := service.repository.turnPage(ctx, id, before)
	if err != nil {
		return page, err
	}
	// 原生终端没有 ACP 租约。只有已收到中断事件或所属终端已经结束的待回复轮次才显示已中断。
	hasWaitingReply := slices.ContainsFunc(page.Items, func(turn Turn) bool {
		return turn.State == conversation.TurnWaitingReply
	})
	if !hasWaitingReply {
		return page, nil
	}
	if !service.terminalHistoryActive(id) {
		for i := range page.Items {
			if page.Items[i].State == conversation.TurnWaitingReply {
				page.Items[i].State = conversation.TurnInterrupted
			}
		}
	}
	return page, nil
}

// CreateSession 为指定 ACP 品牌建立独立项目标签，相同 ID 的重复请求核对后返回。
//
//	session, err := service.CreateSession(ctx, id, workspaceID, ai.ProviderClaude)
func (service *Service) CreateSession(ctx context.Context, id, workspaceID string, provider ai.Provider, connections ...string) (Session, error) {
	connectionID := ""
	if len(connections) > 0 {
		connectionID = connections[0]
	}
	return service.CreateSessionWithDraft(ctx, id, workspaceID, provider, connectionID, "")
}

// CreateSessionWithDraft 原子创建 Agent 标签和已确认的交接草稿。重试原 ID 只返回已存在的会话。
//
//	session, err := service.CreateSessionWithDraft(ctx, id, "", ai.ProviderClaude, connectionID, text)
func (service *Service) CreateSessionWithDraft(ctx context.Context, id, workspaceID string, provider ai.Provider, connectionID, draft string, attachments ...Upload) (Session, error) {
	var value Session
	if !conversation.ValidID(id) || (workspaceID != "" && !conversation.ValidID(workspaceID)) || !validDraft(draft) {
		return value, conversation.ErrInput
	}
	files, _, err := checkUploads(attachments)
	if err != nil {
		return value, err
	}
	err = service.repository.write(ctx, func(tx transaction) error {
		existing, err := tx.session(ctx, id)
		if err == nil {
			if existing.Kind != conversation.AgentSessionChat || existing.Provider != provider || existing.WorkspaceID != workspaceID || existing.ConnectionID != connectionID {
				return conversation.ErrDuplicate
			}
			value = existing
			return nil
		}
		if !errors.Is(err, conversation.ErrMissing) {
			return err
		}
		value = Session{ID: id, WorkspaceID: workspaceID, Provider: provider, ConnectionID: connectionID, Kind: conversation.AgentSessionChat, Title: newSessionTitle, Draft: draft, Revision: 1}
		model, _, err := service.sessionModel(ctx, tx, value)
		if err != nil {
			return err
		}
		if workspaceID != "" && !adapter.HasWorkspace(model) {
			return fmt.Errorf("%w: 此 CLI 连接当前仅支持临时目录", conversation.ErrInput)
		}
		if _, err := tx.directory(ctx, workspaceID); err != nil {
			return err
		}
		count, err := tx.sessionCount(ctx)
		if err != nil {
			return err
		}
		if count >= 100 {
			return fmt.Errorf("%w: Agent 工作台最多保留 100 个标签", conversation.ErrInput)
		}
		now := time.Now().UnixMilli()
		value.UpdatedAt, value.Activity = now, ActivityDraft
		if err := tx.insertSession(ctx, value, now); err != nil {
			return err
		}
		value.DraftAttachments, err = tx.insertAttachments(ctx, value.ID, nil, files, now)
		return err
	})
	return value, err
}

// SaveDraft 按保存版本写入本会话的独立草稿。
//
//	session, err := service.SaveDraft(ctx, session.ID, session.Revision, text)
func (service *Service) SaveDraft(ctx context.Context, id string, version int64, draft string) (Session, error) {
	var value Session
	if !validDraft(draft) || version < 1 {
		return value, conversation.ErrInput
	}
	err := service.repository.write(ctx, func(tx transaction) error {
		var err error
		value, err = tx.session(ctx, id)
		if err != nil {
			return err
		}
		if value.Kind != conversation.AgentSessionChat || value.Revision != version {
			return conversation.ErrSettingsConflict
		}
		if value.Draft == draft {
			return nil
		}
		value.Revision++
		value.Draft = draft
		value.UpdatedAt = time.Now().UnixMilli()
		return tx.updateDraft(ctx, value, value.UpdatedAt)
	})
	return value, err
}

// validDraft 统一检查新会话和更新草稿的已知文本边界。
func validDraft(text string) bool {
	return len(utf16.Encode([]rune(text))) <= 20_000 && !strings.ContainsRune(text, 0)
}

// agentRun 绑定单轮不可变连接、范围和先前文本。
type agentRun struct {
	// skill 在受理事务内登记本轮身份，排队取消也要独立结算。
	skill *center.Attempt
	// connectionRevision 为当轮实际连接修订。
	connectionRevision int64
	// session 是目标项目标签。
	session Session
	// model 是本次 ACP 快照。
	model ai.Model
	// native 是已确认的原生续接范围。
	native ai.NativeRun
	// directory 为空时使用私有临时目录。
	directory string
	// releaseTask 归还本轮独占的独立任务目录。
	releaseTask func()
	// releaseWorkspace 在本轮结算后解除该物理目录占用。
	releaseWorkspace func()
	// messages 是本轮有限上下文。
	messages []ai.Text
	// testingPrior 是原会话的用户输入和公开回复，不含内部工具事件。
	testingPrior []ai.Text
}

// sessionModel 按会话已保存的身份选择单连接策略或兼容旧配置。
func (service *Service) sessionModel(ctx context.Context, tx transaction, value Session) (ai.Model, int64, error) {
	resolved, err := service.runtime.Resolve(ctx, tx.sql, aiprofile.Selection{Provider: value.Provider, ID: value.ConnectionID}, ai.AccessConfigured)
	return resolved.Model, resolved.Revision, err
}

// acceptAgentTurn 在同一事务确认项目、历史和受理状态。
func (service *Service) acceptAgentTurn(ctx context.Context, id string, input Input, files []checkedFile, wantsImages bool) (agentRun, error) {
	var run agentRun
	err := service.repository.write(ctx, func(tx transaction) error {
		var err error
		run.session, err = tx.session(ctx, id)
		if err != nil {
			return err
		}
		if run.session.Kind != conversation.AgentSessionChat || run.session.Archived {
			return conversation.ErrSettingsConflict
		}
		var connectionRevision int64
		run.model, connectionRevision, err = service.sessionModel(ctx, tx, run.session)
		run.connectionRevision = connectionRevision
		if err != nil {
			return err
		}
		run.model, err = adapter.ExecutionModel(run.model, ai.AccessNative)
		if err != nil {
			return err
		}
		if input.Preferences != nil {
			if run.model.Mode() == ai.ModeHTTP {
				return fmt.Errorf("%w: %s", conversation.ErrInput, ai.ErrUnsupportedOption)
			}
			run.model, err = service.runtime.ApplyPreferences(run.model, *input.Preferences)
			if err != nil {
				return fmt.Errorf("%w: %s", conversation.ErrInput, err)
			}
		}
		if input.PermissionMode == PermissionModeManual {
			run.model, err = adapter.WithManualApproval(run.model)
			if err != nil {
				return fmt.Errorf("%w: %s", conversation.ErrInput, err)
			}
		}
		if input.Permission != nil {
			run.model = adapter.WithPermissionSelection(run.model, *input.Permission)
		}
		if _, canAttach := run.model.(ai.ImageModel); wantsImages && !canAttach {
			return fmt.Errorf("%w: %s", conversation.ErrInput, ai.ErrImageInput)
		}
		workspace, err := tx.workspace(ctx, run.session.WorkspaceID)
		if err != nil {
			return err
		}
		run.directory = workspace.Root
		now := time.Now()
		duplicate, busy, err := tx.turnStatus(ctx, id, input.ID, now.UnixMilli())
		if err != nil {
			return err
		}
		if duplicate {
			return conversation.ErrDuplicate
		}
		if busy {
			return conversation.ErrBusy
		}
		if err := tx.expireTurns(ctx, id, now.UnixMilli()); err != nil {
			return err
		}
		if _, ok := run.model.(ai.NativeModel); ok {
			run.native.Scope = ai.NativeScope("agent", id, run.session.Provider, run.session.ConnectionID, connectionRevision, run.model.Mode(), run.directory)
			if input.Preferences != nil {
				run.native.Scope = ai.NativeScope(run.native.Scope, *input.Preferences)
			}
			if run.model.Mode() == ai.ModeACP {
				// 更换权限策略时重新建会话，避免续接上一次策略下的工具状态。
				run.native.Scope = ai.NativeScope(run.native.Scope, input.PermissionMode, input.Permission)
			}
			if input.SkillSelection != nil {
				run.native.Scope = ai.NativeScope(run.native.Scope, input.SkillSelection.Items)
			}
			run.native.Resume, err = tx.previousNative(ctx, id, run.native.Scope)
			if err != nil {
				return err
			}
		}
		previous, err := tx.turns(ctx, id, 10)
		if err != nil {
			return err
		}
		budget := 96_000
		for i := len(previous) - 1; i >= 0; i-- {
			turn := previous[i]
			toolProblem := turn.Issue == TurnIssueToolProtocol
			if turn.State != conversation.TurnCompleted && !toolProblem {
				continue
			}
			budget -= len(turn.Request)
			if !toolProblem {
				budget -= len(turn.Reply)
			}
			if budget < 0 {
				break
			}
			// 本轮受理的用户指令仍可续接，工具协议失败前的半段回复不作为已交付结论传回。
			if !toolProblem {
				run.messages = append(run.messages, ai.Text{Role: ai.RoleAssistant, Body: turn.Reply})
				run.testingPrior = append(run.testingPrior, ai.Text{Role: ai.RoleAssistant, Body: turn.Reply})
			}
			for _, text := range slices.Backward(turn.NativeInputs) {
				budget -= len(text)
				if budget < 0 {
					break
				}
				run.messages = append(run.messages, ai.Text{Role: ai.RoleUser, Body: text})
			}
			run.messages = append(run.messages, ai.Text{Role: ai.RoleUser, Body: turn.Request})
			run.testingPrior = append(run.testingPrior, ai.Text{Role: ai.RoleUser, Body: turn.Request})
		}
		slices.Reverse(run.messages)
		slices.Reverse(run.testingPrior)
		run.messages = append(run.messages, ai.Text{Role: ai.RoleUser, Body: input.Text})
		deadline := now.Add(conversation.InteractiveTimeout(run.model.Mode()) + conversation.TurnSettlement).UnixMilli()
		run.releaseWorkspace, err = service.budget.ReserveWorkspaces(conversation.WorkspaceAgent,
			conversation.WorkspaceTarget{Directory: workspace.Root, WorkspaceID: workspace.ID})
		if err != nil {
			return err
		}
		var taskID string
		if workspace.Worktree != nil {
			taskID = workspace.ID
		}
		run.releaseTask, err = service.budget.TryTaskWorkspace(taskID)
		if err != nil {
			return err
		}
		if err := tx.insertTurn(ctx, run.session, input, run.model.Name(), run.directory, now.UnixMilli(), deadline); err != nil {
			return err
		}
		if input.SkillSelection != nil {
			connection := run.session.ConnectionID
			if connection == "" {
				connection = string(run.session.Provider)
			}
			run.skill = service.resources.Center.AttemptFor(input.ID, contract.Target{Owner: id, Agent: true, Conversation: id, Workspace: run.session.WorkspaceID, Connection: connection}, input.SkillSelection)
			if run.skill == nil {
				return conversation.ErrInput
			}
			run.skill.TextOnly = run.model.Mode() != ai.ModeACP
			if err := tx.registerSkill(ctx, run.skill); err != nil {
				return fmt.Errorf("%w: 技能版本、范围或文件权限已变化，请重新选择", conversation.ErrInput)
			}
		}
		if input.MCPSelection != nil {
			if run.model.Mode() != ai.ModeACP {
				return conversation.ErrInput
			}
			connection := run.session.ConnectionID
			if connection == "" {
				connection = string(run.session.Provider)
			}
			if err := tx.registerMCP(ctx, input.ID, contract.Target{Owner: id, Agent: true, Conversation: id, Workspace: run.session.WorkspaceID, Connection: connection}, input.MCPSelection); err != nil {
				return err
			}
		}
		if _, err := tx.insertAttachments(ctx, run.session.ID, &input.ID, files, now.UnixMilli()); err != nil {
			return err
		}
		if input.ClearDraftRevision > 0 && run.session.Revision == input.ClearDraftRevision {
			if err := tx.clearDraftAttachments(ctx, run.session.ID); err != nil {
				return err
			}
			run.session.Draft = ""
			run.session.Revision++
			if err := tx.updateDraft(ctx, run.session, now.UnixMilli()); err != nil {
				return err
			}
		}
		if len(previous) == 0 && run.session.Title == newSessionTitle {
			run.session.Title = sessionTitle(input.Text, run.directory)
			return tx.updateTitle(ctx, id, run.session.Title)
		}
		return nil
	})
	if err != nil && run.releaseTask != nil {
		run.releaseTask()
	}
	if err != nil && run.releaseWorkspace != nil {
		run.releaseWorkspace()
	}
	return run, err
}

// Send 通过 ACP 发送文本，写入独立消息和模型用量，停止后保留部分正文。
//
//	err := service.Send(ctx, session.ID, input, sendEvent)
func (service *Service) Send(ctx context.Context, id string, input Input, emit func(conversation.TurnEvent) error) error {
	turnID, err := uuid.Parse(input.ID)
	if err != nil || turnID.String() != input.ID || turnID.Version() != 4 ||
		input.ClearDraftRevision < 0 || !validDraft(input.Text) {
		return conversation.ErrInput
	}
	switch input.PermissionMode {
	case "", PermissionModeToolDefault, PermissionModeManual:
	default:
		return conversation.ErrInput
	}
	if input.Permission != nil && (!input.Permission.Valid() || input.PermissionMode == PermissionModeManual) {
		return conversation.ErrInput
	}
	if value := input.Preferences; value != nil && (len(value.Model) > 160 ||
		strings.TrimSpace(value.Model) != value.Model || strings.ContainsFunc(value.Model, unicode.IsControl) ||
		!ai.ValidEffort(value.Effort)) {
		return conversation.ErrInput
	}
	files, images, err := checkUploads(input.Attachments)
	if err != nil {
		return err
	}
	sourceText := strings.TrimSpace(input.Text)
	if !input.Dispatched && (input.SkillSelection != nil || contract.Qualified(sourceText)) {
		if service.resources == nil || service.resources.Center == nil {
			return conversation.ErrInput
		}
		input.SkillSelection, err = service.resources.Center.Resolve(ctx, contract.Target{Owner: id, Agent: true}, sourceText, input.SkillSelection)
		if err != nil {
			return fmt.Errorf("%w: Skill 或目标已变化，请重新选择", conversation.ErrInput)
		}
	}
	if !input.Dispatched {
		input.MCPSelection, err = service.resources.Select(ctx, contract.Target{Owner: id, Agent: true}, nil, sourceText, input.MCPSelection, input.SkillSelection)
		if err != nil {
			return fmt.Errorf("%w: MCP 权限或依赖变化，请重选工具", conversation.ErrInput)
		}
	}
	parts := []string{sourceText}
	for _, file := range files {
		if file.metadata.MediaType == "text/plain" {
			parts = append(parts, "附件 "+file.metadata.Name+"\n"+string(file.data))
		}
	}
	input.Text = strings.TrimSpace(strings.Join(parts, "\n\n"))
	if input.Text == "" && len(images) > 0 {
		input.Text = "请查看附带的图片。"
	}
	if input.Text == "" || !validDraft(input.Text) {
		return fmt.Errorf("%w: 任务正文与文本附件合计须在 20,000 字符以内", conversation.ErrInput)
	}
	releaseSlot, available := service.budget.AcquireTurn(ctx)
	if !available {
		return conversation.ErrBusy
	}
	defer releaseSlot()
	run, err := service.acceptAgentTurn(ctx, id, input, files, len(images) > 0)
	if err != nil {
		return err
	}
	defer run.releaseTask()
	defer run.skill.Finish(ctx, false)
	defer run.releaseWorkspace()
	var localReply string
	if service.testingCollector != nil && !input.SkillSelection.SelectedBuiltin() {
		localReply = service.testingCollector(ctx, id, input.ID, sourceText, run.testingPrior)
	}
	executionCtx, stop := context.WithTimeout(ctx, conversation.InteractiveTimeout(run.model.Mode()))
	defer stop()
	// ACP 的授权回调和正文可能并发，同一把锁保护正文、动作偏移和响应顺序。
	var events sync.Mutex
	var sealed bool
	var body strings.Builder
	var trace conversation.ExecutionTrace
	lastCheckpoint, lastBytes := time.Now(), 0
	var emitter func(ai.NativeEvent) error
	_, native := run.model.(ai.NativeModel)
	isolate := input.Dispatched && input.MCPSelection != nil
	_, consent := run.model.(ai.ConsentModel)
	if native || consent {
		emitter = func(event ai.NativeEvent) error {
			events.Lock()
			defer events.Unlock()
			if sealed || isolate && (event.Execution != nil || event.Kind == ai.NativePlan || event.Kind == ai.NativeNotice) {
				return nil
			}
			event, recorded := trace.Position(event)
			if recorded {
				save, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), conversation.TurnSettlement)
				defer cancelSave()
				if err := service.repository.recordExecution(save, input.ID, body.String(), trace.Records()); err != nil {
					return err
				}
				lastCheckpoint, lastBytes = time.Now(), body.Len()
			}
			return emit(conversation.TurnEvent{Kind: conversation.ChatNative, ReplyID: input.ID, Native: &event})
		}
	}
	replyCtx, release, control := service.active.TrackNative(executionCtx, id, input.ID, emitter)
	run.native.Control = control
	defer release()
	modelCtx, usage := ai.CaptureUsage(replyCtx)
	state := conversation.TurnCompleted
	var nativeID string
	delivery := emit(conversation.TurnEvent{Kind: conversation.ChatStarted, Connection: conversation.FeedbackStart{Provider: run.session.Provider, ConnectionID: run.session.ConnectionID, Revision: run.connectionRevision}, ConversationID: id, ConversationTitle: run.session.Title, UserText: input.Text, Speaker: &conversation.ReplySpeaker{ID: id, Name: string(run.session.Provider), Avatar: conversation.AvatarResearch}})
	if delivery == nil {
		delta := func(piece string) error {
			events.Lock()
			defer events.Unlock()
			if sealed {
				return context.Canceled
			}
			if len(piece)+body.Len() > conversation.MaxReplyBytes {
				return ai.ErrUpstream
			}
			body.WriteString(piece)
			if emitter != nil {
				trace.AppendText(piece)
			}
			if time.Since(lastCheckpoint) > 750*time.Millisecond || body.Len()-lastBytes > 8192 {
				if err := service.repository.checkpoint(replyCtx, input.ID, body.String(), time.Now().UnixMilli()); err != nil {
					return err
				}
				lastCheckpoint, lastBytes = time.Now(), body.Len()
			}
			delivery = emit(conversation.TurnEvent{Kind: conversation.ChatDelta, Text: piece})
			return delivery
		}
		if localReply != "" {
			// 工作台直接回复时延续已有原生会话身份，下一条普通消息仍可续接。
			nativeID = run.native.Resume
			err = delta(localReply)
		} else {
			connection := run.session.ConnectionID
			if connection == "" {
				connection = string(run.session.Provider)
			}
			attempt := run.skill
			scope := chatresources.Scope{Dispatched: input.Dispatched, Turn: input.ID, Target: contract.Target{Owner: id, Agent: true, Conversation: id, Connection: connection, Workspace: run.session.WorkspaceID}, Selection: input.MCPSelection, Shortcut: !input.Dispatched && strings.HasPrefix(sourceText, chatresources.MCPPrefix)}
			mcpCtx, releaseMCP := context.WithCancel(modelCtx)
			defer releaseMCP()
			run.messages, err = service.resources.Prepare(mcpCtx, &run.native, run.messages, scope, run.model.Mode() == ai.ModeACP, attempt, input.Dispatched)
			if err == nil && service.resources != nil {
				target := memory.Target{Agent: true, Directory: run.directory, Session: id, Workspace: run.session.WorkspaceID, Turn: input.ID, Connection: connection, Revision: run.connectionRevision, Disabled: input.Dispatched}
				modelCtx, run.messages = service.resources.Memory.Prepare(modelCtx, target, &run.native, run.messages)
			}
			run.model = adapter.WithChatMCP(run.model, run.native.MCP)
			nativeModel, native := run.model.(ai.NativeModel)
			if err != nil {
				// 保留资源校验结果并沿用本轮失败结算。
			} else if native && run.model.Mode() == ai.ModeACP {
				run.native.Directory, run.native.VerifiedDirectory, run.native.Images = run.directory, run.directory, images
				nativeID, err = service.resources.Stream(modelCtx, nativeModel, run.messages, run.native, scope, isolate, delta, releaseMCP)
			} else if imageModel, ok := run.model.(ai.ImageModel); len(images) > 0 && ok {
				err = imageModel.StreamWithImages(modelCtx, run.directory, run.directory, run.messages, images, control, delta)
			} else if native {
				nativeID, err = nativeModel.StreamNative(modelCtx, run.messages, run.native, delta)
			} else if interactive, ok := run.model.(ai.ConsentModel); ok {
				err = interactive.StreamWithConsent(modelCtx, run.directory, run.directory, run.messages, control, delta)
			} else if workspace, ok := run.model.(ai.WorkspaceModel); ok && run.directory != "" {
				err = workspace.StreamInWorkspace(modelCtx, run.directory, run.directory, run.messages, delta)
			} else {
				err = run.model.Stream(modelCtx, run.messages, delta)
			}

		}
	}
	events.Lock()
	sealed = true
	events.Unlock()
	run.skill.Finish(replyCtx, err == nil || body.Len() > 0)
	if err != nil || strings.TrimSpace(body.String()) == "" {
		state = conversation.TurnFailed
	}
	if delivery != nil || replyCtx.Err() != nil {
		state = conversation.TurnInterrupted
	}
	finalCtx, settle := context.WithTimeout(context.WithoutCancel(ctx), conversation.TurnSettlement)
	defer settle()
	if state != conversation.TurnCompleted || !ai.ValidNativeID(nativeID) {
		nativeID = ""
	}
	var turnIssue TurnIssue
	switch {
	case errors.Is(err, ai.ErrToolProtocol):
		turnIssue = TurnIssueToolProtocol
	case errors.Is(err, adapter.ErrManualApprovalUnconfirmed) && state == conversation.TurnFailed:
		turnIssue = TurnIssueManualApproval
	case errors.Is(err, ai.ErrPermissionUnconfirmed) && state == conversation.TurnFailed:
		turnIssue = TurnIssuePermissionUnconfirmed
	}
	if err := service.repository.finish(finalCtx, input.ID, body.String(), state, turnIssue, *usage, time.Now().UnixMilli(), nativeID, run.native.Scope, control.Confirmed()); err != nil {
		return err
	}
	if delivery != nil {
		return delivery
	}
	var issue error
	switch {
	case errors.Is(err, ai.ErrNativeResume):
		issue = ai.ErrNativeResume
	case errors.Is(err, ai.ErrAuthenticationRequired):
		issue = ai.ErrAuthenticationRequired
	case errors.Is(err, chatresources.ErrSelection), errors.Is(err, ai.ErrChatMCPUnsupported), errors.Is(err, ai.ErrChatSkillFiles):
		issue = err
	}
	if issue != nil {
		event := ai.NativeEvent{Kind: ai.NativeIssue, Text: issue.Error()}
		if err := emit(conversation.TurnEvent{Kind: conversation.ChatNative, ReplyID: input.ID, Native: &event}); err != nil {
			return err
		}
	}
	return emit(conversation.TurnEvent{Kind: conversation.ChatFinished, State: state})
}

// Stop 请求停止已受理的 Agent 轮次，模型确认或取消后的状态沿原流返回。
//
//	err := service.Stop(turnID)
func (service *Service) Stop(turnID string) error {
	return service.active.StopByReply(turnID)
}

// Control 将原生卡片的用户动作限定在该 Agent 会话本轮运行。
func (service *Service) Control(ctx context.Context, id, turnID string, input conversation.NativeInput) error {
	return service.active.Control(ctx, id, turnID, input)
}

// Archive 切换会话归档状态，运行租约有效时由用户先结算当前任务。
//
//	archived, err := service.Archive(ctx, sessionID, true)
func (service *Service) Archive(ctx context.Context, id string, archived bool) (Session, error) {
	var value Session
	err := service.repository.write(ctx, func(tx transaction) error {
		var err error
		value, err = tx.session(ctx, id)
		if err != nil || value.Archived == archived {
			return err
		}
		if value.Activity == ActivityRunning {
			return conversation.ErrBusy
		}
		var at int64
		if archived {
			at = time.Now().UnixMilli()
		}
		if err := tx.setArchived(ctx, id, at); err != nil {
			return err
		}
		value, err = tx.session(ctx, id)
		return err
	})
	return value, err
}

// AcceptResult 保存用户对指定完成结果的确认，可安全重复提交。
//
//	err := service.AcceptResult(ctx, sessionID, turnID)
func (service *Service) AcceptResult(ctx context.Context, id, turn string) error {
	return service.repository.write(ctx, func(tx transaction) error {
		if _, err := tx.session(ctx, id); err != nil {
			return err
		}
		return tx.acceptResult(ctx, id, turn)
	})
}

// DeleteSession 将会话标记为已删除，运行中先要求用户结算，重试可重复确认。
func (service *Service) DeleteSession(ctx context.Context, id string) error {
	return service.repository.write(ctx, func(tx transaction) error {
		value, err := tx.session(ctx, id)
		if errors.Is(err, conversation.ErrMissing) {
			return nil
		}
		if err != nil {
			return err
		}
		if value.Activity == ActivityRunning {
			return conversation.ErrBusy
		}
		return tx.deleteSession(ctx, id)
	})
}

// SetTestingCollector 在接收请求前配置已保存用户消息的规则采集与运行提案入口。
func (service *Service) SetTestingCollector(collect conversation.TestingCollector) {
	service.testingCollector = collect
}

// SetChatResources 由 Go 启动时装配聊天可用的设置资源。
func (service *Service) SetChatResources(resources *chatresources.Service) {
	service.resources = resources
}

// SetTerminalTestingCollector 在启动阶段绑定结构化终端的已提交消息来源。
func (service *Service) SetTerminalTestingCollector(collect conversation.TerminalTestingCollector) {
	service.terminalTestingCollector = collect
}
