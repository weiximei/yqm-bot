package conversation

import (
	"context"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// FeedbackStart 保存真实轮次使用的身份，仅限本机编排层读取。
type FeedbackStart struct {
	// Provider 已确认的品牌，无协调者留空。
	Provider ai.Provider
	// ConnectionID 命名 UUID，固定连接留空。
	ConnectionID string
	// Revision 是受理时的模型或命名连接版本。
	Revision int64
}

// PendingFeedback 让支持异步协议的浏览器通过事件游标读取已提交的消息。
type PendingFeedback struct {
	// Scope 为真实会话作用域。
	Scope string `json:"conversationId"`
	// ID 为待发消息的稳定身份。
	ID string `json:"messageId"`
	// Cursor 为本轮受理时的十进制高水位。
	Cursor int64 `json:"cursor,string"`
	// Deadline 为候选截止的 Unix 毫秒。
	Deadline int64 `json:"deadlineAt"`
	// State 只在受理时为 pending。
	State FeedbackState `json:"state"`
}

// FeedbackState 是单向发布状态。
type FeedbackState string

const (
	// FeedbackPending 尚未领取。
	FeedbackPending FeedbackState = "pending"
	// FeedbackRunning 已持有调用权。
	FeedbackRunning FeedbackState = "running"
	// FeedbackPublished 已写入消息，终态。
	FeedbackPublished FeedbackState = "published"
	// FeedbackDiscarded 不再展示，终态。
	FeedbackDiscarded FeedbackState = "discarded"
)

// feedbackTime 是服务端传入的单调时钟起点，禁止来自外部时间戳。
type feedbackTime struct{}

// WithFeedback 只在协商成功后对服务托管上下文附加预算起点。
func WithFeedback(ctx context.Context, start time.Time) context.Context {
	if start.IsZero() {
		return ctx
	}
	return context.WithValue(ctx, feedbackTime{}, start)
}

// FeedbackTime 返回完整请求到达时间，零值沿用旧版。
func FeedbackTime(ctx context.Context) time.Time {
	start, _ := ctx.Value(feedbackTime{}).(time.Time)
	return start
}

// TryFeedback 仅在没有业务等待且至少剩两席时原子取得一席。实际退出后调用 release。
//
// release, ok := budget.TryFeedback(cancel)
// if ok { defer release() }
func (b *Budget) TryFeedback(cancel context.CancelFunc) (func(), bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if cancel == nil || b.maintenance || b.waiting > 0 || b.feedback != nil || b.active+b.terminals >= 3 {
		return nil, false
	}
	b.feedback = cancel
	b.active++
	return sync.OnceFunc(func() { b.mu.Lock(); defer b.mu.Unlock(); b.feedback = nil; b.active--; b.notify() }), true
}

// AcquireTurn 维持原先满载即拒绝的行为，仅在反馈占用最后一席时等待实际回收。
func (b *Budget) AcquireTurn(ctx context.Context) (func(), bool) {
	b.mu.Lock()
	release, ok := b.acquireLocked(&b.active)
	wait := !ok && b.feedback != nil
	b.mu.Unlock()
	if !wait {
		return release, ok
	}
	release, err := b.Acquire(ctx)
	return release, err == nil
}
