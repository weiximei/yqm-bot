// Package toolinstall 管理与模型运行互斥的后台工具安装任务。
package toolinstall

import (
	"context"
	"errors"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/toolrelease"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"github.com/google/uuid"
)

// ToolOperationPhase 是本机安装任务已经达到的阶段。
type ToolOperationPhase string

const (
	// ToolWaiting 表示等待工作台模型轮次结算。
	ToolWaiting ToolOperationPhase = "waiting"
	// ToolRunning 表示已取得维护权，正校验和发布发行包。
	ToolRunning ToolOperationPhase = "running"
	// ToolDone 表示发布完成。
	ToolDone ToolOperationPhase = "done"
	// ToolFailed 表示安装失败或等待超时。
	ToolFailed ToolOperationPhase = "failed"
)

// ToolOperationTarget 是经过接口校验的安装目标。
type ToolOperationTarget struct {
	// Provider 是固定品牌。
	Provider ai.Provider `json:"provider"`
	// Agent 是目录工具身份，品牌安装时为空。
	Agent ai.CatalogID `json:"agent,omitempty"`
	// Name 是稳定目录内的显示名，品牌安装时由 Web 提供文案。
	Name string `json:"name,omitempty"`
	// Guide 是固定目录登记的官方文档，品牌安装时可为空。
	Guide string `json:"guide,omitempty"`
	// Version 是用户已经确认的 CLI 或适配器版本。
	Version string `json:"version"`
	// Component 是本轮授权的组件，缺省为完整安装。
	Component toolrelease.InstallComponent `json:"component,omitempty"`
	// Update 区分用户发起的安装或更新入口。
	Update bool `json:"update"`
}

// ToolOperationResult 是发布后的连接结果。
type ToolOperationResult struct {
	// ProfileID 是已添加连接的身份，未添加时为空。
	ProfileID string `json:"profileId"`
	// Notice 是部分完成时可公开的原因。
	Notice string `json:"notice,omitempty"`
}

// ToolOperation 是后台安装或更新的公开状态。
type ToolOperation struct {
	ToolOperationTarget
	// ID 标识当前进程中的任务。
	ID string `json:"id"`
	// Phase 是当前真实进度。
	Phase ToolOperationPhase `json:"phase"`
	// Result 是成功发布后的可选连接结果。
	Result *ToolOperationResult `json:"result,omitempty"`
	// Error 是可公开的失败原因。
	Error string `json:"error,omitempty"`
	// QueuedAt 是 Go 收到确认的 UTC Unix 毫秒时间。
	QueuedAt int64 `json:"queuedAt"`
	// StartedAt 是实际进入维护的 UTC Unix 毫秒时间，等待中为 0。
	StartedAt int64 `json:"startedAt"`
	// FinishedAt 是终态记录的 UTC Unix 毫秒时间，进行中为 0。
	FinishedAt int64 `json:"finishedAt"`
}

// ToolOperations 保留当前 Go 进程最近一次安装及结果，最多同时执行一项。
// 操作不随浏览器请求断开，服务关闭时取消并等待已登记任务退出。
type ToolOperations struct {
	// budget 与 Bot、Agent 一起协调模型和工具维护。
	budget *conversation.Budget
	// life 在本机服务关闭时取消后台工作。
	life context.Context
	// cancel 关闭 life。
	cancel context.CancelFunc
	// mu 保护任务登记、状态和关闭顺序。
	mu sync.Mutex
	// last 是最近一次已确认的操作，首次操作前为空。
	last *ToolOperation
	// done 在最近一次后台工作结算后关闭。
	done chan struct{}
}

// New 创建与同一模型预算关联的工具维护入口。
//
//	operations := toolinstall.New(budget)
//	defer operations.Close()
func New(budget *conversation.Budget) *ToolOperations {
	life, cancel := context.WithCancel(context.Background())
	return &ToolOperations{budget: budget, life: life, cancel: cancel}
}

// Current 返回最近一次任务快照，尚未提交任何任务时返回 nil。
func (s *ToolOperations) Current() *ToolOperation {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil {
		return nil
	}
	view := *s.last
	return &view
}

// Start 保存明确安装授权，交由 Go 在有界时间内等待并执行。
// install 只接收任务上下文，使用调用方验证过的固定目标和版本。
func (s *ToolOperations) Start(target ToolOperationTarget, install func(context.Context) (ToolOperationResult, error)) (ToolOperation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.life.Err(); err != nil {
		return ToolOperation{}, err
	}
	if s.last != nil && (s.last.Phase == ToolWaiting || s.last.Phase == ToolRunning) {
		if s.last.ToolOperationTarget == target {
			return *s.last, nil
		}
		return ToolOperation{}, toolrelease.ErrInstalling
	}
	now := time.Now().UnixMilli()
	view := ToolOperation{ToolOperationTarget: target, ID: uuid.NewString(), Phase: ToolWaiting, QueuedAt: now}
	release := s.budget.TryMaintenance()
	if release != nil {
		view.Phase, view.StartedAt = ToolRunning, now
	}
	s.last = &view
	s.done = make(chan struct{})
	go s.run(s.done, release, install)
	return view, nil
}

// run 等待实际空闲后执行已确认的维护，不取消现有模型调用。
func (s *ToolOperations) run(done chan struct{}, release func(), install func(context.Context) (ToolOperationResult, error)) {
	defer close(done)
	if release == nil {
		wait, cancel := context.WithTimeout(s.life, 3*time.Minute)
		start, err := s.budget.AcquireMaintenance(wait)
		cancel()
		if err != nil {
			s.finish(ToolOperationResult{}, errors.New("工作台尚未空闲，请等待当前任务结束后重试"))
			return
		}
		release = start
		s.mu.Lock()
		s.last.Phase = ToolRunning
		s.last.StartedAt = time.Now().UnixMilli()
		s.mu.Unlock()
	}
	result, err := func() (ToolOperationResult, error) {
		defer release()
		ctx, cancel := context.WithTimeout(s.life, toolrelease.ToolInstallTimeout)
		defer cancel()
		return install(ctx)
	}()
	s.finish(result, err)
}

// finish 记录成功结果或已整理的错误原因。
func (s *ToolOperations) finish(result ToolOperationResult, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last.FinishedAt = time.Now().UnixMilli()
	if err != nil {
		s.last.Phase = ToolFailed
		s.last.Error = err.Error()
		return
	}
	s.last.Phase = ToolDone
	s.last.Result = &result
}

// Close 取消等待及安装，从而在 SQLite 关闭前回收后台任务。
func (s *ToolOperations) Close() {
	s.mu.Lock()
	s.cancel()
	done := s.done
	s.mu.Unlock()
	if done != nil {
		<-done
	}
}
