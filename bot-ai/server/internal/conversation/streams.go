package conversation

import (
	"context"
	"errors"
	"sync"
)

// StreamScope 区分 Bot 对话与独立 Agent 的相同会话标识。
type StreamScope string

const (
	// StreamBot 使用 Bot 或群身份管理轮次。
	StreamBot StreamScope = "bot"
	// StreamAgent 使用 Agent 会话身份管理轮次。
	StreamAgent StreamScope = "agent"
	// StreamSkill 区分独立的个人 Skill 创建任务。
	StreamSkill StreamScope = "skill"
	// StreamMainBot 登记内置主 Bot 的服务周期任务。
	StreamMainBot StreamScope = "main-bot"
)

// StreamKey 是本次受理和只读订阅所使用的稳定身份。
type StreamKey struct {
	// Scope 是有独立领域服务的对话类型。
	Scope StreamScope `json:"scope"`
	// Owner 是 Bot、群或 Agent 会话的 UUID。
	Owner string `json:"owner"`
	// ID 是用户提交时分配的轮次 UUID。
	ID string `json:"id"`
}

const (
	// activeStreamsLimit 限制已受理及等待受理的总轮次。
	activeStreamsLimit = 32
	// replayLimit 为每轮保留的 NDJSON 数据上限，单位字节。
	replayLimit = 8 << 20
	// replayFrameLimit 避免大量微小事件占用额外内存。
	replayFrameLimit = 8192
)

// ErrReplayExpired 表示读取方已落后于服务保存的流窗口。
var ErrReplayExpired = errors.New("实时流已超出回放范围，请查看会话记录")

// TurnStreams 持有与 Go Server 同生命周期的对话轮次。浏览器读取中断不影响执行。
type TurnStreams struct {
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
	active map[StreamKey]*TurnStream
	work   sync.WaitGroup
}

// NewTurnStreams 建立一个服务周期内的有界轮次集合。接入后在关闭数据库前调用 Close。
//
//	streams := conversation.NewTurnStreams(ctx)
//	defer streams.Close()
func NewTurnStreams(ctx context.Context) *TurnStreams {
	child, cancel := context.WithCancel(ctx)
	return &TurnStreams{ctx: child, cancel: cancel, active: make(map[StreamKey]*TurnStream)}
}

// Start 登记新轮次并在 Go Server 上下文中执行。相同身份的重复提交不会重新执行。
func (streams *TurnStreams) Start(key StreamKey, run func(context.Context, *TurnStream) error) (*TurnStream, error) {
	streams.mu.Lock()
	defer streams.mu.Unlock()
	if err := streams.ctx.Err(); err != nil {
		return nil, err
	}
	if !ValidID(key.Owner) || !ValidID(key.ID) {
		return nil, ErrInput
	}
	if streams.active[key] != nil {
		return nil, ErrDuplicate
	}
	if len(streams.active) >= activeStreamsLimit {
		return nil, ErrBusy
	}
	stream := &TurnStream{changed: make(chan struct{})}
	streams.active[key] = stream
	streams.work.Go(func() {
		stream.finish(run(streams.ctx, stream))
		streams.mu.Lock()
		delete(streams.active, key)
		streams.mu.Unlock()
	})
	return stream, nil
}

// Active 返回指定领域仍由服务持有的轮次标识。
func (streams *TurnStreams) Active(scope StreamScope) []StreamKey {
	streams.mu.Lock()
	defer streams.mu.Unlock()
	keys := make([]StreamKey, 0, len(streams.active))
	for key := range streams.active {
		if key.Scope == scope {
			keys = append(keys, key)
		}
	}
	return keys
}

// Find 只查找现有轮次，终态从原有持久化会话接口读回。
func (streams *TurnStreams) Find(key StreamKey) *TurnStream {
	streams.mu.Lock()
	defer streams.mu.Unlock()
	return streams.active[key]
}

// Close 取消执行并等待终态写入完成。关闭后新请求不能再登记轮次。
func (streams *TurnStreams) Close() {
	streams.mu.Lock()
	streams.cancel()
	streams.mu.Unlock()
	streams.work.Wait()
}

// TurnStream 保存有界的连续事件，同一轮可被多个窗口独立读取。
type TurnStream struct {
	mu      sync.Mutex
	frames  [][]byte
	base    int
	size    int
	changed chan struct{}
	done    bool
	err     error
}

// Push 追加编码后的事件并唤醒读者，慢客户端不会阻塞执行。
func (stream *TurnStream) Push(frame []byte) {
	stream.mu.Lock()
	defer stream.mu.Unlock()
	stream.frames = append(stream.frames, frame)
	stream.size += len(frame)
	for stream.size > replayLimit || len(stream.frames) > replayFrameLimit {
		stream.size -= len(stream.frames[0])
		stream.frames[0] = nil
		stream.frames = stream.frames[1:]
		stream.base++
	}
	close(stream.changed)
	stream.changed = make(chan struct{})
}

// Read 等待指定序号的事件、结算或客户端取消。序号从零起，读者自行维护。
func (stream *TurnStream) Read(ctx context.Context, cursor int) ([]byte, error) {
	for ctx.Err() == nil {
		stream.mu.Lock()
		if cursor < stream.base {
			stream.mu.Unlock()
			return nil, ErrReplayExpired
		}
		if index := cursor - stream.base; index < len(stream.frames) {
			frame := stream.frames[index]
			stream.mu.Unlock()
			return frame, nil
		}
		if stream.done {
			err := stream.err
			stream.mu.Unlock()
			return nil, err
		}
		changed := stream.changed
		stream.mu.Unlock()
		select {
		case <-changed:
		case <-ctx.Done():
		}
	}
	return nil, ctx.Err()
}

// finish 发布最后一次唤醒并冻结已交付的事件和终止原因。
func (stream *TurnStream) finish(err error) {
	stream.mu.Lock()
	defer stream.mu.Unlock()
	stream.done, stream.err = true, err
	close(stream.changed)
}
