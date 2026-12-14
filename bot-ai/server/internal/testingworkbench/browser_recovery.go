package testingworkbench

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// browserMaintainer 是 Playwright 适配器可提供的本机维护能力。
type browserMaintainer interface {
	// InstallChromium 下载已配置 Playwright 对应的 Chromium，取得维护资源后通知进度。
	InstallChromium(context.Context, func()) error
	// DetectBrowser 只打开隔离空白页并读取版本。
	DetectBrowser(context.Context, BrowserSelection, BrowserMode) (BrowserRuntime, error)
}

// recoveryActive 区分正在维护的阶段和可重复读取的终态。
func recoveryActive(phase BrowserRecoveryPhase) bool {
	return phase == BrowserRecoveryWaiting || phase == BrowserRecoveryInstalling || phase == BrowserRecoveryChecking
}

// browserRecoveryFailure 将有已知浏览器故障的旧报告接入维护入口，旧报告的业务起点仍计为未知。
func browserRecoveryFailure(run Run) *BrowserFailure {
	if run.effectiveRunnerKind() != RunnerPlaywright || run.Status != Blocked || !slices.ContainsFunc(run.Batches, func(batch Batch) bool { return batch.Script == nil }) {
		return nil
	}
	if run.BrowserFailure != nil {
		return run.BrowserFailure
	}
	if strings.HasPrefix(run.Error, "未安装浏览器执行依赖") || strings.HasPrefix(run.Error, "无法找到 Node.js") {
		return &BrowserFailure{Issue: BrowserIssueRuntime, Message: run.Error}
	}
	for _, prefix := range []string{"浏览器运行受阻: Playwright Chromium：", "浏览器运行受阻: Google Chrome：", "浏览器运行受阻: Microsoft Edge：", "浏览器运行受阻: 无法打开有界面浏览器"} {
		if strings.HasPrefix(run.Error, prefix) {
			return &BrowserFailure{Issue: BrowserIssueLaunch, Message: run.Error}
		}
	}
	return nil
}

