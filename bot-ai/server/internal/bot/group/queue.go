package group

import (
	"context"
	"slices"
	"sync"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// QueueDepth 限制同一 Bot 或群的一个运行任务及等待任务总数。
const QueueDepth = 8

// Queue 为同一身份分配 FIFO 执行权，零值可用。
//
//	var queue group.Queue
//	ready, release, _, err := queue.Enter(memberID)
//	if err == nil {
//		defer release()
//		err = group.Wait(ctx, ready)
//	}
type Queue struct {
	// lock 保护排队顺序和关闭信号。
	lock sync.Mutex
	// places 按身份保存当前执行和等待席位。
	places map[string][]chan struct{}
}

// Enter 预留执行席位。由调用方等待 ready，所有返回路径均须释放 release。
func (q *Queue) Enter(key string) (ready <-chan struct{}, release func(), waiting bool, err error) {
	q.lock.Lock()
	defer q.lock.Unlock()
	line := q.places[key]
	if len(line) >= QueueDepth {
		return nil, nil, false, conversation.ErrBusy
	}
	if q.places == nil {
		q.places = make(map[string][]chan struct{})
	}
	place := make(chan struct{})
	if len(line) == 0 {
		close(place)
	}
	q.places[key] = append(line, place)
	return place, func() { q.leave(key, place) }, len(line) != 0, nil
}

// leave 移除一个席位，将执行权交给仍排队的第一项。
func (q *Queue) leave(key string, place chan struct{}) {
	q.lock.Lock()
	defer q.lock.Unlock()
	line := q.places[key]
	index := slices.Index(line, place)
	if index < 0 {
		return
	}
	line = slices.Delete(line, index, index+1)
	if len(line) == 0 {
		delete(q.places, key)
		return
	}
	q.places[key] = line
	if index == 0 {
		close(line[0])
	}
}

// Wait 等待实际获得执行席位，同时响应取消。
func Wait(ctx context.Context, ready <-chan struct{}) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-ready:
		return ctx.Err()
	}
}
