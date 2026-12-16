package testingworkbench

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/builtin"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// ErrMissing 表示请求的测试资源不存在。
var ErrMissing = errors.New("未找到测试资源")

// ErrInput 表示项目配置、运行引用或请求字段无效。
var ErrInput = errors.New("测试配置无效")

// ErrConflict 表示编辑版本过期，或运行额度已经用完。
var ErrConflict = errors.New("测试状态已变化，请刷新后重试")

// identifier 匹配参数名及输出白名单。
var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)

// ModelResolver 选择已登记的模型，不接受由浏览器传入的命令或文件权限。
type ModelResolver func(context.Context, string) (ai.Model, error)

// Service 管理测试领域的校验和运行状态。所有写入先经串行化，再提交到 Repository。
type Service struct {
	handoffs handoffRegistry // 主 Bot 交接独立串行，等待模型不占测试锁。
	// AuthorizeTool 在启动时注入运行确认所需的实时权限核验，未装配时拒绝。
	AuthorizeTool       func(context.Context, builtin.Scope) bool
	repo                *Repository
	files               ProjectFiles   // 项目源文件及归档存储，独立于执行器。
	runners             *RunnerFactory // 执行、证据与浏览器能力共用的策略实例。
	resolver            ModelResolver
	lifetime            context.Context
	stop                context.CancelFunc
	mu                  sync.Mutex
	active              map[string]context.CancelFunc
	live                map[string]*liveSession // 按运行 ID 隔离的即时状态，持有 mu 时读写。
	work                chan Run
	workAvailable       chan struct{}         // 浏览器取走队列项后唤醒等待派发的自动复测。
	locatorRepairWork   chan locatorRepairJob // 已终态且带有限定位诊断的运行。
	workers             sync.WaitGroup
	coverageWake        chan struct{}
	contextWake         chan struct{}        // 对话入队后的合并唤醒信号。
	materialWake        chan struct{}        // 导入或重试后唤醒资料处理。
	requirementChatWake chan struct{}        // 已持久化的独立需求分段或澄清回复。
	workspaceReadSlots  chan struct{}        // 资料导入和源码参考共用的工作空间读取额度。
	modelBudget         *conversation.Budget // 与对话、Skill 和工具维护共用。
	checkSlots          chan struct{}
	recoveringBrowser   bool                         // 当前是否有报告在维护，持有 mu 时读写。
	browserEnvironment  *browserEnvironmentJob       // 环境检测最近的 Chromium 任务，持有 mu 时读写。
	recordings          map[string]*recordingSession // 录制仅驻本机内存，持有 mu 时访问。
	drafting            map[string]struct{}          // 各项目未结算的人工起草，持有 mu 时读写。
	draftJobs           draftJobRegistry             // 人工生成的短期进度，独立于资产写入锁。
}

