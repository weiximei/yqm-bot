package conversation

import (
	"context"
	"testing"
	"time"
)

// TestFeedbackBudget 模拟取消已送达但进程尚未退出的时间段。
func TestFeedbackBudget(t *testing.T) {
	b := NewBudget()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	release, ok := b.TryFeedback(cancel)
	if !ok {
		t.Fatal("无法领取空闲席位")
	}
	if _, ok := b.TryFeedback(cancel); ok {
		t.Fatal("表达占用了第二席")
	}
	for range 3 {
		done, ok := b.TryAcquire()
		if !ok {
			t.Fatal("业务应能领取空闲席")
		}
		defer done()
	}
	waiting := make(chan func(), 1)
	go func() { done, _ := b.Acquire(t.Context()); waiting <- done }()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("没有优先取消表达")
	}
	select {
	case <-waiting:
		t.Fatal("进程仍在回收时提前归还席位")
	default:
	}
	release()
	release()
	select {
	case done := <-waiting:
		done()
	case <-time.After(time.Second):
		t.Fatal("实际退出后未唤醒业务")
	}
	if _, ok := b.TryFeedback(cancel); ok {
		t.Fatal("必须为业务保留一席")
	}
}
