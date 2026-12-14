package testingworkbench

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// LiveFrame 是本机执行器返回的即时画面。JPEG 只暂存在内存，使用 Base64 传输。
type LiveFrame struct {
	Batch    int       `json:"batch"`    // 画面所属环节下标。
	Index    int       `json:"index"`    // 采集时执行的步骤下标。
	Width    int       `json:"width"`    // 运行视口宽度，单位 CSS px。
	Height   int       `json:"height"`   // 运行视口高度，单位 CSS px。
	JPEG     string    `json:"jpeg"`     // 遮挡可编辑控件后的即时画面。
	Number   uint64    `json:"number"`   // 一轮内递增序号，前端按序号检查更新。
	Captured time.Time `json:"captured"` // Go 接收到图像时的 UTC 时间。
}

// ManualPrompt 是等待人填写的一个步骤，提示中的 ID 绑定到当前运行和步骤。
type ManualPrompt struct {
	ID    string `json:"id"`    // 当前请求的独立身份，用于拒绝迟到或重复提交。
	Batch int    `json:"batch"` // 等待输入的环节。
	Index int    `json:"index"` // 等待输入的步骤。
}

// LiveView 是运行详情可查询的即时状态。历史报告不包含即时画面或人工输入。
type LiveView struct {
	Active       bool          `json:"active"`           // 本轮执行器正在运行。
	FrameVersion uint64        `json:"frameVersion"`     // 更新或清空画面时递增。
	Frame        *LiveFrame    `json:"frame,omitempty"`  // 只有产生新画面时返回。
	Manual       *ManualPrompt `json:"manual,omitempty"` // 正等待人填写时出现。
}

// liveSession 保存一轮的即时状态及执行器私有命令，不进入 Repository。
type liveSession struct {
	view    LiveView           // 最近画面、当前等待项。
	deliver func(string) error // 只投递当前请求的一次输入。
	viewers int                // 当前实时订阅数，由 Service.mu 保护。
	demand  chan bool          // 最新采集需求，容量 1，浏览器驱动消费。
	changed chan struct{}      // 画面更新或运行结束时广播唤醒。
}

// liveDemandKey 将采集需求绑定到当前执行上下文，不参与运行快照序列化。
type liveDemandKey struct{}

// newLiveSession 初始化本轮观察状态，默认没有持续采集需求。
func newLiveSession() *liveSession {
	return &liveSession{view: LiveView{Active: true}, demand: make(chan bool, 1), changed: make(chan struct{})}
}

// LiveFrameDemand 返回执行器应消费的采集开关。脱离正式运行的检查返回 nil。
//
//	select {
//	case enabled := <-testingworkbench.LiveFrameDemand(ctx):
//		applyObservation(enabled)
//	case <-ctx.Done():
//	}
func LiveFrameDemand(ctx context.Context) <-chan bool {
	demand, _ := ctx.Value(liveDemandKey{}).(chan bool)
	return demand
}

// requestFrames 归并尚未消费的采集开关。调用者持有 Service.mu。
func (state *liveSession) requestFrames(enabled bool) {
	select {
	case <-state.demand:
	default:
	}
	state.demand <- enabled
}

// signalFrame 唤醒等待最新画面的订阅方。调用者持有 Service.mu。
func (state *liveSession) signalFrame() {
	close(state.changed)
	state.changed = make(chan struct{})
}

