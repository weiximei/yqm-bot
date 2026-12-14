package conversation

import (
	"context"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// NativeInputKind 标记浏览器对当前轮次发起的有限操作。
type NativeInputKind string

const (
	// NativeAnswer 回答或跳过一个已公布的问题。
	NativeAnswer NativeInputKind = "answer"
	// NativeSteer 向支持该行为的工具追加指令。
	NativeSteer NativeInputKind = "steer"
)

// NativeInput 是 HTTP 边界传入当前轮次的受控操作。
type NativeInput struct {
	// Kind 选择问答或追加。
	Kind NativeInputKind `json:"kind"`
	// QuestionID 为当前待回答问题的临时标识。
	QuestionID string `json:"questionId,omitempty"`
	// Answer 只用于回答问题。
	Answer *ai.NativeAnswer `json:"answer,omitempty"`
	// Text 只用于追加新指令。
	Text string `json:"text,omitempty"`
}

// Control 查找已受理的原生回复并转交工具控制策略。
func (a *ActiveReplies) Control(ctx context.Context, owner, reply string, input NativeInput) error {
	a.mu.Lock()
	entry, ok := a.entries[activeKey{owner: owner, reply: reply}]
	a.mu.Unlock()
	if !ok {
		return ErrMissing
	}
	if entry.native == nil {
		return ai.ErrNativeInactive
	}
	switch input.Kind {
	case NativeAnswer:
		if input.Answer != nil && ValidID(input.QuestionID) && input.Text == "" {
			return entry.native.Answer(input.QuestionID, *input.Answer)
		}
	case NativeSteer:
		if input.Answer == nil && input.QuestionID == "" {
			return entry.native.Steer(ctx, input.Text)
		}
	}
	return ErrInput
}
