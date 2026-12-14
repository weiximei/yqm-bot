package toolrelease

import (
	"context"
	"sync"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
	"github.com/google/uuid"
)

// TerminalPreparationPhase 是 Node PTY 准备任务的公开阶段。
type TerminalPreparationPhase string

const (
	TerminalPreparing TerminalPreparationPhase = "preparing" // 正在探测或按需下载、安装和验证。
	TerminalReady     TerminalPreparationPhase = "ready"     // 现有运行时可用或缺项已经补齐。
	TerminalFailed    TerminalPreparationPhase = "failed"    // 准备失败，可在符合原条件时再试。
)

// TerminalPreparationView 是设置页可读的任务状态，不包含本机路径和进程输出。
type TerminalPreparationView struct {
	ID      string                   `json:"id"`                // 自动和手动入口共用的任务标识。
	Phase   TerminalPreparationPhase `json:"phase"`             // 当前阶段，ready 和 failed 为终态。
	Message string                   `json:"message,omitempty"` // 可公开的失败提示，无提示时省略。
}

// terminalPreparation 记录当前进程最近一次准备操作，并为服务退出提供取消边界。
type terminalPreparation struct {
	mu     sync.Mutex   // 保护最新任务、公开状态及关闭标记。
	job    *terminalJob // 当前进程最近一次任务。
	closed bool         // 服务计划关闭后拒绝新任务。
}

// terminalJob 保存终端启动方需要的私有结果。
type terminalJob struct {
	view   TerminalPreparationView // 公开状态，由准备任务的锁保护。
	done   chan struct{}           // 准备完成后关闭，随后可读 result 和 err。
	cancel context.CancelFunc      // 首个调用取消或服务退出时释放准备工作。
	result terminal.Runtime        // 已确认可用的 Node 与模块路径。
	err    error                   // 原有准备失败原因，仅供本机终端流程使用。
}

// PrepareTerminalRuntime 是原生终端的自动准备入口。继续按需检测和补齐，若已有任务则等待同一个结果。
// 自动发起者的取消仍然有效，加入既有任务的调用者可以单独取消等待。
//
//	runtime, err := releases.PrepareTerminalRuntime(ctx)
func (service *ToolReleases) PrepareTerminalRuntime(ctx context.Context) (terminal.Runtime, error) {
	if service == nil {
		return terminal.Runtime{}, terminal.ErrTerminalRuntime
	}
	job, _, err := service.startTerminalPreparation(ctx, false)
	if err != nil {
		return terminal.Runtime{}, err
	}
	select {
	case <-job.done:
		return job.result, job.err
	case <-ctx.Done():
		return terminal.Runtime{}, ctx.Err()
	}
}

// TerminalPreparation 返回最近任务快照，进程内尚未开始检测时为空。
//
//	view := releases.TerminalPreparation()
func (service *ToolReleases) TerminalPreparation() *TerminalPreparationView {
	state := &service.terminalPreparation
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.job == nil {
		return nil
	}
	view := state.job.view
	return &view
}

// StartTerminalPreparation 从设置页受理明确选择的检查和准备。请求断开后由服务继续持有。
//
//	view, err := releases.StartTerminalPreparation(ctx)
func (service *ToolReleases) StartTerminalPreparation(ctx context.Context) (TerminalPreparationView, error) {
	_, view, err := service.startTerminalPreparation(ctx, true)
	return view, err
}

// CloseTerminalPreparation 拒绝新的准备任务，并取消和回收尚未结算的进程。
//
//	defer releases.CloseTerminalPreparation()
func (service *ToolReleases) CloseTerminalPreparation() {
	state := &service.terminalPreparation
	state.mu.Lock()
	state.closed = true
	job := state.job
	state.mu.Unlock()
	if job != nil {
		job.cancel()
		<-job.done
	}
}

// startTerminalPreparation 将自动与手动触发合并到一个本机准备任务。
func (service *ToolReleases) startTerminalPreparation(ctx context.Context, background bool) (*terminalJob, TerminalPreparationView, error) {
	state := &service.terminalPreparation
	state.mu.Lock()
	defer state.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, TerminalPreparationView{}, err
	}
	if state.closed {
		return nil, TerminalPreparationView{}, context.Canceled
	}
	if job := state.job; job != nil && job.view.Phase == TerminalPreparing {
		return job, job.view, nil
	}
	if background {
		ctx = context.WithoutCancel(ctx)
	}
	ctx, cancel := context.WithCancel(ctx)
	view := TerminalPreparationView{ID: uuid.NewString(), Phase: TerminalPreparing}
	job := &terminalJob{view: view, done: make(chan struct{}), cancel: cancel}
	state.job = job
	go func() {
		defer cancel()
		job.result, job.err = service.prepareTerminalRuntime(ctx)
		state.mu.Lock()
		defer state.mu.Unlock()
		job.view.Phase = TerminalReady
		if job.err != nil {
			job.view.Phase = TerminalFailed
			job.view.Message = "终端运行依赖未就绪，请检查本机 Node.js、终端模块配置或网络后重试。"
		}
		close(job.done)
	}()
	return job, view, nil
}
