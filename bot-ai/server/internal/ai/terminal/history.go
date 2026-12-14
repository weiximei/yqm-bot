package terminal

import (
	"context"
	"time"

	terminalhistory "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal/history"
)

// collectHistory 独立轮询厂商记录。PTY 退出后完成最后一次同步，再向前端确认结束。
func (job *terminalJob) collectHistory(source *terminalhistory.Transcript, exited <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	defer source.Close()
	ticker := time.NewTicker(450 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-exited:
			job.syncHistory(source, true)
			return
		case <-ticker.C:
			job.syncHistory(source, false)
		}
	}
}

// syncHistory 只在事务确认后通知项目列表刷新。失败时保留已有历史，并允许后续重试。
func (job *terminalJob) syncHistory(source *terminalhistory.Transcript, final bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	changed, err := source.Sync(ctx, final)
	job.mu.Lock()
	defer job.mu.Unlock()
	previous := job.historyStatus
	if changed {
		job.historyRevision++
	}
	switch {
	case err != nil:
		job.historyStatus = terminalhistory.HistoryFailed
	case job.historyRevision != 0:
		job.historyStatus = terminalhistory.HistorySaved
	default:
		job.historyStatus = terminalhistory.HistoryPending
	}
	if changed || previous != job.historyStatus {
		close(job.changed)
		job.changed = make(chan struct{})
	}
}

// HistoryActive 表示拥有该归档会话的终端仍存活。读取保留缓冲不会令已退出终端恢复为等待状态。
func (terminals *Service) HistoryActive(session string) bool {
	_, active := terminals.HistoryActivity(session)
	return active
}

// HistoryActivity 返回当前归档所属进程的原生状态以及进程是否存活。
//
//	activity, active := terminals.HistoryActivity(sessionID)
func (terminals *Service) HistoryActivity(session string) (ProgramActivity, bool) {
	terminals.mu.Lock()
	defer terminals.mu.Unlock()
	for _, job := range terminals.jobs {
		if job.historyID != session {
			continue
		}
		job.mu.Lock()
		active := job.historyStatus != "" && job.pid != 0 && job.state == TerminalRunning
		activity := job.activity
		job.mu.Unlock()
		if active {
			return activity, true
		}
	}
	return ProgramUnknown, false
}