// New 使用独立的项目文件存储与执行器工厂，接续旧记录并启动运行队列和自动触发轮询。
// 依赖未装配时返回 ErrInput。Server 关闭数据库前须调用 Close。
//
//	service, err := testingworkbench.New(ctx, testingworkbench.NewRepository(db), files, factory, resolver, runtime.Budget())
func New(ctx context.Context, repo *Repository, files ProjectFiles, runners *RunnerFactory, resolver ModelResolver, budgets ...*conversation.Budget) (*Service, error) {
	if files == nil || runners == nil || runners.defaultKind == "" {
		return nil, invalid("请配置测试项目文件存储和执行器工厂")
	}
	budget := conversation.NewBudget()
	if len(budgets) != 0 {
		budget = budgets[0]
	}
	lifetime, stop := context.WithCancel(ctx)
	s := &Service{repo: repo, files: files, runners: runners, resolver: resolver, lifetime: lifetime, stop: stop, active: make(map[string]context.CancelFunc), live: make(map[string]*liveSession), work: make(chan Run, 12), workAvailable: make(chan struct{}, 1),
		coverageWake: make(chan struct{}, 1), contextWake: make(chan struct{}, 1), materialWake: make(chan struct{}, 1), workspaceReadSlots: make(chan struct{}, 2), modelBudget: budget, checkSlots: make(chan struct{}, 1), locatorRepairWork: make(chan locatorRepairJob, 4), recordings: make(map[string]*recordingSession), drafting: make(map[string]struct{})}
	s.requirementChatWake = make(chan struct{}, 1)
	if err := s.restoreWorkspaceProjects(ctx); err != nil {
		stop()
		return nil, fmt.Errorf("补建历史工作空间的测试项目: %w", err)
	}
	journals, err := list[sourceJournal](ctx, repo, journalDoc, -1)
	if err != nil {
		stop()
		return nil, err
	}
	for _, j := range journals {
		if len(j.Files) > 0 {
			if err := s.restoreSources(ctx, j); err != nil && !errors.Is(err, ErrConflict) {
				stop()
				return nil, err
			}
		}
	}
	runs, err := list[Run](ctx, repo, runDoc, -1)
	if err != nil {
		stop()
		return nil, err
	}
	for _, run := range runs {
		changed := false
		if !terminal(run.Status) {
			now := time.Now().UTC()
			run.Status, run.Finished, run.Error = Interrupted, &now, "本机服务重新启动，未继续旧运行"
			changed = true
		}
		if run.LocatorRepair != nil && run.LocatorRepair.State == LocatorRepairPending {
			run.LocatorRepair.State = LocatorRepairUnresolved
			changed = true
		}
		if run.Recovery != nil && recoveryActive(run.Recovery.Phase) {
			run.Recovery.Phase, run.Recovery.Failure = BrowserRecoveryFailed, &BrowserFailure{Issue: BrowserIssueDriver, Message: "本机服务重启，浏览器维护已中断，请重新检测"}
			changed = true
		}
		if changed {
			if err := repo.save(ctx, runDoc, run.ID, run); err != nil {
				stop()
				return nil, err
			}
			s.archiveRun(run)
		}
	}
	s.workers.Go(s.workLoop)
	s.workers.Go(s.locatorRepairLoop)
	s.workers.Go(s.scheduleLoop)
	s.workers.Go(s.coverageLoop)
	s.workers.Go(s.contextLoop)
	s.workers.Go(s.materialLoop)
	s.workers.Go(s.requirementChatLoop)
	return s, nil
}

// Close 停止接受新工作，等待当前浏览器回收后返回。
func (s *Service) Close() {
	s.mu.Lock()
	s.stop()
	s.mu.Unlock()
	s.workers.Wait()
}

// Snapshot 返回各独立区域的最近数据。详细旧运行仍可通过运行 ID 获取。
func (s *Service) Snapshot(ctx context.Context) (v Snapshot, err error) {
	if v.Projects, err = list[Project](ctx, s.repo, projectDoc, 500); err != nil {
		return
	}
	if v.Assets, err = list[Asset](ctx, s.repo, assetDoc, 500); err != nil {
		return
	}
	// 源文仅由单条资产读取接口返回，避免放大工作台轮询。
	for i := range v.Assets {
		v.Assets[i].YAMLSource = ""
		v.Assets[i].DraftGaps = caseAssetGaps(v.Assets[i])
	}
	if v.Runs, err = list[Run](ctx, s.repo, runDoc, 100); err != nil {
		return
	}
	if v.Rules, err = list[Rule](ctx, s.repo, ruleDoc, 250); err != nil {
		return
	}
	if v.Tasks, err = list[DevelopmentTask](ctx, s.repo, taskDoc, 250); err != nil {
		return
	}
	v.AutoCollect, err = s.AutoCollect(ctx)
	s.mu.Lock()
	for project := range s.drafting {
		v.DraftingProjects = append(v.DraftingProjects, project)
	}
	s.mu.Unlock()
	slices.Sort(v.DraftingProjects)
	return
}

