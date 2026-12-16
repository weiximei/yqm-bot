package mcpservers

import (
	"context"
	"time"
)

// maxConcurrentChecks 是跨启动检查和手动请求共用的服务并发上限。
const maxConcurrentChecks = 4

// checkRun 记录一份配置的在途检查，结束后通过 done 发布结果。
type checkRun struct {
	// revision 是检查针对的已保存修订。
	revision int64
	// startup 表示连接由启动检查持有，等待它的浏览器可以独立取消。
	startup bool
	// done 在 server 和 err 写入后关闭。
	done chan struct{}
	// server 包含已经持久化的公开检查结果。
	server Server
	// err 是本轮请求或持久化失败，无错误时为空。
	err error
}

// Probe 手动握手并读取工具清单。若启动检查正在处理同一版本，等待其结果。
// 等待方取消时，启动检查继续由本机服务管理。
func (s *Service) Probe(ctx context.Context, id string, revision int64) (Server, error) {
	return s.check(ctx, id, revision, false)
}

// check 按服务器互斥分配检查额度，并发布结果给等待同一版本的手动请求。
func (s *Service) check(ctx context.Context, id string, revision int64, startup bool) (result Server, err error) {
	s.checkMu.Lock()
	if active := s.checks[id]; active != nil {
		s.checkMu.Unlock()
		if startup || !active.startup || active.revision != revision {
			return Server{}, ErrBusy
		}
		select {
		case <-ctx.Done():
			return Server{}, ctx.Err()
		case <-active.done:
			return active.server, active.err
		}
	}
	if len(s.checks) >= maxConcurrentChecks {
		s.checkMu.Unlock()
		return Server{}, ErrBusy
	}
	run := &checkRun{revision: revision, startup: startup, done: make(chan struct{})}
	s.checks[id] = run
	s.checkMu.Unlock()
	defer func() {
		s.checkMu.Lock()
		run.server, run.err = result, err
		close(run.done)
		delete(s.checks, id)
		s.checkMu.Unlock()
	}()
	return s.probeRevision(ctx, id, revision)
}

// probeRevision 校验修订、连接服务器并保存检查快照。等待网络或进程时不持有数据库事务。
func (s *Service) probeRevision(ctx context.Context, id string, revision int64) (Server, error) {
	item, err := s.repo.get(ctx, id)
	if err != nil {
		return Server{}, err
	}
	if item.Revision != revision {
		return Server{}, ErrConflict
	}
	if item.Transport == Builtin {
		return s.public(item)
	}
	secrets, err := s.open(item)
	if err != nil {
		return Server{}, err
	}
	probeCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	check := probe(probeCtx, item.Config, secrets)
	if check.State != Available && item.Check != nil {
		check.Tools, check.Truncated = item.Check.Tools, item.Check.Truncated
	}
	if ctx.Err() != nil {
		return Server{}, ctx.Err()
	}
	if err := s.Gate.Change(id, func() error { return s.repo.saveCheck(ctx, id, revision, check) }); err != nil {
		return Server{}, err
	}
	item.Check = &check
	item.SecretNames = names(secrets)
	return item.Server, nil
}
