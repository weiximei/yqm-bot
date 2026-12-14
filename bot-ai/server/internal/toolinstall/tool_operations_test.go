package toolinstall

import (
	"context"
	"errors"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/toolrelease"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// TestToolOperationWaitsForSharedBudget 验证活跃请求正常结束，再执行互斥维护并结算。
func TestToolOperationWaitsForSharedBudget(t *testing.T) {
	budget := conversation.NewBudget()
	operations := New(budget)
	t.Cleanup(operations.Close)
	running, ok := budget.TryAcquire()
	if !ok {
		t.Fatal("无法领取初始模型额度")
	}
	defer func() {
		if running != nil {
			running()
		}
	}()
	started, finish := make(chan struct{}), make(chan struct{})
	target := ToolOperationTarget{Provider: ai.ProviderClaude, Version: "2.1.5", Update: true}
	install := func(ctx context.Context) (ToolOperationResult, error) {
		close(started)
		select {
		case <-finish:
			return ToolOperationResult{ProfileID: "test-connection"}, nil
		case <-ctx.Done():
			return ToolOperationResult{}, ctx.Err()
		}
	}
	view, err := operations.Start(target, install)
	if err != nil || view.Phase != ToolWaiting || view.StartedAt != 0 {
		t.Fatalf("运行中的会话应使更新排队，得到 %+v，%v", view, err)
	}
	if again, err := operations.Start(target, install); err != nil || again.ID != view.ID {
		t.Fatalf("重复提交应返回已有任务，得到 %+v，%v", again, err)
	}
	if _, err := operations.Start(ToolOperationTarget{Provider: ai.ProviderCodex}, install); !errors.Is(err, toolrelease.ErrInstalling) {
		t.Fatalf("第二个目标应拒绝，得到 %v", err)
	}
	running()
	running = nil
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("模型结束后维护没有启动")
	}
	if release, ok := budget.TryAcquire(); ok {
		release()
		t.Fatal("工具维护与模型执行同时占用额度")
	}
	if current := operations.Current(); current.ID != view.ID || current.Phase != ToolRunning {
		t.Fatalf("重查应返回同一运行任务，得到 %+v", current)
	}
	close(finish)
	select {
	case <-operations.done:
	case <-time.After(time.Second):
		t.Fatal("维护没有结算")
	}
	current := operations.Current()
	if current.Phase != ToolDone || current.Result.ProfileID != "test-connection" ||
		current.StartedAt < current.QueuedAt || current.FinishedAt < current.StartedAt {
		t.Fatalf("任务终态或日志错误：%+v", current)
	}
	if release, ok := budget.TryAcquire(); !ok {
		t.Fatal("任务结算后模型额度未恢复")
	} else {
		release()
	}
}
