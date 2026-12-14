package testingworkbench

import (
	"context"
	"errors"
	"testing"
	"time"
)

// receiveLiveTest 限时等待状态变化，失败时避免阻塞整个测试套件。
func receiveLiveTest[T any](t *testing.T, ctx context.Context, values <-chan T) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-ctx.Done():
		t.Fatal("等待实时观察状态超时")
		var empty T
		return empty
	}
}

// TestStreamFramesControlsCapture 覆盖两名同时订阅的观看者和最后离开时的采集清理。
func TestStreamFramesControlsCapture(t *testing.T) {
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	state := newLiveSession()
	run := Run{ID: "observed-run", Batches: []Batch{{Steps: []Step{{Action: Open}}}}}
	service := &Service{live: map[string]*liveSession{run.ID: state}}
	frame := ExecutionUpdate{Frame: &LiveFrame{Width: 390, Height: 844, JPEG: "test-frame"}}
	if err := service.observe(run, frame); err != nil || state.view.Frame != nil {
		t.Fatalf("无人订阅时收到即时画面: %v", err)
	}

	firstCtx, closeFirst := context.WithCancel(ctx)
	defer closeFirst()
	secondCtx, closeSecond := context.WithCancel(ctx)
	defer closeSecond()
	firstViews, secondViews := make(chan LiveView, 4), make(chan LiveView, 4)
	firstDone, secondDone := make(chan error, 1), make(chan error, 1)
	go func() {
		firstDone <- service.StreamFrames(firstCtx, run.ID, func(view LiveView) error {
			firstViews <- view
			return nil
		})
	}()
	if !receiveLiveTest(t, ctx, firstViews).Active || !receiveLiveTest(t, ctx, state.demand) {
		t.Fatal("首位观看者没有启动采集")
	}
	go func() {
		secondDone <- service.StreamFrames(secondCtx, run.ID, func(view LiveView) error {
			secondViews <- view
			return nil
		})
	}()
	if !receiveLiveTest(t, ctx, secondViews).Active {
		t.Fatal("第二位观看者未加入采集")
	}
	if err := service.observe(run, frame); err != nil {
		t.Fatal(err)
	}
	if first, second := receiveLiveTest(t, ctx, firstViews), receiveLiveTest(t, ctx, secondViews); first.Frame == nil || second.Frame != first.Frame {
		t.Fatal("同一轮观察没有共享一份画面")
	}
	closeFirst()
	if err := receiveLiveTest(t, ctx, firstDone); !errors.Is(err, context.Canceled) {
		t.Fatalf("首位观看者断开后订阅未释放: %v", err)
	}
	select {
	case <-state.demand:
		t.Fatal("仍有观看者时改变了采集状态")
	default:
	}
	closeSecond()
	if err := receiveLiveTest(t, ctx, secondDone); !errors.Is(err, context.Canceled) {
		t.Fatalf("最后一位观看者断开后订阅未释放: %v", err)
	}
	if receiveLiveTest(t, ctx, state.demand) || state.view.Frame != nil {
		t.Fatal("最后一位观看者断开后没有释放画面或停止采集")
	}
}