// StreamFrames 在请求存续期间订阅同一运行的最新即时画面。慢客户端跳过中间帧。
// 写入回调始终在锁外执行，运行结束后交付 Active 为 false 的终态。
func (s *Service) StreamFrames(ctx context.Context, id string, emit func(LiveView) error) error {
	s.mu.Lock()
	state := s.live[id]
	if state == nil {
		s.mu.Unlock()
		if _, err := s.Run(ctx, id); err != nil {
			return err
		}
		return emit(LiveView{})
	}
	const maxViewers = 4
	if state.viewers == maxViewers {
		s.mu.Unlock()
		return ErrConflict
	}
	state.viewers++
	if state.viewers == 1 {
		state.requestFrames(true)
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		state.viewers--
		if state.viewers == 0 {
			state.requestFrames(false)
			if state.view.Manual == nil {
				state.clearFrame()
			}
		}
	}()

	version := ^uint64(0) // 首次先通知连接已建立，即使浏览器还没有首帧。
	for ctx.Err() == nil {
		s.mu.Lock()
		view, changed := state.view, state.changed
		if s.live[id] != state {
			view = LiveView{}
		}
		s.mu.Unlock()
		view.Manual = nil // 人工步骤由独立的状态和提交接口处理。
		if !view.Active || version != view.FrameVersion {
			if err := emit(view); err != nil || !view.Active {
				return err
			}
			version = view.FrameVersion
		}
		select {
		case <-changed:
		case <-ctx.Done():
		}
	}
	return ctx.Err()
}

// clearFrame 释放上一个现场并通知观察方。调用者持有 Service.mu。
func (state *liveSession) clearFrame() {
	state.view.FrameVersion++
	state.view.Frame = nil
	state.signalFrame()
}

// Live 返回人工等待状态及当时的静帧，after 为前端已收到的帧序号。
func (s *Service) Live(ctx context.Context, id string, after uint64) (LiveView, error) {
	s.mu.Lock()
	state := s.live[id]
	if state != nil {
		view := state.view
		if view.Manual == nil || (view.Frame != nil && view.Frame.Number <= after) {
			view.Frame = nil
		}
		s.mu.Unlock()
		return view, nil
	}
	s.mu.Unlock()
	_, err := s.Run(ctx, id)
	return LiveView{}, err
}

// SubmitManual 仅向当前人工步骤投递一次输入，不记录或转发到报告。
func (s *Service) SubmitManual(runID, promptID, value string) error {
	value = strings.TrimSpace(value)
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > 64 ||
		strings.ContainsFunc(value, unicode.IsControl) {
		return invalid("请输入有效的手动填写内容")
	}
	s.mu.Lock()
	state := s.live[runID]
	if state == nil || state.view.Manual == nil || state.view.Manual.ID != promptID || state.deliver == nil {
		s.mu.Unlock()
		return ErrConflict
	}
	deliver := state.deliver
	state.view.Manual, state.deliver = nil, nil
	state.clearFrame()
	s.mu.Unlock()
	if err := deliver(value); err != nil {
		return ErrConflict
	}
	return nil
}

// observe 在执行器活跃时接收一帧或待输入通知。这里只更新内存，避免干扰结果持久化。
func (s *Service) observe(run Run, update ExecutionUpdate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.live[run.ID]
	if state == nil {
		return nil
	}
	if update.ClearFrame {
		state.clearFrame()
		return nil
	}
	if frame := update.Frame; frame != nil {
		if state.viewers == 0 && state.view.Manual == nil {
			return nil
		}
		if frame.Batch < 0 || frame.Batch >= len(run.Batches) || frame.Index < 0 ||
			frame.Index >= len(run.Batches[frame.Batch].Steps) || frame.Width < 1 || frame.Width > 1920 ||
			frame.Height < 1 || frame.Height > 1200 || frame.JPEG == "" || len(frame.JPEG) > 280<<10 {
			return nil
		}
		state.view.FrameVersion++
		frame.Number = state.view.FrameVersion
		frame.Captured = time.Now().UTC()
		state.view.Frame = frame
		state.signalFrame()
		return nil
	}
	manual := update.Manual
	if manual == nil || len(manual.ID) != 36 || update.Deliver == nil || manual.Batch < 0 || manual.Batch >= len(run.Batches) ||
		manual.Index < 0 || manual.Index >= len(run.Batches[manual.Batch].Steps) ||
		run.Batches[manual.Batch].Steps[manual.Index].Action != ManualInput {
		return invalid("浏览器返回未知的人工输入步骤")
	}
	state.view.Manual, state.deliver = manual, update.Deliver
	state.clearFrame()
	return nil
}
