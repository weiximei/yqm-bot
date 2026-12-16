package gateway

import (
	"context"
	"database/sql"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"github.com/google/uuid"
	"sync"
	"time"
)

// ErrRefused 表示策略、许可或用户决定未通过。
var ErrRefused = errors.New("本次操作未获许可")

// Service 串行化策略提交和最终登记，网络和用户确认均在锁外等待。
type Service struct {
	// closing 阻止停机后创建许可和新登记。
	closing bool
	// workers 确保终态写入先于本地库关闭。
	workers sync.WaitGroup
	// repo 管理持久化记录。
	repo repository
	// mu 保护活动许可、确认单及策略提交边界。
	mu sync.Mutex
	// active 按尝试和服务分配独立许可。
	active map[string]lease
	// pending 仅保留正在等待用户操作的内存数据。
	pending map[string]pending
	// slots 限制全局并发。
	slots chan struct{}
}

// lease 在修订变化时立即取消。
type lease struct {
	// server 为配置主键。
	server string
	// stop 同时终止审批和上游请求。
	stop context.CancelFunc
}

// New 复用已迁移的本地数据库，调用前需执行 Recover。
func New(db *sql.DB) *Service {
	return &Service{repo: repository{db}, active: map[string]lease{}, pending: map[string]pending{}, slots: make(chan struct{}, 8)}
}

// Recover 仅在启动时执行，不重放失联请求。
func (s *Service) Recover(ctx context.Context) error { return s.repo.recover(ctx) }

// Change 在保存成功返回前作废受影响许可，不在审批期间持锁。
func (s *Service) Change(id string, save func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := save(); err != nil {
		return err
	}
	for _, a := range s.active {
		if a.server == id {
			a.stop()
		}
	}
	return nil
}

// Active 返回受影响的活动许可数。
func (s *Service) Active(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, a := range s.active {
		if a.server == id {
			n++
		}
	}
	return n
}

// Question 只在同源确认窗口可见，关闭后清除。
type Question struct {
	Record
	// Text 为候选摘要或待核对的调用参数，不写入流水。
	Text string `json:"text"`
	// Share 区分用户编辑分享与一次性调用许可。
	Share bool `json:"share"`
	// Relay 表示还会进入同轮后续成员的提示，沿用群结果的六千字上限。
	Relay bool `json:"relay"`
	// Audience 明确候选汇总进入的公共上下文。
	Audience string `json:"audience"`
}

// Decision 只能消费一次，调用时不允许改写实参。
type Decision struct {
	// Allow 表示用户明确同意，默认拒绝。
	Allow bool `json:"allow"`
	// Text 仅分享时使用，必须为用户确认的正文。
	Text string `json:"text"`
}

// pending 将唯一请求绑定到内存中的确认通道。
type pending struct {
	// question 为只读展示快照。
	question Question
	// reply 只接受一次结果。
	reply chan Decision
}

// Questions 返回本机用户的未决操作，不落盘。
func (s *Service) Questions() []Question {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Question{}
	for _, p := range s.pending {
		out = append(out, p.question)
	}
	return out
}

// Decide 原子消费确认 ID，两窗口同时提交仅一次有效。
func (s *Service) Decide(id string, d Decision) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pending[id]
	if !ok || len(d.Text) > 256<<10 || p.question.Relay && len([]rune(d.Text)) > 6000 || !p.question.Share && d.Text != "" {
		return false
	}
	delete(s.pending, id)
	p.reply <- d
	return true
}

// Ask 等待确认，拒绝、超时和取消均不交付。
func (s *Service) Ask(ctx context.Context, q Question) (string, error) {
	if len(q.Text) > 256<<10 {
		return "", ErrRefused
	}
	q.ID = uuid.NewString()
	p := pending{q, make(chan Decision, 1)}
	s.mu.Lock()
	s.pending[q.ID] = p
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.pending, q.ID); s.mu.Unlock() }()
	select {
	case d := <-p.reply:
		if d.Allow && ctx.Err() == nil {
			return d.Text, nil
		}
	case <-ctx.Done():
	case <-time.After(2 * time.Minute):
	}
	return "", ErrRefused
}

// Attempt 限制同轮不同服务的合计并发。
type Attempt struct {
	// ID 不可跨轮次复用。
	ID string
	// slots 共用两项额度。
	slots chan struct{}
}

// NewAttempt 为单一执行者准备一次执行预算。
func NewAttempt() *Attempt { return &Attempt{uuid.NewString(), make(chan struct{}, 2)} }

// Handle 在转发前复核范围、参数和声明；commit 必须恰在调用上游之前执行。
type Handle func(ctx context.Context, name string, args map[string]any, commit func() error) (any, bool, error)

// invoke 用持久化状态区分尚未转发、已发送和不确定结果。
func (s *Service) invoke(ctx context.Context, a *Attempt, r Record, name string, args map[string]any, raw string, rule policy.Rule, handle Handle) (any, error) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return nil, ErrRefused
	}
	select {
	case a.slots <- struct{}{}:
		defer func() { <-a.slots }()
	default:
		return nil, ErrRefused
	}
	s.mu.Lock()
	if s.closing || ctx.Err() != nil {
		s.mu.Unlock()
		return nil, ErrRefused
	}
	s.workers.Add(1)
	s.mu.Unlock()
	defer s.workers.Done()
	// 未知名称可能是任意外部文本，不作为工具名写入历史。
	label := name
	if rule.Digest == "" {
		label = "未授权工具"
	}
	r.ID, r.Tools, r.Phase = uuid.NewString(), []string{label}, Pending
	if err := insert(ctx, s.repo.db, r); err != nil {
		return nil, err
	}
	from, to := Pending, Denied
	var value any
	var err error
	if rule.Digest != "" {
		if !rule.ReadOnly {
			_, err = s.Ask(ctx, Question{Record: r, Text: raw})
		}
		if err == nil {
			upstream, cancel := context.WithTimeout(ctx, 60*time.Second)
			defer cancel()
			var failed bool
			value, failed, err = handle(context.WithValue(upstream, callKey{}, r.ID), name, args, func() error {
				s.mu.Lock()
				defer s.mu.Unlock()
				if upstream.Err() != nil || from != Pending {
					return ErrRefused
				}
				if e := s.repo.advance(upstream, r.ID, Pending, Running); e != nil {
					return e
				}
				from = Running
				return nil
			})
			if from == Running {
				switch {
				case err != nil:
					to = Unknown
				case failed:
					to = Failed
				default:
					to = Succeeded
				}
			}
		}
	}
	if from == Pending && ctx.Err() != nil {
		to = Cancelled
	}
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if e := s.repo.advance(save, r.ID, from, to); e != nil {
		return nil, e
	}
	if to != Succeeded && to != Failed {
		return nil, ErrRefused
	}
	return value, nil
}

// Close 在轮次停止后取消残留代理并等候调用写回，不再接受新请求。
func (s *Service) Close() {
	s.mu.Lock()
	s.closing = true
	for _, a := range s.active {
		a.stop()
	}
	s.mu.Unlock()
	s.workers.Wait()
}

// callKey 将调用流水传给内置处理器，不接受工具参数中的身份。
type callKey struct{}

// CallID 返回当前受管调用的审计身份，未经过网关时为空。
func CallID(ctx context.Context) string { id, _ := ctx.Value(callKey{}).(string); return id }