// SaveProject 校验测试地址和归属，避免旧编辑覆盖现行配置。
func (s *Service) SaveProject(ctx context.Context, p Project) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.Name = strings.TrimSpace(p.Name)
	if p.Environments == nil {
		p.Environments = []Environment{}
	}
	if p.Name == "" || len(p.Name) > 240 || len(p.Environments) > 24 {
		return p, invalid("项目名称或环境数量无效")
	}
	if p.Kind != "" && p.Kind != ProjectManaged && p.Kind != ProjectExternal {
		return p, invalid("未知 Web 项目接入方式")
	}
	var old Project
	if p.ID != "" {
		if err := s.repo.get(ctx, projectDoc, p.ID, &old); err != nil {
			return p, err
		}
		if old.Revision != p.Revision {
			return p, ErrConflict
		}
		p.Directory = old.Directory
	} else {
		p.ID, p.Revision, p.Directory = newID(), 0, ""
	}
	switch {
	case p.WorkspaceID == nil:
		p.WorkspaceID = old.WorkspaceID
	case *p.WorkspaceID == "":
		p.WorkspaceID = nil
	case old.WorkspaceID == nil || *p.WorkspaceID != *old.WorkspaceID:
		if _, err := s.registeredWorkspace(ctx, *p.WorkspaceID); err != nil {
			return p, err
		}
	}
	seen := make(map[string]bool)
	for i := range p.Environments {
		e := &p.Environments[i]
		e.Name = strings.TrimSpace(e.Name)
		e.URL = strings.TrimSpace(e.URL)
		e.VersionPath = strings.TrimSpace(e.VersionPath)
		if p.Kind == ProjectExternal {
			if e.Login == "" {
				e.Login = LoginNone
			}
			if e.Viewport == "" {
				e.Viewport = Desktop
			}
		}
		if e.Name == "" || len(e.Name) > 240 {
			return p, invalid("请填写环境名称")
		}
		if err := checkAddress(e.URL); err != nil {
			return p, err
		}
		if e.Login != "" && e.Login != LoginNone && e.Login != LoginManual && e.Login != LoginReference {
			return p, invalid("未知的浏览器登录方式")
		}
		if e.Viewport != "" && e.Viewport != Desktop && e.Viewport != Mobile {
			return p, invalid("未知的默认浏览器视口")
		}
		if e.Login == LoginReference && e.CredentialRef == "" {
			return p, invalid("请选择同源测试账号引用")
		}
		if e.VersionPath != "" && !validVersionPath(e.VersionPath) {
			return p, invalid("部署版本接口必须是同源路径，例如 /version")
		}
		if e.ID == "" {
			e.ID = newID()
		}
		if seen[e.ID] || len(e.ID) > 100 {
			return p, invalid("环境标识不唯一或无效")
		}
		seen[e.ID] = true
		if e.CredentialRef != "" && !identifier.MatchString(e.CredentialRef) {
			return p, invalid("测试凭据引用须为有效别名")
		}
	}
	if err := s.repo.allocateProjectDirectory(ctx, &p); err != nil {
		return p, err
	}
	p.Revision++
	if err := s.repo.save(ctx, projectDoc, p.ID, p); err != nil {
		return p, err
	}
	s.archiveProject(p)
	return p, nil
}

// assetSaveMode 区分试跑草稿、日常保存与旧客户端的历史版本登记。
type assetSaveMode string

const (
	// saveDraft 只更新可编辑草稿。
	saveDraft assetSaveMode = "draft"
	// saveAIDraft 只更新草稿，并按结构核对生成结果的缺项。
	saveAIDraft assetSaveMode = "ai_draft"
	// saveCurrent 更新草稿及下次运行使用的定义。
	saveCurrent assetSaveMode = "current"
	// publishVersion 登记不可变历史版本。
	publishVersion assetSaveMode = "publish"
)

// currentDefinitionVersion 是内部计划解析标记，HTTP 通过 Start.Current 表达。
const currentDefinitionVersion = -1

// SaveAsset 保存草稿或兼容旧客户端登记历史版本。
func (s *Service) SaveAsset(ctx context.Context, projectID string, update Asset, publish bool) (Asset, error) {
	if publish {
		return s.saveAsset(ctx, projectID, update, publishVersion)
	}
	return s.saveAsset(ctx, projectID, update, saveDraft)
}

// SaveCurrentAsset 校验完整定义并立即用于之后的运行，保留曾发布的版本。
func (s *Service) SaveCurrentAsset(ctx context.Context, projectID string, update Asset) (Asset, error) {
	return s.saveAsset(ctx, projectID, update, saveCurrent)
}

