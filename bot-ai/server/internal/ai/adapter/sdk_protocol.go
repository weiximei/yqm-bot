package adapter

import (
	"bufio"
	"context"
	"encoding/json"
	"io"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/localprocess"
)

// sdkFrameKind 限定 Go 与官方 SDK 桥接子进程使用的方向和用途。
type sdkFrameKind string

const (
	// sdkText 是一段公开回复。
	sdkText sdkFrameKind = "text"
	// sdkComplete 表示工具确认正常结束。
	sdkComplete sdkFrameKind = "complete"
	// sdkFailed 表示工具明确失败。
	sdkFailed sdkFrameKind = "failed"
	// sdkSession 是运行实际确认的工具侧身份。
	sdkSession sdkFrameKind = "session"
	// sdkReady 表示桥接进程已经可以接受追加。
	sdkReady sdkFrameKind = "ready"
	// sdkQuestion 是工具向用户提交的问题。
	sdkQuestion sdkFrameKind = "question"
	// sdkAnswer 是针对同一工具问题的用户答复。
	sdkAnswer sdkFrameKind = "answer"
	// sdkSteer 是用户提交的一条追加。
	sdkSteer sdkFrameKind = "steer"
	// sdkSteered 是 SDK 对追加是否已消费的确认。
	sdkSteered sdkFrameKind = "steered"
)

// sdkFrame 是被验证后才应用于当前运行的 SDK 事件。
type sdkFrame struct {
	// Kind 标记原生桥接事件的行为。
	Kind sdkFrameKind `json:"kind"`
	// ID 是桥接进程内部的单次问答地址。
	ID string `json:"id"`
	// Text 是公开的正文增量。
	Text string `json:"text"`
	// Session 是工具确认的实际续接地址。
	Session string `json:"session"`
	// Question 是需要等待用户明确答复的问题。
	Question *ai.NativeQuestion `json:"question"`
	// Accepted 表示当前追加指令已发给对应工具。
	Accepted bool `json:"accepted"`
	// Usage 由支持统计的 SDK 在明确完成时提供。
	Usage *ai.Usage `json:"usage"`
}

// readSDKFrames 有界地解码 SDK 数据，让正文与用户控制响应共享顺序。
func readSDKFrames(ctx context.Context, source io.Reader, output chan<- sdkFrame) {
	defer close(output)
	scanner := bufio.NewScanner(io.LimitReader(source, 10<<20))
	scanner.Buffer(make([]byte, 8192), 1<<20)
	for scanner.Scan() {
		var frame sdkFrame
		if json.Unmarshal(scanner.Bytes(), &frame) != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case output <- frame:
		}
	}
}

// collectSDK 关联当前会话的正文、原生交互和提交确认。
func collectSDK(ctx context.Context, process process.Process, encoder *json.Encoder, run ai.NativeRun, provider ai.Provider, delta func(string) error) (string, error) {
	life, release := context.WithCancel(ctx)
	defer release()
	frames := make(chan sdkFrame, 8)
	go readSDKFrames(life, process.Output, frames)
	var session string
	var steering *ai.NativeInstruction
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case item := <-run.Control.Instructions():
			steering = item
			if err := encoder.Encode(map[string]any{"kind": sdkSteer, "text": item.Text}); err != nil {
				return "", ai.ErrUpstream
			}
		case frame, ok := <-frames:
			if !ok || frame.Kind == sdkFailed {
				if ctx.Err() != nil {
					return "", ctx.Err()
				}
				if run.Resume != "" && session == "" {
					return "", ai.ErrNativeResume
				}
				return "", ai.ErrUpstream
			}
			switch frame.Kind {
			case sdkSession:
				if !ai.ValidNativeID(frame.Session) || (run.Resume != "" && frame.Session != run.Resume) || (session != "" && frame.Session != session) {
					return "", ai.ErrNativeResume
				}
				session = frame.Session
			case sdkReady:
				if run.Control == nil {
					return "", ai.ErrUpstream
				}
				mode := ai.NativeSteerNow
				if provider == ai.ProviderGoogle {
					mode = ai.NativeSteerNext
				}
				if err := run.Control.Ready(mode); err != nil {
					return "", err
				}
			case sdkText:
				if frame.Text != "" {
					if err := delta(frame.Text); err != nil {
						return "", err
					}
				}
			case sdkQuestion:
				if run.Control == nil || frame.ID == "" || len(frame.ID) > 64 || frame.Question == nil {
					return "", ai.ErrUpstream
				}
				answer, err := run.Control.Ask(ctx, *frame.Question)
				if err != nil {
					return "", err
				}
				if err := encoder.Encode(map[string]any{"kind": sdkAnswer, "id": frame.ID, "answer": answer}); err != nil {
					return "", ai.ErrUpstream
				}
			case sdkSteered:
				if run.Control == nil || steering == nil {
					return "", ai.ErrUpstream
				}
				var err error
				if !frame.Accepted {
					err = ai.ErrNativeUnconfirmed
				}
				if err := run.Control.Confirm(steering, err); err != nil {
					return "", err
				}
				steering = nil
			case sdkComplete:
				if run.Scope != "" && (session == "" || frame.Session != session) {
					return "", ai.ErrUpstream
				}
				ai.RecordUsage(ctx, frame.Usage)
				return session, nil
			default:
				return "", ai.ErrUpstream
			}
		}
	}
}
