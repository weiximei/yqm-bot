// Package orchestration 装配本地对话、受限规划器及领域执行器。服务生命周期由宿主控制。
//
// engine, err := orchestration.New(ctx, repo, legacy, main, library, history, chat, agents, streams)
// if err != nil { return err }
// defer engine.Close()
package orchestration

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/mainbot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/graph"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workflow"
)

// Service 为每个本机数据根维护一位派发所有者。
type Service struct {
	// feedback 管理每条连接的表达快照，旧宿主可不提供。
	feedback *aiprofile.Feedback
	// Repo 提供受控的任务与时间线查询。
	Repo dialogue.Repository
	// main 负责受限文本规划。
	main *mainbot.Service
	// library 校验 Bot 身份。
	library *catalog.Service
	// history 管理原对话。
	history *history.Service
	// chat 执行单聊和群聊。
	chat *chat.ChatService
	// agents 执行 Agent 文字会话。
	agents *agent.Service
	// streams 让原生客户端可接回实际轮次。
	streams *conversation.TurnStreams
	// runtime 限制进程内协作节点。
	runtime *workflow.Runtime
	// ctx 仅由本地服务关闭，不依赖浏览器。
	ctx context.Context
	// cancel 停止领取并结束在途轮次。
	cancel context.CancelFunc
	// mu 保护活动登记和控制意图。
	mu sync.Mutex
	// active 只包含当前进程持有的运行。
	active map[string]*execution
	// work 在数据库释放前等待所有执行协程。
	work sync.WaitGroup
	// wake 将重复唤醒合并到一次补扫。
	wake chan struct{}
	// changed 是可丢失的订阅唤醒，不承载事件正文。
	changed chan struct{}
	// signalMu 保护广播代次。
	signalMu sync.Mutex
}

// execution 持有当次运行的取消句柄。
type execution struct {
	// cancel 取消本运行所有节点。
	cancel context.CancelFunc
}

// New 在开放请求前完成历史接续和上次进程检查点核对。
func New(parent context.Context, repo dialogue.Repository, legacy mainbot.Repository, main *mainbot.Service, library *catalog.Service, history *history.Service, chat *chat.ChatService, agents *agent.Service, streams *conversation.TurnStreams) (*Service, error) {
	ctx, cancel := context.WithCancel(parent)
	s := &Service{Repo: repo, main: main, library: library, history: history, chat: chat, agents: agents, streams: streams, runtime: workflow.New(), ctx: ctx, cancel: cancel, active: map[string]*execution{}, wake: make(chan struct{}, 1), changed: make(chan struct{})}
	if err := s.restore(ctx, legacy); err != nil {
		cancel()
		return nil, err
	}
	if chat != nil {
		s.feedback = chat.Feedback()
	}
	if err := s.recoverFeedback(); err != nil {
		cancel()
		return nil, err
	}
	s.work.Go(s.schedule)
	if s.feedback != nil {
		s.work.Go(func() { s.feedback.Preload(ctx) })
		s.work.Go(s.coordinate)
	}
	s.notify()
	return s, nil
}

// Close 停止调度并等待后台写入完成。
func (s *Service) Close() { s.cancel(); s.work.Wait() }

// Changed 获取当前广播代次，读库之前调用以免遗漏并发提交。
func (s *Service) Changed() <-chan struct{} {
	s.signalMu.Lock()
	defer s.signalMu.Unlock()
	return s.changed
}

// notify 提交后广播，不阻塞慢读者。
func (s *Service) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
	s.NotifyMessages()
}

// NotifyMessages 在外部日程事务提交后唤醒时间线读者，不触发任务调度。
func (s *Service) NotifyMessages() {
	s.signalMu.Lock()
	close(s.changed)
	s.changed = make(chan struct{})
	s.signalMu.Unlock()
}

// schedule 活动达到上限时保留持久队列，空闲或补扫时按受理顺序启动。
func (s *Service) schedule() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-s.wake:
		case <-ticker.C:
		}
		records, err := s.Repo.ReadyIDs(s.ctx)
		if err != nil {
			if s.ctx.Err() == nil {
				log.Printf("读取协作队列失败: %v", err)
			}
			continue
		}
		for _, id := range records {
			s.mu.Lock()
			if len(s.active) >= 8 {
				s.mu.Unlock()
				break
			}
			if s.active[id] != nil {
				s.mu.Unlock()
				continue
			}
			ctx, cancel := context.WithCancel(s.ctx)
			current := &execution{cancel: cancel}
			s.active[id] = current
			s.mu.Unlock()
			s.work.Go(func() {
				failed := false
				defer func() {
					cancel()
					s.mu.Lock()
					delete(s.active, id)
					s.mu.Unlock()
					if !failed {
						s.notify()
					}
				}()
				if err := s.drive(ctx, id); err != nil && s.ctx.Err() == nil && !errors.Is(err, context.Canceled) {
					failed = true
					log.Printf("协作任务结算异常: %v", err)
				}
			})
		}
	}
}