// ProjectAsset 按项目归属读取一项已保存资产，YAML 原文继续走专用入口。
func (s *Service) ProjectAsset(ctx context.Context, projectID, assetID string) (Asset, error) {
	var item Asset
	if err := s.repo.get(ctx, assetDoc, assetID, &item); err != nil {
		return Asset{}, err
	}
	if item.ProjectID != projectID {
		return Asset{}, ErrMissing
	}
	item.YAMLSource = ""
	item.DraftGaps = caseAssetGaps(item)
	return item, nil
}

// saveAsset 以乐观修订号提交编辑，客户端不能覆盖当前或历史快照。
func (s *Service) saveAsset(ctx context.Context, projectID string, update Asset, mode assetSaveMode) (Asset, error) {
	return s.saveAssetSource(ctx, projectID, update, mode, nil)
}

// saveAssetSource 保留已有客户端的保存语义，并在同一写入边界处理用例或编排原文。
func (s *Service) saveAssetSource(ctx context.Context, projectID string, update Asset, mode assetSaveMode, source *AssetYAMLEdit) (Asset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var project Project
	if err := s.repo.get(ctx, projectDoc, projectID, &project); err != nil {
		return Asset{}, err
	}
	a := Asset{ID: newID(), ProjectID: projectID, Kind: update.Kind, Versions: make([]Version, 0)}
	if update.ID != "" {
		if err := s.repo.get(ctx, assetDoc, update.ID, &a); err != nil {
			return a, err
		}
		if a.ProjectID != projectID || a.Kind != update.Kind {
			return Asset{}, ErrMissing
		}
		if a.Revision != update.Revision {
			return a, ErrConflict
		}
	}
	previous := a
	if previous.Draft.SourceID != "" && previous.Draft.SourceID != update.Draft.SourceID {
		return a, invalid("已保存的 V2 身份不能更改或降级")
	}
	if id := update.Draft.SourceID; id != "" && previous.Draft.SourceID == "" {
		assets, err := s.repo.projectAssets(ctx, projectID)
		if err != nil {
			return a, err
		}
		for _, other := range assets {
			if other.ID != a.ID && (other.Draft.SourceID == id || other.ID == id) {
				return a, invalid("项目已有相同的定义身份：" + id)
			}
		}
	}
	update.Draft.Name = strings.TrimSpace(update.Draft.Name)
	publishing := mode == saveCurrent || mode == publishVersion
	if err := validateDraft(a.Kind, update.Draft, publishing); err != nil {
		return a, err
	}
	if a.Kind == Playwright {
		if err := s.validateScript(*update.Draft.Script); err != nil {
			return a, err
		}
	}
	a.Draft = normalizeDefinition(update.Draft)
	if mode == saveAIDraft {
		for _, source := range a.Draft.DataSources {
			if source.Kind != DraftDataCase || source.Step == 0 || slices.Contains(previous.Draft.DataSources, source) {
				continue
			}
			var candidate Asset
			if err := s.repo.get(ctx, assetDoc, source.AssetID, &candidate); err != nil {
				return a, err
			}
			if candidate.ProjectID != projectID || candidate.Revision != source.Revision {
				return a, fmt.Errorf("%w: 准备用例已更新，请重新生成", ErrConflict)
			}
		}
	} else {
		a.Draft.DataSources = retainDraftData(previous.Draft, a.Draft)
	}
	if a.Kind == Case && (mode == saveAIDraft || len(previous.DraftGaps) > 0) {
		requireExpected := update.ID == "" || slices.ContainsFunc(previous.DraftGaps, func(gap CaseDraftGap) bool {
			return gap.Field == CaseDraftExpected || gap.Field == CaseDraftSteps
		})
		a.DraftGaps = caseDraftGaps(a.Draft, requireExpected)
		if publishing && len(a.DraftGaps) > 0 {
			return a, invalid("请补齐用例草稿中的缺项后再保存为当前定义")
		}
	}
	a.YAMLSource = ""
	a.Revision++
	planVersion := 0
	if mode == saveCurrent {
		a.Draft.Members = slices.Clone(a.Draft.Members)
		for i := range a.Draft.Members {
			a.Draft.Members[i].Version = 0
		}
		a.Current = &CurrentDefinition{Revision: a.Revision, Definition: a.Draft}
		planVersion = currentDefinitionVersion
	}
	if publishing {
		if a.Kind == Flow {
			inspection, err := s.inspectFlow(ctx, projectID, a.Draft.Members)
			if err != nil {
				return a, err
			}
			for index, member := range inspection.Members {
				for _, issue := range member.Issues {
					if issue.Kind != FlowRunInput {
						return a, invalid(fmt.Sprintf("第 %d 个环节：%s", index+1, issue.Message))
					}
				}
			}
		}
		if _, err := s.plan(ctx, a, planVersion); err != nil {
			return a, err
		}
	}
	if mode == publishVersion {
		for _, member := range a.Draft.Members {
			if member.Version == 0 {
				return a, invalid("历史版本的成员需要固定版本")
			}
		}
		if len(a.Versions) >= 100 {
			return a, invalid("此资产已达到版本上限")
		}
		a.Versions = append(a.Versions, Version{Number: len(a.Versions) + 1, Created: time.Now().UTC(), Definition: a.Draft})
	}
	if err := s.ensureProjectDirectory(ctx, &project); err != nil {
		return a, err
	}
	if usesAssetYAML(a.Kind) {
		change, err := s.prepareSource(project.Directory, previous, &a, source)
		if err != nil {
			return a, err
		}
		if mode == saveCurrent {
			a.Current.Definition = a.Draft
		}
		if mode == publishVersion {
			a.Versions[len(a.Versions)-1].Definition = a.Draft
		}
		changes := []sourceChange{change}
		if previous.ID != "" && previous.Revision > 0 && previous.Draft.SourceID == "" && a.Draft.SourceID != "" {
			backup, err := renderAssetYAML(a.Kind, previous.YAMLSource, previous.Draft, nil)
			if err != nil {
				return a, err
			}
			changes = append([]sourceChange{{Path: fmt.Sprintf("backups/%s-%d.yaml", a.ID, previous.Revision), After: backup}}, changes...)
		}
		if err := s.commitDefinitions(ctx, project, changes, []definitionWrite{{assetDoc, a.ID, a}}); err != nil {
			return a, err
		}
	} else if err := s.repo.save(ctx, assetDoc, a.ID, a); err != nil {
		return a, err
	}
	s.archiveAsset(project.Directory, a)
	return a, nil
}

