// Package group 提供 Bot 群聊的分工、排队和调度状态处理。
package group

import "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"

// Finish 更新轮次终态，未完成的下游分工停止等待。
func Finish(dispatch *conversation.GroupDispatch, state conversation.TurnState) {
	for index := range dispatch.Steps {
		step := &dispatch.Steps[index]
		if step.State == conversation.GroupStepWaiting || step.State == conversation.GroupStepQueued || step.State == conversation.GroupStepRunning {
			step.State = conversation.GroupStepCancelled
			step.QueueCause = ""
		}
	}
	switch state {
	case conversation.TurnCompleted:
		dispatch.Phase = conversation.GroupComplete
	case conversation.TurnInterrupted:
		dispatch.Phase = conversation.GroupCancelled
	default:
		if dispatch.Phase != conversation.GroupUnavailable {
			dispatch.Phase = conversation.GroupIncomplete
		}
	}
}

// 用例见 chat.ChatService.StopGroup，持久化终态前调用 Finish。
