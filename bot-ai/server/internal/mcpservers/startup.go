package mcpservers

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync"
	"sync/atomic"
)

// startupWorkers 为启动检查保留两个工作者，给用户主动检查留出全局额度。
const startupWorkers = 2

// Overview 是设置列表读取的保存记录与启动状态。
type Overview struct {
	// Servers 是已保存的公开配置和各自最近的检查结果。
	Servers []Server `json:"servers"`
	// StartupChecking 为真时仍有启动检查运行，页面可继续读取状态。
	StartupChecking bool `json:"startupChecking"`
}

// Overview 读取一次列表快照。在确认启动检查完成后再读取数据库，保证最后一轮结果可见。
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	checking := s.startupChecking.Load()
	items, err := s.List(ctx)
	return Overview{Servers: items, StartupChecking: checking}, err
}

// StartStartupChecks 在后台检查已启用的 HTTP 服务。调用方在关闭数据库前取消上下文并等待完成。
// stdio 继续要求用户确认实际启动的程序与参数。
//
//	done := service.StartStartupChecks(ctx)
//	// 关闭服务时取消 ctx，再等待 <-done。
func (s *Service) StartStartupChecks(ctx context.Context) <-chan struct{} {
	s.startupOnce.Do(func() {
		s.startupChecking.Store(true)
		go func() {
			defer close(s.startupDone)
			defer s.startupChecking.Store(false)
			s.checkStartup(ctx)
		}()
	})
	return s.startupDone
}

// checkStartup 用有界工作者遍历启动时符合条件的配置，复用诊断、并发限制和修订保护。
func (s *Service) checkStartup(ctx context.Context) {
	items, err := s.repo.list(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Print("无法读取 MCP 启动检查配置")
		}
		return
	}
	items = slices.DeleteFunc(items, func(item row) bool {
		return !item.Enabled || item.Transport != HTTP
	})
	var queue atomic.Int64
	var failed atomic.Int64
	var workers sync.WaitGroup
	for range min(startupWorkers, len(items)) {
		workers.Go(func() {
			for ctx.Err() == nil {
				index := queue.Add(1) - 1
				if index >= int64(len(items)) {
					return
				}
				item := items[index]
				_, err := s.check(ctx, item.ID, item.Revision, true)
				if err != nil && ctx.Err() == nil &&
					!errors.Is(err, ErrBusy) && !errors.Is(err, ErrMissing) && !errors.Is(err, ErrConflict) {
					failed.Add(1)
				}
			}
		})
	}
	workers.Wait()
	if count := failed.Load(); count > 0 {
		log.Printf("%d 项 MCP 启动检查未能保存结果", count)
	}
}