// normalizeDefinition 将空数组标准化，保证客户端可以直接展示和编辑。
func normalizeDefinition(definition Definition) Definition {
	if definition.Steps == nil {
		definition.Steps = []Step{}
	}
	if definition.Members == nil {
		definition.Members = []Member{}
	}
	if definition.Dependencies == nil {
		definition.Dependencies = []string{}
	}
	return definition
}

// validateDraft 在草稿写入时拒绝未知动作和错误结构，发布运行时还要求步骤齐全。
func validateDraft(kind AssetKind, d Definition, complete bool) error {
	if err := validateIdentities(kind, d); err != nil {
		return err
	}
	if d.Name == "" || len(d.Name) > 240 || len(d.Steps) > 50 || len(d.Members) > 30 {
		return invalid("请填写名称并检查步骤或成员数量")
	}
	if d.StepDelayMS != nil {
		if !usesAssetYAML(kind) {
			return invalid("步骤停留时间仅适用于测试用例和测试编排")
		}
		if err := validateStepDelay(*d.StepDelayMS); err != nil {
			return err
		}
	}
	if kind != Playwright && d.Script != nil {
		return invalid("仅 Playwright 脚本资产可保存脚本引用")
	}
	switch kind {
	case Playwright:
		if len(d.Steps) != 0 || len(d.Members) != 0 || d.Script == nil || !identifier.MatchString(d.Script.ID) || len(d.Script.Revision) != 64 {
			return invalid("请选择本机清单中的 Playwright 脚本版本")
		}
	case Case:
		if len(d.Members) > 0 || (complete && len(d.Steps) == 0) {
			return invalid("用例需要有效的浏览器步骤")
		}
		if _, err := validateBrowserSteps(d.Steps, "", 0, complete); err != nil {
			return err
		}
	case Flow, Suite:
		if len(d.Steps) > 0 || (complete && len(d.Members) == 0) {
			return invalid("添加至少一项已保存成员")
		}
		for _, m := range d.Members {
			if (complete && m.ID == "") || m.Version < 0 || len(m.Bindings) > 32 || len(m.Purpose) > 240 {
				return invalid("成员引用或绑定无效")
			}
			for name, value := range m.Bindings {
				if !identifier.MatchString(name) || strings.HasPrefix(name, "credential.") || strings.Contains(value, "{{credential.") || len(value) > 2000 {
					return invalid("成员绑定名称或内容无效")
				}
			}
		}
	default:
		return invalid("未知资产类型")
	}
	return nil
}

