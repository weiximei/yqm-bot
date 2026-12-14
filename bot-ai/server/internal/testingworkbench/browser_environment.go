package testingworkbench

import (
	"context"
	"time"
)

// browserEnvironmentJob 供环境检测和报告复用同一次 Chromium 安装和后台验证。
type browserEnvironmentJob struct {
	progress   BrowserRecovery // 由服务锁保护，done 关闭后为稳定终态。
	started    chan struct{}   // 安装器取得专用缓存后关闭，运行前失败时由 installed 唤醒等待者。
	installed  chan struct{}   // 下载及安装结算后关闭，有界面报告随后按原模式复检。
	done       chan struct{}   // 后台空白页验证结算后关闭。
	installErr error           // 安装阶段的结果，installed 关闭后只读。
}

// BrowserEnvironment 返回最新任务快照，当前进程未检测或安装时为空。
//
//	progress, err := service.BrowserEnvironment(ctx)
func (s *Service) BrowserEnvironment(ctx context.Context) (*BrowserRecovery, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.browserEnvironment == nil {
		return nil, nil
	}
	progress := s.browserEnvironment.progress
	return &progress, nil
}

// StartBrowserEnvironment 受理后台空白页检测或 Chromium 安装，同一安装请求复用已有任务。
// 已受理的操作由服务持有，切换设置页或取消请求等待不会中止安装。
//
//	progress, err := service.StartBrowserEnvironment(ctx, testingworkbench.BrowserRecoveryCheck)
func (s *Service) StartBrowserEnvironment(ctx context.Context, action BrowserRecoveryAction) (BrowserRecovery, error) {
	if action != BrowserRecoveryCheck && action != BrowserRecoveryInstall {
		return BrowserRecovery{}, invalid("请选择检测或安装 Chromium")
	}
	maintainer, ok := s.browserRunner().(browserMaintainer)
	if !ok {
		return BrowserRecovery{}, invalid("本机执行器暂不支持浏览器检测")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return BrowserRecovery{}, err
	}
	if s.lifetime.Err() != nil {
		return BrowserRecovery{}, ErrConflict
	}
	if current := s.browserEnvironment; current != nil && recoveryActive(current.progress.Phase) &&
		(current.progress.Action == action || action == BrowserRecoveryCheck) {
		return current.progress, nil
	}
	job := newBrowserEnvironmentJob(action)
	s.launchBrowserEnvironment(job, maintainer)
	return job.progress, nil
}

// activeChromiumInstall 在服务锁内查找可以挂接的安装任务。
func (s *Service) activeChromiumInstall() *browserEnvironmentJob {
	if current := s.browserEnvironment; current != nil &&
		current.progress.Action == BrowserRecoveryInstall && recoveryActive(current.progress.Phase) {
		return current
	}
	return nil
}

// newBrowserEnvironmentJob 创建待受理的任务，环境页始终验证后台 Chromium。
func newBrowserEnvironmentJob(action BrowserRecoveryAction) *browserEnvironmentJob {
	return &browserEnvironmentJob{
		progress: BrowserRecovery{ID: newID(), Action: action, Phase: BrowserRecoveryWaiting, Selection: BrowserChromium},
		started:  make(chan struct{}), installed: make(chan struct{}), done: make(chan struct{}),
	}
}

// launchBrowserEnvironment 在服务锁内发布并启动任务，安装可以取代环境页正在查看的只读检测。
func (s *Service) launchBrowserEnvironment(job *browserEnvironmentJob, maintainer browserMaintainer) {
	s.browserEnvironment = job
	action := job.progress.Action
	s.workers.Go(func() {
		defer close(job.done)
		ctx, cancel := context.WithTimeout(s.lifetime, 8*time.Minute)
		defer cancel()
		if action == BrowserRecoveryInstall {
			job.installErr = maintainer.InstallChromium(ctx, func() {
				s.mu.Lock()
				job.progress.Phase = BrowserRecoveryInstalling
				s.mu.Unlock()
				close(job.started)
			})
		}
		close(job.installed)
		var browser *BrowserRuntime
		err := job.installErr
		if err == nil {
			s.mu.Lock()
			job.progress.Phase = BrowserRecoveryChecking
			s.mu.Unlock()
			browser, err = checkBrowser(ctx, maintainer, BrowserChromium, "")
		}
		s.mu.Lock()
		finishBrowserCheck(&job.progress, browser, err)
		s.mu.Unlock()
	})
}
