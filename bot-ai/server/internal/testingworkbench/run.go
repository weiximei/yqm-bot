package testingworkbench

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"time"
)

// validateStepDelay 约束每步结束后的停留选项，避免任意延迟延长执行占用。
func validateStepDelay(delay StepDelay) error {
	switch delay {
	case StepDelayNormal, StepDelayOneSecond, StepDelayTwoSeconds:
		return nil
	default:
		return invalid("步间停留仅支持 0、1000 或 2000 毫秒")
	}
}

// sameStepDelay 区分跟随资产默认值和显式覆盖为正常速度，供启动请求去重。
func sameStepDelay(a, b *StepDelay) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// StartRun 冻结项目、资产和环境后受理新的浏览器运行。
func (s *Service) StartRun(ctx context.Context, input Start, taskID string) (Run, error) {
	if strings.HasPrefix(input.RequestID, conversationRunPrefix) {
		return Run{}, invalid("会话运行需从原对话确认")
	}
	deployment, err := s.verifyTaskDeployment(ctx, taskID, input, "")
	if err != nil {
		return Run{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.start(ctx, input, Manual, "", "", nil, taskID, deployment)
}

// start 解析版本和任务归属。调用方持有工作台写入锁。
func (s *Service) start(ctx context.Context, input Start, trigger Trigger, previous, deploy string, selection *RunSelection, taskID string, deployment *verifiedDeployment) (Run, error) {
	if input.Viewport != Desktop && input.Viewport != Mobile {
		return Run{}, invalid("请选择桌面或手机视口")
	}
	if input.Version < 0 || (input.Current && (input.Version != 0 || input.AcceptanceToken != "")) {
		return Run{}, invalid("请选择当前定义、历史版本或草稿试跑")
	}
	switch input.BrowserMode {
	case "", BrowserModeHeadless:
		input.BrowserMode = "" // 归一化为旧快照的后台默认值，保持幂等。
	case BrowserModeHeaded:
		if trigger != Manual || input.AcceptanceToken != "" {
			return Run{}, invalid("有界面浏览器适用于手动运行用例或编排")
		}
	default:
		return Run{}, invalid("未知浏览器显示方式")
	}
	switch input.Browser {
	case "":
	case BrowserAuto, BrowserChromium, BrowserChrome, BrowserEdge:
		if trigger != Manual || input.AcceptanceToken != "" {
			return Run{}, invalid("浏览器选择仅适用于手动运行用例或编排")
		}
	default:
		return Run{}, invalid("未知运行浏览器")
	}
	if input.StepDelayMS != nil {
		if input.AcceptanceToken != "" || trigger != Manual {
			return Run{}, invalid("速度覆盖仅适用于手动运行用例或编排")
		}
		if err := validateStepDelay(*input.StepDelayMS); err != nil {
			return Run{}, err
		}
	}
	if len(input.Parameters) > 32 {
		return Run{}, invalid("本轮输入过多")
	}
	if len(input.RuleIDs) > 200 || (len(input.RuleIDs) != 0 && input.AcceptanceToken == "") {
		return Run{}, invalid("验收范围包含无效的规则选择")
	}
	for k, v := range input.Parameters {
		if !identifier.MatchString(k) || strings.HasPrefix(k, "credential.") || len(v) > 2000 {
			return Run{}, invalid("本轮输入字段无效")
		}
	}
	id := newID()
	if input.RequestID != "" {
		if !identifier.MatchString(input.RequestID) {
			return Run{}, invalid("请求身份格式无效")
		}
		id = "REQ-" + input.RequestID
		prior, err := s.Run(ctx, id)
		switch {
		case err == nil:
			old := prior.Start
			if old.ProjectID == input.ProjectID && old.EnvironmentID == input.EnvironmentID && old.AssetID == input.AssetID && old.Version == input.Version && old.Current == input.Current &&
				old.Viewport == input.Viewport && old.Trace == input.Trace && old.AcceptanceToken == input.AcceptanceToken &&
				old.BrowserMode == input.BrowserMode && old.Browser == input.Browser && sameStepDelay(old.StepDelayMS, input.StepDelayMS) &&
				maps.Equal(old.Parameters, input.Parameters) && slices.Equal(old.RuleIDs, input.RuleIDs) && prior.TaskID == taskID && prior.Trigger == trigger {
				return prior, nil
			}
			return Run{}, ErrConflict
		case !errors.Is(err, ErrMissing):
			return Run{}, err
		}
	}
	var p Project
	var asset Asset
	if err := s.repo.get(ctx, projectDoc, input.ProjectID, &p); err != nil {
		return Run{}, err
	}
	env, err := environment(p, input.EnvironmentID)
	if err != nil {
		return Run{}, err
	}
	if taskID != "" && deployment == nil || deployment != nil && deployment.environment != env {
		return Run{}, ErrConflict
	}
	if input.AcceptanceToken != "" {
		if deployment == nil {
			return Run{}, invalid("验收范围必须归属开发任务")
		}
		return s.startAcceptance(ctx, p, env, input, id, taskID, previous, deployment.evidence)
	}
	if err = s.repo.get(ctx, assetDoc, input.AssetID, &asset); err != nil {
		return Run{}, err
	}
	if asset.ProjectID != p.ID {
		return Run{}, ErrMissing
	}
	if input.BrowserMode == BrowserModeHeaded && !usesAssetYAML(asset.Kind) {
		return Run{}, invalid("有界面浏览器适用于结构化测试用例和编排")
	}
	if input.Browser != "" && !usesAssetYAML(asset.Kind) {
		return Run{}, invalid("浏览器选择适用于结构化测试用例和编排")
	}
	if deploy != "" {
		env.Version = deploy
	}
	planVersion := input.Version
	if input.Current {
		planVersion = currentDefinitionVersion
	}
	def, err := definition(asset, planVersion)
	if err != nil {
		return Run{}, err
	}
	delay := StepDelayNormal
	if def.StepDelayMS != nil {
		delay = *def.StepDelayMS
	}
	if input.StepDelayMS != nil {
		if !usesAssetYAML(asset.Kind) {
			return Run{}, invalid("速度覆盖仅适用于测试用例和测试编排")
		}
		delay = *input.StepDelayMS
	}
	var task DevelopmentTask
	if taskID != "" {
		if err = s.repo.get(ctx, taskDoc, taskID, &task); err != nil {
			return Run{}, err
		}
		if task.ProjectID != p.ID || task.EnvironmentID != env.ID {
			return Run{}, ErrMissing
		}
		if strings.TrimSpace(env.Version) == "" {
			return Run{}, invalid("验收前请先登记目标部署版本")
		}
	}
	notes := []string{}
	// 选测仅使用已保存资产的模块和公共依赖，不接受额外 URL 或外部执行清单。
	if asset.Kind == Suite && selection != nil {
		notes = selection.Reasons
		if !selection.Full {
			def.Members = selection.members
			// 只替换内存快照，本轮仍按当前定义展开选定成员。
			asset.Current = &CurrentDefinition{Definition: def}
		}
	}
	batches, err := s.plan(ctx, asset, planVersion)
	if err != nil {
		return Run{}, err
	}
	for i := range batches {
		batches[i].Steps = ordered(batches[i].Steps)
	}
	if err := s.ensureProjectDirectory(ctx, &p); err != nil {
		return Run{}, err
	}
	r := Run{ID: id, ProjectDirectory: p.Directory, Start: input, StepDelayMS: delay, Name: def.Name, Environment: env, Status: Queued, Trigger: trigger,
		Created: time.Now().UTC(), Previous: previous, Batches: batches, Results: make([]StepResult, 0), Rationale: notes,
		TaskID: taskID, TaskRevision: task.Revision, Suite: asset.Kind == Suite}
	if deployment != nil {
		r.Deployment = &deployment.evidence
	}
	if taskID != "" {
		if r.Acceptance, err = s.acceptanceForPlan(ctx, task, env, batches); err != nil {
			return Run{}, err
		}
	}
	return s.enqueue(ctx, r)
}

// enqueue 冻结执行策略和基准，保存报告后再发给有界执行队列。调用方持有写入锁。
func (s *Service) enqueue(ctx context.Context, run Run) (Run, error) {
	if s.lifetime.Err() != nil || len(s.work) == cap(s.work) {
		return run, ErrConflict
	}
	for _, batch := range run.Batches {
		for _, source := range batch.DataSources {
			if source.Kind == DraftDataFixture && source.Environment != "" && source.Environment != run.Start.EnvironmentID {
				return Run{}, invalid("本轮运行环境与草稿登记的测试夹具环境不匹配")
			}
		}
	}
	if run.RunnerKind == "" {
		run.RunnerKind = s.runners.forPlan(run)
	}
	engine, err := s.runners.resolve(run.RunnerKind)
	if err != nil {
		return Run{}, err
	}
	if checker, ok := engine.(CapabilityChecker); ok {
		if err := checker.CheckPlan(run); err != nil {
			return Run{}, invalid(err.Error())
		}
	}
	baselines, err := s.runBaselines(ctx, run)
	if err != nil {
		return Run{}, err
	}
	run.Baselines = baselines
	if err := s.repo.save(ctx, runDoc, run.ID, run); err != nil {
		return run, err
	}
	s.work <- run
	return run, nil
}

// Run 读取报告和最新已持久化的步骤。
func (s *Service) Run(ctx context.Context, id string) (run Run, err error) {
	err = s.repo.get(ctx, runDoc, id, &run)
	if err == nil {
		run.BrowserFailure = browserRecoveryFailure(run)
	}
	return
}

// Retry 从原报告收下完全相同的步骤，保留源运行及旧结论。
func (s *Service) Retry(ctx context.Context, id string) (Run, error) {
	deployment, err := s.retryDeployment(ctx, id)
	if err != nil {
		return Run{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	run, err := s.Run(ctx, id)
	if err != nil {
		return run, err
	}
	if !terminal(run.Status) {
		return Run{}, ErrConflict
	}
	if run.BrowserFailure != nil {
		return Run{}, invalid("请先从报告里的修复后重试检测浏览器")
	}
	return s.retry(ctx, run, deployment, nil)
}

// RetryMember 只复制指定的失败套件成员。流程成员包含共享该浏览器上下文的全部环节。
func (s *Service) RetryMember(ctx context.Context, id string, batch int) (Run, error) {
	deployment, err := s.retryDeployment(ctx, id)
	if err != nil {
		return Run{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	run, err := s.Run(ctx, id)
	if err != nil {
		return run, err
	}
	if !terminal(run.Status) || !run.Suite || batch < 0 || batch >= len(run.Batches) || !run.Batches[batch].Reset {
		return Run{}, ErrConflict
	}
	if run.BrowserFailure != nil {
		return Run{}, invalid("请先从报告里的修复后重试检测浏览器")
	}
	end := len(run.Batches)
	for i := batch + 1; i < len(run.Batches); i++ {
		if run.Batches[i].Reset {
			end = i
			break
		}
	}
	failed := slices.ContainsFunc(run.Results, func(step StepResult) bool {
		return step.Batch >= batch && step.Batch < end && (step.Status == Failed || step.Status == Blocked)
	})
	if !failed {
		return Run{}, invalid("只有已失败或受阻的套件成员可以单独复测")
	}
	run.Batches = slices.Clone(run.Batches[batch:end])
	run.Name = run.Batches[0].Name
	run.Rationale = []string{"只复测原套件失败成员：" + run.Name}
	return s.retry(ctx, run, deployment, nil)
}

// retryDeployment 在提交复测前取得当前被测部署版本，不持有工作台写入锁等待网络。
func (s *Service) retryDeployment(ctx context.Context, id string) (*verifiedDeployment, error) {
	run, err := s.Run(ctx, id)
	if err != nil {
		return nil, err
	}
	if !terminal(run.Status) {
		return nil, ErrConflict
	}
	return s.verifyTaskDeployment(ctx, run.TaskID, run.Start, "")
}

// retry 将选定的冻结计划登记为新运行，调用方持有写入锁。
func (s *Service) retry(ctx context.Context, run Run, deployment *verifiedDeployment, recovery *BrowserRecovery) (Run, error) {
	return s.retryRequest(ctx, run, deployment, recovery, "")
}

// retryRequest 允许原消息确认指定幂等请求号，复测仍冻结原定义和输入。
func (s *Service) retryRequest(ctx context.Context, run Run, deployment *verifiedDeployment, recovery *BrowserRecovery, request string) (Run, error) {
	var err error
	var current Project
	if err = s.repo.get(ctx, projectDoc, run.Start.ProjectID, &current); err != nil {
		return Run{}, err
	}
	env, err := environment(current, run.Start.EnvironmentID)
	if err != nil {
		return Run{}, err
	}
	if run.TaskID != "" || deployment != nil {
		if deployment == nil || deployment.environment != env {
			return Run{}, ErrConflict
		}
		run.Deployment = &deployment.evidence
	}
	previous, next := run.ID, newID()
	start := run.replayStart()
	if recovery != nil {
		if env != run.Environment {
			return Run{}, invalid("原运行的测试环境已经变更，请恢复原环境或重新选定环境后发起运行")
		}
		next = recovery.ID
		start.Browser, start.BrowserMode = recovery.Selection, recovery.Mode
		if start.Browser == BrowserAuto {
			start.Browser = recovery.Browser.Kind
		}
	}
	run.Previous, run.ID, run.Created = previous, next, time.Now().UTC()
	if err := s.ensureProjectDirectory(ctx, &current); err != nil {
		return Run{}, err
	}
	run.Environment, run.Status, run.Trigger = env, Queued, Manual
	run.RunnerKind = run.effectiveRunnerKind()
	run.ProjectDirectory = current.Directory
	run.Finished, run.Results, run.Error = nil, make([]StepResult, 0), ""
	run.LocatorRepair = nil
	run.RetestedDrafts, run.ActivatedDrafts = nil, nil
	run.Traces = nil
	run.Start = start
	run.Browser, run.BrowserFailure, run.Recovery, run.Business = nil, nil, nil, ""
	run.Start.RequestID = request
	if request != "" {
		run.ID = "REQ-" + request
	}
	for i := range run.Acceptance {
		entry := &run.Acceptance[i]
		if !entry.Included {
			continue
		}
		entry.Evidence = bindAssertionResults(entry.Requirement.Verification, run.Batches)
		if len(entry.Evidence) == 0 {
			entry.Included, entry.Reason = false, "本轮没有可复测的已核对断言"
		}
	}
	return s.enqueue(ctx, run)
}

// replayStart 为显式自动选择的复测锁定原报告实际使用的浏览器；没有启动成功时仍可自动选择。
func (run Run) replayStart() Start {
	start := run.Start
	if start.Browser == BrowserAuto && run.Browser != nil {
		start.Browser = run.Browser.Kind
	}
	return start
}

// Cancel 登记取消请求，正在运行时须等待浏览器退出后才确认终态。
func (s *Service) Cancel(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, err := s.Run(ctx, id)
	if err != nil {
		return err
	}
	if terminal(run.Status) || run.Status == Stopping {
		return nil
	}
	if cancel := s.active[id]; cancel != nil {
		run.Status = Stopping
		if err = s.repo.save(ctx, runDoc, id, run); err != nil {
			return err
		}
		delete(s.live, id)
		cancel()
		return nil
	}
	now := time.Now().UTC()
	run.Status, run.Finished = Canceled, &now
	if err := s.repo.save(ctx, runDoc, id, run); err != nil {
		return err
	}
	s.archiveRun(run)
	return nil
}

// Artifact 仅接受报告已登记的证据索引，不把请求文件名当作磁盘路径。
func (s *Service) Artifact(ctx context.Context, id, name string) ([]byte, error) {
	run, err := s.Run(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, result := range run.Results {
		if (result.Artifact != "" && result.Artifact == name) ||
			(result.Download != nil && result.Download.Artifact == name) ||
			(result.Comparison != nil && result.Comparison.Diff != "" && result.Comparison.Diff == name) {
			return s.readArtifact(run, name)
		}
	}
	for _, trace := range run.Traces {
		if trace.Name == name {
			return s.readArtifact(run, name)
		}
	}
	return nil, ErrMissing
}

// readArtifact 将已经过归属校验的证据交给该报告自己的执行器。
func (s *Service) readArtifact(run Run, name string) ([]byte, error) {
	runner, err := s.runners.resolve(run.effectiveRunnerKind())
	if err != nil {
		return nil, err
	}
	return runner.Artifact(run, name)
}

// workLoop 每次完成一个运行，隔离测试账号和同一环境的数据准备。
func (s *Service) workLoop() {
	for {
		select {
		case <-s.lifetime.Done():
			return
		case next := <-s.work:
			if s.lifetime.Err() != nil {
				return
			}
			select {
			case s.workAvailable <- struct{}{}:
			default:
			}
			s.execute(next)
		}
	}
}

// begin 从持久队列状态切到运行，已取消的队列项不会执行。
func (s *Service) begin(id string) (Run, context.Context, context.CancelFunc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, err := s.Run(s.lifetime, id)
	if err != nil || run.Status != Queued {
		return run, nil, nil, err
	}
	ctx, cancel := context.WithTimeout(s.lifetime, 12*time.Minute)
	run.Status = Running
	if err = s.repo.save(ctx, runDoc, id, run); err != nil {
		cancel()
		return run, nil, nil, err
	}
	s.active[id] = cancel
	state := newLiveSession()
	s.live[id] = state
	return run, context.WithValue(ctx, liveDemandKey{}, state.demand), cancel, nil
}

// execute 记录步骤和结果。终态以数据库保存成功为准。
func (s *Service) execute(next Run) {
	run, ctx, cancel, err := s.begin(next.ID)
	if err != nil {
		log.Printf("AI 测试开始失败: %v", err)
		return
	}
	if cancel == nil {
		return
	}
	defer cancel()
	runner, err := s.runners.resolve(run.effectiveRunnerKind())
	if err != nil {
		s.finish(run.ID, err, ctx.Err(), locatorRepairJob{})
		return
	}
	if run.Deployment != nil {
		verified, verifyErr := readDeployment(ctx, run.Environment, run.Deployment.Version)
		if verifyErr == nil {
			verifyErr = s.recordDeployment(ctx, run.ID, verified.evidence)
		}
		if verifyErr != nil {
			s.finish(run.ID, verifyErr, ctx.Err(), locatorRepairJob{})
			return
		}
		run.Deployment = &verified.evidence
	}
	repair := s.locatorRepairForRun(ctx, run)
	run.ObserveLocatorRepairs = repair.workspaceID != ""
	emit := func(update ExecutionUpdate) error {
		if update.Frame != nil || update.Manual != nil || update.ClearFrame {
			return s.observe(run, update)
		}
		result := update.Step
		if result != nil {
			if result.Batch < 0 || result.Batch >= len(run.Batches) || result.Index < 0 || result.Index >= len(run.Batches[result.Batch].Steps) {
				return errors.New("浏览器返回未知步骤")
			}
			if item := result.Download; item != nil {
				if run.Batches[result.Batch].Steps[result.Index].Action != Download || result.Status != Passed ||
					item.Artifact != fmt.Sprintf("%d-%d.download", result.Batch, result.Index) ||
					item.Name == "" || len(item.Name) > 960 || item.Size < 0 || item.Size > 12<<20 {
					return errors.New("浏览器返回无效的下载证据")
				}
			}
			if result.Artifact != "" {
				now := time.Now().UTC()
				result.CapturedAt = &now
			}
			s.compare(ctx, run, result, runner)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		write, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer stop()
		current, err := s.Run(write, run.ID)
		if err != nil {
			return err
		}
		if result != nil {
			if state := s.live[run.ID]; state != nil && state.view.Manual != nil &&
				state.view.Manual.Batch == result.Batch && state.view.Manual.Index == result.Index {
				state.view.Manual, state.deliver = nil, nil
			}
			current.Results = append(current.Results, *result)
			repair.capture(run, *result, update.LocatorCandidates)
		} else if update.BusinessStarting {
			if current.Status != Running {
				return ErrConflict
			}
			current.Business = BusinessStarted
		} else if browser := update.Browser; browser != nil && current.Browser == nil {
			switch browser.Kind {
			case BrowserChromium, BrowserChrome, BrowserEdge:
			default:
				return errors.New("浏览器返回未知渠道")
			}
			if browser.Version == "" || len(browser.Version) > 40 {
				return errors.New("浏览器返回无效版本")
			}
			current.Browser = browser
		} else if trace := update.Trace; trace != nil && run.Start.Trace && trace.Batch >= 0 && trace.Batch < len(run.Batches) && trace.Name == fmt.Sprintf("trace-%d.zip", trace.Batch) {
			current.Traces = append(current.Traces, *trace)
		} else {
			return errors.New("浏览器返回未知事件")
		}
		return s.repo.save(write, runDoc, run.ID, current)
	}
	err = runner.Execute(ctx, run, emit)
	s.finish(run.ID, err, ctx.Err(), repair)
}

// recordDeployment 保存浏览器实际开始前读回的版本，停止状态优先。
func (s *Service) recordDeployment(ctx context.Context, id string, evidence DeploymentEvidence) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, err := s.Run(ctx, id)
	if err != nil {
		return err
	}
	if run.Status != Running {
		return ErrConflict
	}
	run.Deployment = &evidence
	return s.repo.save(ctx, runDoc, id, run)
}

// finish 在浏览器资源释放后结算，优先保留取消或中断。
func (s *Service) finish(id string, failure, contextFailure error, repair locatorRepairJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.active, id)
	if state := s.live[id]; state != nil {
		state.signalFrame()
	}
	delete(s.live, id)
	ctx, stop := context.WithTimeout(context.Background(), 4*time.Second)
	defer stop()
	run, err := s.Run(ctx, id)
	if err != nil {
		log.Printf("AI 测试读取终态失败: %v", err)
		return
	}
	now := time.Now().UTC()
	run.Finished = &now
	switch {
	case run.Status == Stopping:
		run.Status = Canceled
	case s.lifetime.Err() != nil:
		run.Status = Interrupted
	case contextFailure != nil:
		run.Status = Interrupted
		run.Error = "运行时间超过限制"
	case failure != nil:
		run.Status = Blocked
		run.Error = failure.Error()
		if errors.As(failure, &run.BrowserFailure) && run.Business == "" && len(run.Results) == 0 &&
			(run.BrowserFailure.Issue == BrowserIssueLaunch || run.BrowserFailure.Issue == BrowserIssueRuntime) {
			run.Business = BusinessNotStarted
		}
	default:
		run.Status = Passed
		for _, step := range run.Results {
			if step.Status == Failed {
				run.Status = Failed
				break
			}
			if step.Status == Blocked {
				run.Status = Blocked
			}
		}
		count := 0
		for _, batch := range run.Batches {
			count += len(batch.Steps)
		}
		if count != len(run.Results) && run.Status == Passed {
			run.Status = Interrupted
			run.Error = "浏览器未返回完整的步骤结果"
		}
	}
	if run.Status == Failed && len(repair.failures) != 0 {
		run.LocatorRepair = &LocatorRepairReport{State: LocatorRepairUnresolved}
		if len(s.locatorRepairWork) < cap(s.locatorRepairWork) {
			run.LocatorRepair.State = LocatorRepairPending
		}
	}
	activated, err := s.activateRetestedDrafts(ctx, &run)
	if err != nil {
		log.Printf("AI 测试读取待生效草稿失败: %v", err)
		run.ActivatedDrafts = nil
	}
	if err = s.repo.saveRunCompletion(ctx, run, activated); err != nil {
		log.Printf("AI 测试保存终态失败: %v", err)
		return
	}
	for _, asset := range activated {
		s.archiveAsset(run.ProjectDirectory, asset)
	}
	s.archiveRun(run)
	if run.LocatorRepair != nil && run.LocatorRepair.State == LocatorRepairPending {
		repair.run = run
		s.locatorRepairWork <- repair
	}
}

// archiveRun 保存终态报告副本，即使运行在启动前已取消也可从目录查看。
func (s *Service) archiveRun(run Run) {
	s.archiveJSON(run.ProjectDirectory, "runs/"+run.ID+"/report.json", run)
}

// terminal 判断运行是否已结束。
func terminal(value Outcome) bool { return value != Queued && value != Running && value != Stopping }