// validateStep 按动作检查定位、路径与断言，不把步骤当作通用脚本执行。
func validateStep(st Step, complete bool) error {
	if complete && strings.TrimSpace(st.Name) == "" {
		return invalid("请填写步骤名称")
	}
	if len(st.Name) > 240 || len(st.Value) > 4000 || len(st.Target) > 250 || len(st.Scope) > 250 {
		return invalid("步骤字段过长")
	}
	if strings.Contains(st.Target, "{{credential.") || strings.Contains(st.Scope, "{{credential.") ||
		strings.HasPrefix(st.Output, "credential.") ||
		(strings.Contains(st.Value, "{{credential.") && (st.Action != Fill ||
			(st.Value != "{{credential.username}}" && st.Value != "{{credential.password}}"))) {
		return invalid("凭据只能作为完整的输入步骤值")
	}
	if st.Phase != Prepare && st.Phase != Verify && st.Phase != Cleanup {
		return invalid("未知步骤阶段")
	}
	if err := validateLocator(st); err != nil {
		return err
	}
	if st.OptionBy != "" && (st.Action != SelectOption || st.OptionBy != OptionMatchValue && st.OptionBy != OptionMatchLabel) {
		return invalid("optionBy 仅用于 select_option，支持 value 或 label")
	}
	if err := validateStepExtensions(st, complete); err != nil {
		return err
	}
	switch st.Action {
	case URLEquals:
		if (complete || st.Value != "") && !validBrowserPath(stepParameter.ReplaceAllString(st.Value, "value")) {
			return invalid("请填写预期的同源页面路径")
		}
	case Open, HTTPStatus:
		if st.Action == HTTPStatus && st.ExpectedStatus != 0 && (st.ExpectedStatus < 100 || st.ExpectedStatus > 599) {
			return invalid("HTTP 预期状态码无效")
		}
		if complete && (!strings.HasPrefix(st.Value, "/") || strings.HasPrefix(st.Value, "//")) {
			return invalid("请使用同源相对路径，例如 /orders")
		}
	case Click, Fill, SelectOption, ManualInput, Read, Visible, Actionable, TextEquals,
		Hover, DoubleClick, RightClick, Drag, Check, Uncheck, Upload, Download,
		Hidden, ValueEquals, AttributeEquals, CountEquals, Checked, Unchecked, Disabled:
		if complete && strings.TrimSpace(st.Target) == "" {
			return invalid("请填写定位目标")
		}
		if st.Action == ManualInput && (st.Phase == Cleanup || st.Value != "" || st.Output != "") {
			return invalid("人工填写只能在准备或执行阶段等待现场输入")
		}
		if st.Action == Read && complete && !identifier.MatchString(st.Output) {
			return invalid("读取步骤需要有效输出名称")
		}
	case Reload, Screenshot, Press, Scroll, HTTPRequest, If, Repeat:
	default:
		return invalid("未知浏览器动作")
	}
	if st.Phase == Cleanup && writesBrowser(st.Action) {
		usesTarget := st.Locator != CSS && st.Locator != XPath && strings.Contains(st.Target, "{{")
		usesScope := st.ScopeLocator != CSS && st.ScopeLocator != XPath && strings.Contains(st.Scope, "{{")
		if !usesTarget && !usesScope {
			return invalid("写入型收尾步骤需要通过精确定位引用本轮输出限定目标或父区域")
		}
		if st.Action == Drag && !usesScope && !strings.Contains(st.Destination, "{{") {
			return invalid("收尾拖拽的目的元素也须引用本轮输出")
		}
	}
	return nil
}

