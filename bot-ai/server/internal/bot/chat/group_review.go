package chat

import (
	"context"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/group"
)

// groupReviewLimit 区分步骤执行期限与额外核对的有限资源等待及模型时长。
const groupReviewLimit = 20 * time.Second

// reviewGroupDelivery 在所有步骤已保存后检查公开结果是否满足用户目标。
func (chat *ChatService) reviewGroupDelivery(ctx context.Context, snapshot chatSnapshot, results []group.Result) (TurnState, error) {
	last := snapshot.replies[len(snapshot.replies)-1]
	reviewer, ok := last.model.(ai.DeliveryReviewer)
	if !ok {
		snapshot.dispatch.Reason = "分工步骤已完成，当前连接无法执行独立交付复核。"
		return TurnCompleted, nil
	}
	check, cancel := context.WithTimeout(ctx, groupReviewLimit)
	defer cancel()
	verdict, err := chat.checkGroupDelivery(check, reviewer, last, snapshot, results)
	if ctx.Err() != nil {
		return TurnInterrupted, ctx.Err()
	}
	if err == nil && verdict == group.Complete {
		return TurnCompleted, nil
	}
	if verdict == group.Incomplete {
		snapshot.dispatch.Reason = "交付结果尚未满足本轮要求，已有结果已保留。"
	} else {
		snapshot.dispatch.Reason = "本轮交付暂未核对成功，已有结果已保留。"
	}
	return TurnFailed, nil
}

// checkGroupDelivery 使用同一成员的执行席位和已有连接，只将目标、分工和已保存的正文带入核对。
func (chat *ChatService) checkGroupDelivery(ctx context.Context, reviewer ai.DeliveryReviewer, last chatReply, snapshot chatSnapshot, results []group.Result) (group.Verdict, error) {
	budget, err := chat.budget.Acquire(ctx)
	if err != nil {
		return "", err
	}
	defer budget()
	ready, release, _, err := chat.memberWork.Enter(last.Speaker.ID)
	if err != nil {
		return "", err
	}
	defer release()
	if err := group.Wait(ctx, ready); err != nil {
		return "", err
	}
	goal := snapshot.messages[len(snapshot.messages)-1].Body
	var citation string
	if snapshot.quotedMessageID != "" {
		citation = snapshot.messages[len(snapshot.messages)-2].Body
	}
	if snapshot.source.retryOf != "" {
		goal = snapshot.dispatch.Steps[0].Task
	}
	return group.Review(ctx, reviewer, goal, citation, snapshot.dispatch.Steps, results)
}
