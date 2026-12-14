package chat

import (
	"context"
	"fmt"
)

// retryPrompt 绑定原始消息与模型上下文的截止位置。
type retryPrompt struct {
	// original 是首次回复的稳定消息地址，连续重试共享这个地址。
	original string
	// text 是原用户消息的正文。
	text string
	// quotedMessageID 是原用户消息主动引用的旧消息，空串表示无引用。
	quotedMessageID string
	// sequence 是原用户消息的会话序号，重试上下文只读取此序号之前的历史。
	sequence int64
}

// retrySource 检查最后一条已结算回复是否仍匹配原始配置，拒绝从错误会话恢复。
func retrySource(ctx context.Context, tx chatTransaction, snapshot chatSnapshot, replyID string, revision int64) (retryPrompt, error) {
	record, err := tx.retryRecord(ctx, snapshot.conversation, replyID)
	if err != nil {
		return retryPrompt{}, err
	}
	if !record.latest || (record.state != TurnFailed && record.state != TurnInterrupted) || record.state != record.replyState {
		return retryPrompt{}, fmt.Errorf("%w: 仅可重试本会话最后一条已结算的失败或中断回复", ErrChatRetry)
	}
	if record.botVersion != revision || record.settingsVersion != snapshot.settingsRevision || record.aiVersion != snapshot.aiSettingsRevision ||
		record.mode != snapshot.model.Mode() || record.model != snapshot.model.Name() {
		return retryPrompt{}, fmt.Errorf("%w: Bot 配置、会话设置、连接方式或模型名已变更", ErrChatRetry)
	}
	return record.prompt, nil
}
