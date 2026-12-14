package conversation

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// TestTurnStreamContinuesAfterReaderLeaves 验证客户端取消与执行取消相互独立。
func TestTurnStreamContinuesAfterReaderLeaves(t *testing.T) {
	streams := NewTurnStreams(t.Context())
	t.Cleanup(streams.Close)
	key := StreamKey{Scope: StreamAgent, Owner: uuid.NewString(), ID: uuid.NewString()}
	advance := make(chan struct{})
	stream, err := streams.Start(key, func(run context.Context, out *TurnStream) error {
		out.Push([]byte("started\n"))
		select {
		case <-run.Done():
			return run.Err()
		case <-advance:
			out.Push([]byte("finished\n"))
			return nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	reader, cancel := context.WithCancel(t.Context())
	if frame, err := stream.Read(reader, 0); err != nil || string(frame) != "started\n" {
		t.Fatalf("初次订阅: %q (%v)", frame, err)
	}
	cancel()
	if _, err := stream.Read(reader, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("关闭客户端后应只取消该读者: %v", err)
	}
	reconnected := streams.Find(key)
	if reconnected != stream {
		t.Fatal("原轮次应能继续发现")
	}
	if _, err := streams.Start(key, nil); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("重复提交应被拒绝: %v", err)
	}
	close(advance)
	for cursor, want := range []string{"started\n", "finished\n"} {
		if frame, err := reconnected.Read(t.Context(), cursor); err != nil || string(frame) != want {
			t.Fatalf("续接 %d: %q (%v)", cursor, frame, err)
		}
	}
}