// StartBrowserRecovery 按原报告启动后台维护。HTTP 断开后任务由服务接管，状态可从 Run 读回。
//
//	progress, err := service.StartBrowserRecovery(ctx, runID, testingworkbench.BrowserRecoveryRequest{Action: testingworkbench.BrowserRecoveryInstall})
func (s *Service) StartBrowserRecovery(ctx context.Context, id string, input BrowserRecoveryRequest) (BrowserRecovery, error) {
	if input.Action != BrowserRecoveryInstall && input.Action != BrowserRecoveryCheck {
		return BrowserRecovery{}, invalid("请选择安装或重新检测浏览器")
	}
	maintainer, ok := s.browserRunner().(browserMaintainer)
	if !ok {
		return BrowserRecovery{}, invalid("本机执行器暂不支持浏览器修复")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	run, err := s.Run(ctx, id)
	if err != nil {
		return BrowserRecovery{}, err
	}
	if run.BrowserFailure == nil || s.lifetime.Err() != nil {
		return BrowserRecovery{}, ErrConflict
	}
	original, mode := run.replayStart().Browser, run.Start.BrowserMode
	selection := original
	if input.Background {
		mode = ""
	}
	if input.Action == BrowserRecoveryInstall {
		selection = BrowserChromium
	}
	if s.recoveringBrowser {
		if current := run.Recovery; current != nil && recoveryActive(current.Phase) && current.Action == input.Action && current.Selection == selection && current.Mode == mode {
			return *current, nil
		}
		return BrowserRecovery{}, fmt.Errorf("其他浏览器维护正在进行，请稍后再试: %w", ErrConflict)
	}
	progress := BrowserRecovery{ID: newID(), Action: input.Action, Phase: BrowserRecoveryWaiting, Selection: selection, Mode: mode,
		Confirm: run.Business != BusinessNotStarted || len(run.Results) != 0 || mode != run.Start.BrowserMode ||
			input.Action == BrowserRecoveryInstall && (original == BrowserChrome || original == BrowserEdge)}
	var job *browserEnvironmentJob
	if input.Action == BrowserRecoveryInstall {
		job = s.activeChromiumInstall()
		if job == nil {
			job = newBrowserEnvironmentJob(BrowserRecoveryInstall)
		}
		progress.TaskID, progress.Phase = job.progress.ID, job.progress.Phase
	}
	run.Recovery = &progress
	if err := s.repo.save(ctx, runDoc, id, run); err != nil {
		return BrowserRecovery{}, err
	}
	s.recoveringBrowser = true
	if job != nil && s.browserEnvironment != job {
		s.launchBrowserEnvironment(job, maintainer)
	}
	s.workers.Go(func() { s.performBrowserRecovery(id, progress, maintainer, job) })
	return progress, nil
}

// performBrowserRecovery 保存实际安装阶段，再启动空白页检测并发布唯一终态。
func (s *Service) performBrowserRecovery(id string, progress BrowserRecovery, maintainer browserMaintainer, job *browserEnvironmentJob) {
	defer func() {
		s.mu.Lock()
		s.recoveringBrowser = false
		s.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(s.lifetime, 8*time.Minute)
	defer cancel()
	if job != nil {
		select {
		case <-job.started:
			if progress.Phase == BrowserRecoveryWaiting {
				progress.Phase = BrowserRecoveryInstalling
				s.saveBrowserRecovery(id, progress)
			}
		case <-job.installed:
		}
		<-job.installed
		if job.installErr != nil {
			finishBrowserCheck(&progress, nil, job.installErr)
			s.saveBrowserRecovery(id, progress)
			return
		}
		if progress.Mode != BrowserModeHeaded {
			progress.Phase = BrowserRecoveryChecking
			s.saveBrowserRecovery(id, progress)
			<-job.done
			progress.Phase, progress.Browser, progress.Failure = job.progress.Phase, job.progress.Browser, job.progress.Failure
			s.saveBrowserRecovery(id, progress)
			return
		}
	}
	progress.Phase = BrowserRecoveryChecking
	s.saveBrowserRecovery(id, progress)
	browser, err := checkBrowser(ctx, maintainer, progress.Selection, progress.Mode)
	finishBrowserCheck(&progress, browser, err)
	s.saveBrowserRecovery(id, progress)
}

// checkBrowser 在独立超时内验证浏览器能否打开空白页。
func checkBrowser(ctx context.Context, maintainer browserMaintainer, selection BrowserSelection, mode BrowserMode) (*BrowserRuntime, error) {
	check, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	browser, err := maintainer.DetectBrowser(check, selection, mode)
	if err != nil {
		return nil, err
	}
	return &browser, nil
}

// finishBrowserCheck 写入通过结果或公开诊断，保留报告自己的复测身份和确认要求。
func finishBrowserCheck(progress *BrowserRecovery, browser *BrowserRuntime, err error) {
	progress.Phase = BrowserRecoveryReady
	progress.Browser = browser
	if err != nil {
		progress.Phase = BrowserRecoveryFailed
		if !errors.As(err, &progress.Failure) {
			progress.Failure = &BrowserFailure{Issue: BrowserIssueDriver, Message: "浏览器维护未完成，请重新检测或稍后重试"}
			if errors.Is(err, context.DeadlineExceeded) {
				progress.Failure = &BrowserFailure{Issue: BrowserIssueTimeout, Message: "浏览器维护超时，请检查网络或本机浏览器后重试"}
			}
		}
	}
}

// saveBrowserRecovery 在独立写入预算内发布阶段；终态随报告一同归档。
func (s *Service) saveBrowserRecovery(id string, progress BrowserRecovery) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, stop := context.WithTimeout(context.Background(), 4*time.Second)
	defer stop()
	run, err := s.Run(ctx, id)
	if err == nil && run.Recovery != nil && run.Recovery.ID == progress.ID {
		run.Recovery = &progress
		err = s.repo.save(ctx, runDoc, id, run)
		if err == nil && !recoveryActive(progress.Phase) {
			s.archiveRun(run)
		}
	}
	if err != nil {
		log.Printf("AI 测试浏览器维护状态未保存: %v", err)
	}
}

// RetryBrowserRecovery 仅重放检测成功的原报告快照，业务已开始或未知时必须收到用户确认。
// 同一次检测使用唯一的新运行身份，重复请求不会再次提交业务步骤。
func (s *Service) RetryBrowserRecovery(ctx context.Context, id, attempt string, confirmed bool) (Run, error) {
	run, err := s.Run(ctx, id)
	if err != nil {
		return Run{}, err
	}
	if run.Recovery == nil || run.Recovery.ID != attempt || run.Recovery.Phase != BrowserRecoveryReady || run.Recovery.Browser == nil {
		return Run{}, ErrConflict
	}
	if (run.Recovery.Confirm || run.Business != BusinessNotStarted || len(run.Results) > 0) && !confirmed {
		return Run{}, invalid("请先确认是否用原快照重新执行业务步骤或切换浏览器设置")
	}
	if retry, err := s.Run(ctx, attempt); err == nil && retry.Previous == id {
		return retry, nil
	} else if !errors.Is(err, ErrMissing) {
		return Run{}, ErrConflict
	}
	deployment, err := s.verifyTaskDeployment(ctx, run.TaskID, run.Start, run.Environment.Version)
	if err != nil {
		return Run{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.Run(ctx, id)
	if err != nil || current.Recovery == nil || current.Recovery.ID != attempt || current.Recovery.Phase != BrowserRecoveryReady {
		return Run{}, ErrConflict
	}
	if retry, err := s.Run(ctx, attempt); err == nil && retry.Previous == id {
		return retry, nil
	} else if !errors.Is(err, ErrMissing) {
		return Run{}, ErrConflict
	}
	return s.retry(ctx, current, deployment, current.Recovery)
}

// ExplainBrowserRecovery 只向受限模型发送枚举化诊断和显示模式，模型输出仅供阅读。
func (s *Service) ExplainBrowserRecovery(ctx context.Context, id string) (BrowserRecoveryAdvice, error) {
	run, err := s.Run(ctx, id)
	if err != nil {
		return BrowserRecoveryAdvice{}, err
	}
	if run.BrowserFailure == nil {
		return BrowserRecoveryAdvice{}, ErrConflict
	}
	diagnostic := run.BrowserFailure
	mode := run.Start.BrowserMode
	if run.Recovery != nil && run.Recovery.Failure != nil {
		diagnostic = run.Recovery.Failure
		mode = run.Recovery.Mode
	}
	input := struct {
		Issue    BrowserIssue     `json:"issue"`    // 固定故障分类，省略诊断原文。
		Attempts []BrowserAttempt `json:"attempts"` // 候选渠道与故障类别，省略所有日志。
		Headed   bool             `json:"headed"`   // 是否要求本机桌面。
	}{diagnostic.Issue, diagnostic.Attempts, mode == BrowserModeHeaded}
	const prompt = "你是工作台浏览器诊断助手。用简体中文解释已知故障分类，给出最多三条用户可操作的建议。只输出 JSON {\"explanation\":\"原因解释\",\"suggestions\":[\"建议\"]}。runtime 表示 Node.js 或 Playwright 执行依赖不可用，建议先检查这两项。其他分类可建议安装或修复 Chromium、后台检测、检查系统依赖或权限、检查网络代理或重新检测。原因未知时说明不确定。不要生成命令、网址、文件路径，或声称已执行修复。"
	var advice BrowserRecoveryAdvice
	if err := s.analysisJSON(ctx, "", prompt, input, nil, &advice); err != nil {
		if errors.Is(err, ai.ErrUnavailable) {
			return BrowserRecoveryAdvice{}, fmt.Errorf("暂无可用 AI 连接，请在 AI 设置中检查默认连接: %w", ai.ErrUnavailable)
		}
		return BrowserRecoveryAdvice{}, fmt.Errorf("AI 诊断未能生成，请稍后重试: %w", ai.ErrUpstream)
	}
	advice.Explanation = brief(advice.Explanation, 900)
	advice.Suggestions = slices.DeleteFunc(advice.Suggestions, func(value string) bool { return strings.TrimSpace(value) == "" })
	advice.Suggestions = advice.Suggestions[:min(3, len(advice.Suggestions))]
	for i := range advice.Suggestions {
		advice.Suggestions[i] = brief(advice.Suggestions[i], 420)
	}
	if advice.Explanation == "" || len(advice.Suggestions) == 0 {
		return BrowserRecoveryAdvice{}, fmt.Errorf("AI 诊断返回不完整，请重试: %w", ai.ErrUpstream)
	}
	return advice, nil
}