// plan 冻结成员定义。当前流程和套件递归跟随当前定义，历史版本保留原有引用。
func (s *Service) plan(ctx context.Context, a Asset, version int) ([]Batch, error) {
	return s.planAssets(ctx, a, version, nil)
}

// planAssets 使用同一计划校验器展开已保存成员及准备一同保存的生成用例。
func (s *Service) planAssets(ctx context.Context, a Asset, version int, generated map[string]Asset) ([]Batch, error) {
	if a.Kind == Case && version == 0 && len(a.DraftGaps) > 0 {
		return nil, invalid("请补齐用例草稿中的缺项后再试跑")
	}
	d, err := definition(a, version)
	if err != nil {
		return nil, err
	}
	if err = validateDraft(a.Kind, d, true); err != nil {
		return nil, err
	}
	if a.Kind == Playwright {
		return []Batch{{Name: d.Name, Reset: true, Script: d.Script, AssetID: a.ID,
			Steps: []Step{{Name: "执行已登记的 Playwright 脚本", Phase: Verify, Action: Open}}}}, nil
	}
	if a.Kind == Case {
		steps, err := s.resolveElements(ctx, a.ProjectID, d)
		if err != nil {
			return nil, err
		}
		batch := Batch{Name: d.Name, Reset: true, Steps: steps, AssetID: a.ID, DataSources: d.DataSources}
		switch {
		case version == currentDefinitionVersion && a.Current != nil:
			batch.CurrentRevision = a.Current.Revision
		case version == currentDefinitionVersion:
			batch.Version = assetVersion(a)
		case version == 0:
			batch.Revision = a.Revision
		default:
			batch.Version = version
		}
		return []Batch{batch}, nil
	}
	var batches []Batch
	stepCount := 0
	for i, m := range d.Members {
		child, staged := generated[m.ID]
		if !staged {
			if err := s.repo.get(ctx, assetDoc, m.ID, &child); err != nil {
				return nil, err
			}
		}
		if child.ProjectID != a.ProjectID || child.Kind == Suite || (a.Kind == Flow && child.Kind != Case) {
			return nil, invalid("成员必须引用本项目已保存且兼容的资产")
		}
		if child.Kind == Playwright && len(m.Bindings) > 0 {
			return nil, invalid("Playwright 脚本使用环境配置，不接受工作台参数绑定")
		}
		memberVersion := m.Version
		if version == currentDefinitionVersion || memberVersion == 0 {
			memberVersion = currentDefinitionVersion
		}
		expansion, err := s.planAssets(ctx, child, memberVersion, generated)
		if err != nil {
			return nil, err
		}
		if a.Kind == Flow {
			expansion[0].FlowID = a.ID
			expansion[0].MemberID = m.MemberID
			if expansion[0].MemberID == "" {
				expansion[0].MemberID = fmt.Sprintf("member-%d", i+1)
			}
		}
		if len(m.Bindings) > 0 {
			expansion[0].Bindings = m.Bindings
		}
		batchSources := slices.Clone(expansion[0].DataSources)
		for _, source := range d.DataSources {
			if source.Member == i+1 {
				if source.Kind == DraftDataCase && source.AssetID == expansion[0].AssetID {
					source.Name, source.Version, source.Revision = expansion[0].Name, expansion[0].Version, expansion[0].CurrentRevision
				}
				batchSources = append(batchSources, source)
			}
		}
		expansion[0].DataSources = batchSources
		if a.Kind == Flow && i > 0 {
			expansion[0].Reset = false
		}
		for _, batch := range expansion {
			if batch.Script != nil {
				stepCount++
			} else {
				count, err := validateBrowserSteps(batch.Steps, "", 0, true)
				if err != nil {
					return nil, err
				}
				stepCount += count
			}
		}
		if len(batches)+len(expansion) > 100 || stepCount > 200 {
			return nil, invalid("运行计划超过步骤或环节数量限制")
		}
		batches = append(batches, expansion...)
	}
	return batches, nil
}