// update 在事务内重读当前运行。迟到回执不能推进其他运行。
func (s *Service) update(ctx context.Context, id, run string, change func(*dialogue.Writer, *task.Record) error) error {
	err := s.Repo.Write(ctx, func(w *dialogue.Writer) error {
		r, err := w.Task(id)
		if err != nil {
			return err
		}
		if r.RunID != run || !r.Live() {
			return task.ErrConflict
		}
		if err := change(w, &r); err != nil {
			return err
		}
		return w.Save(&r)
	})
	if err == nil {
		s.notify()
	}
	return err
}

// restore 对没有运行证据的旧记录保留历史，对已发出的外部动作先读回真实结果。
func (s *Service) restore(ctx context.Context, legacy mainbot.Repository) error {
	for {
		batch, err := legacy.Legacy(ctx)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			break
		}
		for _, r := range batch {
			r.Scope = dialogue.Main
			r.Title = short(r.Request.Text, 80)
			digest, err := dialogue.Fingerprint(r.Request)
			if err != nil {
				return err
			}
			_, _, err = s.Repo.Accept(ctx, r.Scope, r.ID, digest, func(w *dialogue.Writer, out *dialogue.Result) error {
				if err := w.Add(dialogue.Message{ID: r.ID, Scope: r.Scope, TaskID: r.ID, Kind: dialogue.User, At: r.At, Text: r.Request.Text}, out); err != nil {
					return err
				}
				if r.Summary != "" {
					if err := w.Add(reply(r, dialogue.Final, r.Summary, r.RunID+":final"), out); err != nil {
						return err
					}
				}
				if err := w.Save(&r); err != nil {
					return err
				}
				out.Task = &r.View
				return nil
			})
			if err != nil {
				return err
			}
		}
	}
	records, err := s.Repo.Active(ctx, "")
	if err != nil {
		return err
	}
	for _, r := range records {
		if r.Phase == task.Waiting && (r.Reason == task.Material || r.Reason == task.TargetRequired) {
			continue
		}
		uncertain := false
		original := append([]task.Step(nil), r.Steps...)
		for i, step := range r.Steps {
			if step.Phase != task.Running && step.Phase != task.Waiting {
				continue
			}
			restored, ok := s.lookup(ctx, step)
			if !ok {
				restored.Phase = task.Unknown
				uncertain = true
			}
			r.Steps[i] = restored
		}
		switch {
		case uncertain:
			r.Phase, r.Reason, r.Summary = task.Unknown, task.Receipt, "上次执行的结果尚未确认，请核对原对话。"
		case r.Direct:
			r.Phase = r.Steps[0].Phase
			r.Summary = r.Steps[0].Result
		case r.StopIntent:
			r.Phase = task.Stopping
		case r.Phase == task.Pausing || r.Phase == task.Paused:
			r.Phase = task.Paused
		default:
			r.Phase = task.Queued
		}
		if err := s.Repo.Write(ctx, func(w *dialogue.Writer) error {
			if err := closePending(w, &r); err != nil {
				return err
			}
			for i, step := range original {
				if step.Phase != task.Running && step.Phase != task.Waiting {
					continue
				}
				if step.Question != "" {
					if err := w.Question(r, step, false); err != nil {
						return err
					}
					r.Steps[i].Question = ""
				}
				phase := graph.Unknown
				switch r.Steps[i].Phase {
				case task.Succeeded:
					phase = graph.Succeeded
				case task.Failed:
					phase = graph.Failed
				case task.Cancelled:
					phase = graph.Cancelled
				}
				if err := w.Node(r, r.Steps[i], phase); err != nil {
					return err
				}
			}
			if r.Direct && !uncertain && r.Summary != "" {
				m := reply(r, dialogue.Final, r.Summary, r.RunID+":final")
				m.Speaker = r.Steps[0].TargetName
				if err := w.Add(m, nil); err != nil {
					return err
				}
			}
			return w.Save(&r)
		}); err != nil {
			return err
		}
	}
	return nil
}