// definition 解析草稿、当前定义或历史版本，旧资产使用最近发布版本作为当前定义。
func definition(a Asset, version int) (Definition, error) {
	if version == 0 {
		if usesAssetYAML(a.Kind) && a.YAMLSource != "" {
			def, err := parseAssetYAML(a.Kind, a.YAMLSource)
			def.DataSources = retainDraftData(a.Draft, def)
			return def, err
		}
		return a.Draft, nil
	}
	if version == currentDefinitionVersion {
		if a.Current != nil {
			return a.Current.Definition, nil
		}
		if version = assetVersion(a); version == 0 {
			return Definition{}, invalid("请先保存资产以供运行")
		}
	}
	for _, v := range a.Versions {
		if v.Number == version {
			return v.Definition, nil
		}
	}
	return Definition{}, ErrMissing
}

// environment 返回项目内的环境配置，不接受客户端提交的运行地址。
func environment(p Project, id string) (Environment, error) {
	for _, e := range p.Environments {
		if e.ID == id {
			return e, nil
		}
	}
	return Environment{}, ErrMissing
}

// checkAddress 仅接受无账号的 HTTP(S) 浏览器入口，允许普通 SPA 站内路由片段。
func checkAddress(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || len(raw) > 2048 {
		return invalid("请输入无账号凭据的 HTTP 或 HTTPS 测试网址")
	}
	if u.Fragment != "" && (!validBrowserPath(u.Fragment) || strings.ContainsAny(u.Fragment, "?#")) {
		return invalid("地址片段须为不含查询或凭据的站内路由")
	}
	return nil
}

// invalid 附带可展示的字段校验解释。
func invalid(message string) error { return fmt.Errorf("%s: %w", message, ErrInput) }

// assetVersion 返回最近保存版本，默认为 0。
func assetVersion(a Asset) int {
	if len(a.Versions) == 0 {
		return 0
	}
	return a.Versions[len(a.Versions)-1].Number
}

// currentHistoryVersion 返回当前定义的兼容展示版本；已显式保存的当前定义使用 0。
func currentHistoryVersion(a Asset) int {
	if a.Current != nil {
		return 0
	}
	return assetVersion(a)
}

// ordered 保证准备和验证之后执行收尾，保留同阶段的编辑顺序。
func ordered(steps []Step) []Step {
	steps = slices.Clone(steps)
	rank := map[Phase]int{Prepare: 0, Verify: 1, Cleanup: 2}
	slices.SortStableFunc(steps, func(a, b Step) int { return rank[a.Phase] - rank[b.Phase] })
	return steps
}

// newID 使用 Go 密码学随机生成稳定且可作为路径段的身份。
func newID() string { return rand.Text() }

// scriptCatalog 是执行器提供的已授权脚本清单，由本机启动配置管理。
type scriptCatalog interface {
	Scripts() ([]ScriptChoice, error)
}

// Scripts 返回浏览器可选的脚本及内容指纹。
func (s *Service) Scripts() ([]ScriptChoice, error) {
	if catalog, ok := s.browserRunner().(scriptCatalog); ok {
		return catalog.Scripts()
	}
	return []ScriptChoice{}, nil
}

// credentialCatalog 是执行器公开同源账号引用的能力，真实凭据始终留在执行端。
type credentialCatalog interface {
	CredentialRefs(string) ([]string, error)
}

// CredentialRefs 返回可用于给定测试地址的已登记别名。
func (s *Service) CredentialRefs(address string) ([]string, error) {
	address = strings.TrimSpace(address)
	if err := checkAddress(address); err != nil {
		return []string{}, err
	}
	catalog, ok := s.browserRunner().(credentialCatalog)
	if !ok {
		return []string{}, nil
	}
	options, err := catalog.CredentialRefs(address)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(options, func(alias string) bool { return !identifier.MatchString(alias) }), nil
}

// validateScript 登记脚本资产时校验其指纹，在实际运行时执行器再次校验。
func (s *Service) validateScript(ref ScriptRef) error {
	choices, err := s.Scripts()
	if err != nil {
		return err
	}
	for _, item := range choices {
		if item.ScriptRef == ref {
			return nil
		}
	}
	return invalid("Playwright 脚本已变更或未登记，请选择并保存当前版本")
}
