package chat

import (
	"context"
	"errors"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/group"
	chatsettings "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/settings"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/chatresources"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/graph"
)

// selectedResponders 校验受众与指定成员的输入格式。全员由 SQLite 事务展开。
func selectedResponders(input TurnInput) ([]string, error) {
	switch input.Audience {
	case ChatAudienceAll, ChatAudienceAuto:
		if input.MemberID != "" || input.MemberIDs != nil {
			return nil, fmt.Errorf("%w: 群自动分配或 @全员不能与指定成员同时使用", bot.ErrInput)
		}
		return nil, nil
	case "":
	default:
		return nil, fmt.Errorf("%w: 未知的群聊受众", bot.ErrInput)
	}
	targets := input.MemberIDs
	if input.MemberID != "" {
		if len(targets) != 0 {
			return nil, fmt.Errorf("%w: 只能使用一种成员选择格式", bot.ErrInput)
		}
		targets = []string{input.MemberID}
	}
	if err := validateResponderIDs(targets); err != nil {
		return nil, err
	}
	return targets, nil
}

// validateResponderIDs 限制回复者数量，并检查每位成员的身份有效且唯一。
func validateResponderIDs(ids []string) error {
	if len(ids) > bot.MaxGroupMembers {
		return fmt.Errorf("%w: @ 成员超出群聊人数上限", bot.ErrInput)
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !conversation.ValidID(id) || seen[id] {
			return fmt.Errorf("%w: @ 成员身份无效或重复", bot.ErrInput)
		}
		seen[id] = true
	}
	return nil
}

// StopReply 请求停止指定 Bot 会话的一条活动回复，终态由 Send 保存后在原流返回。
// 回复已结束、尚未开始或归属不匹配时返回 ErrMissing。
//
//	// replyID 使用原流 started 或 replyStarted 确认的回复地址。
//	err := chat.StopReply(botID, replyID)
func (chat *ChatService) StopReply(botID, replyID string) error {
	if !conversation.ValidID(botID) {
		return bot.ErrMissing
	}
	return chat.activeReplies.Stop(botID, replyID)
}

// Send 先保存本轮回复位置及新增用户消息，再依受理顺序生成回复。服务生命周期取消后停止剩余成员。
// 成员失败或停止后独立结算，剩余成员继续使用受理时同一份公开上下文。
func (chat *ChatService) Send(ctx context.Context, botID string, input TurnInput, deliver func(TurnEvent) error) error {
	if len(input.Permissions) > bot.MaxGroupMembers {
		return bot.ErrInput
	}
	for id, selected := range input.Permissions {
		if !conversation.ValidID(id) || !bot.ValidProvider(selected.Provider) || !selected.Valid() ||
			(selected.ConnectionID != "" && !aiprofile.ValidConnectionID(selected.ConnectionID)) {
			return bot.ErrInput
		}
	}
	// ACP 的授权调用与正文通知可能来自不同请求；同一 NDJSON 写入必须串行。
	var events sync.Mutex
	emit := func(event TurnEvent) error {
		events.Lock()
		defer events.Unlock()
		return deliver(event)
	}
	if !conversation.ValidID(input.ID) || len(input.ConversationID) > 128 || len(input.QuotedMessageID) > 256 || len(input.GroupSourceID) > 64 || len(input.GroupRetryReplyID) > 96 ||
		(input.QuotedMessageID != "" && input.ConversationID == "") {
		return fmt.Errorf("%w: 消息正文或会话身份无效", bot.ErrInput)
	}
	if input.GroupRetryReplyID != "" && (input.GroupSourceID == "" || input.Audience != "" || input.MemberID != "" || input.MemberIDs != nil) {
		return fmt.Errorf("%w: 重新处理须指定原消息与一条已结算回复", bot.ErrInput)
	}
	if len(input.ImageIDs) > botMessageImages || (len(input.ImageIDs) > 0 && (input.GroupSourceID != "" || input.RetryReplyID != "")) {
		return fmt.Errorf("%w: 每条新消息最多添加三张图片，重新处理会复用原图", bot.ErrInput)
	}
	if strings.TrimSpace(input.Text) == "" && len(input.ImageIDs) > 0 {
		input.Text = "请查看本轮图片。"
	}
	if input.GroupSourceID != "" {
		source, valid := strings.CutSuffix(input.GroupSourceID, ":user")
		if !valid || !conversation.ValidID(source) || input.ConversationID == "" || input.Text != "" || input.QuotedMessageID != "" || input.RetryReplyID != "" || input.Audience == ChatAudienceAll {
			return fmt.Errorf("%w: 重新分配须指定同会话的原用户消息", bot.ErrInput)
		}
	} else if input.RetryReplyID != "" {
		sourceID, ok := strings.CutSuffix(input.RetryReplyID, ":assistant")
		if !ok || !conversation.ValidID(sourceID) || input.ConversationID == "" ||
			input.Text != "" || input.QuotedMessageID != "" || input.Audience != "" || input.MemberID != "" || input.MemberIDs != nil || input.ResultRequested || input.Preferences != nil || input.Runtime != nil {
			return fmt.Errorf("%w: 重试需指定会话和回复地址", bot.ErrInput)
		}
	} else if strings.TrimSpace(input.Text) == "" || displaytext.Length(input.Text) > 20_000 {
		return fmt.Errorf("%w: 消息正文无效", bot.ErrInput)
	}
	targets, err := selectedResponders(input)
	if err != nil {
		return err
	}
	if err := chat.resolveSelection(ctx, botID, &input, targets); err != nil {
		return fmt.Errorf("%w: Skill 或目标已变化，请重新选择可用技能与接收者", bot.ErrInput)
	}
	if !input.Dispatched {
		if input.Audience != "" || input.GroupSourceID != "" || input.RetryReplyID != "" || input.Runtime != nil || input.WorktreeID != "" {
			if input.MCPSelection != nil && input.MCPSelection.Mode != contract.None || strings.HasPrefix(input.Text, chatresources.MCPPrefix) {
				return fmt.Errorf("%w: 请指定执行者和默认连接后重新选择工具", bot.ErrInput)
			}
			input.MCPSelection = nil
		} else {
			input.MCPSelection, err = chat.SelectMCP(ctx, contract.Target{Owner: botID, Conversation: input.ConversationID}, targets, input.Text, input.MCPSelection, input.SkillSelection)
			if err != nil {
				return fmt.Errorf("%w: MCP 权限或依赖变化，请重选工具和接收者", bot.ErrInput)
			}
		}
	}
	if input.Audience == ChatAudienceAuto || input.GroupSourceID != "" {
		return chat.sendAutomaticGroup(ctx, botID, input, targets, emit)
	}
	if len(targets) > 1 || input.Audience == ChatAudienceAll {
		ready, release, _, err := chat.groupWork.Enter(botID)
		if err != nil {
			return err
		}
		defer release()
		wait, cancel := context.WithTimeout(ctx, groupWaitLimit)
		defer cancel()
		if err := group.Wait(wait, ready); err != nil {
			return err
		}
	}
	releaseSlot, available := chat.budget.AcquireTurn(ctx)
	if !available {
		return ErrChatBusy
	}
	defer releaseSlot()
	snapshot, err := chat.start(ctx, botID, input, targets, group.Decision{})
	if err != nil {
		return err
	}
	defer snapshot.releaseTask()
	defer snapshot.releaseWorkspaces()
	localReply := chat.captureTesting(ctx, snapshot, input)
	runCtx, cancel := context.WithDeadline(ctx, snapshot.deadline)
	defer cancel()
	// 未开始的排队成员也必须有终态，已交付的记录由 Finish 自身保护。
	defer func() {
		for _, item := range snapshot.replies {
			item.skill.Finish(runCtx, false)
		}
	}()
	started := TurnEvent{Kind: ChatStarted, ConversationID: snapshot.conversation, UserText: snapshot.userText, FirstSequence: snapshot.firstSequence, RetryOf: snapshot.retryOf,
		Speaker: &snapshot.replies[0].Speaker}
	multiple := len(snapshot.replies) > 1
	if first := snapshot.replies[0]; !multiple && first.Speaker.ID == botID {
		started.Connection = conversation.FeedbackStart{Provider: first.provider, Revision: first.connectionVersion}
		if first.resourceConnection != string(first.provider) {
			started.Connection.ConnectionID = first.resourceConnection
		}
	}
	if multiple {
		started.Replies = make([]TurnReply, 0, len(snapshot.replies))
		for _, item := range snapshot.replies {
			started.Replies = append(started.Replies, item.TurnReply)
		}
	}

	state := TurnCompleted
	// 显式指定的多个成员共享原消息和本轮已经获得的一个模型席位，按选择顺序消费就绪集。
	var plan *graph.Plan
	states := map[string]graph.State{}
	if multiple {
		plan, err = memberPlan(snapshot.replies, false)
	}
	// 同轮只传已经分享且完成持久化的公开正文，不把代理回执、工具权限或候选原文交给下一位。
	var shared []group.Result
	for index, item := range snapshot.replies {
		if err != nil || runCtx.Err() != nil {
			break
		}
		if multiple {
			available, planErr := plan.Advance(states)
			if planErr != nil || len(available) == 0 || available[0].ID != plan.Order[index].ID {
				err = graph.ErrInvalid
				break
			}
		}
		ready, releaseMember, _, queueErr := chat.memberWork.Enter(item.Speaker.ID)
		if queueErr != nil {
			err = queueErr
			break
		}
		if queueErr = group.Wait(runCtx, ready); queueErr != nil {
			releaseMember()
			err = queueErr
			break
		}
		var first *TurnEvent
		if index == 0 {
			first = &started
		}
		history := snapshot.messages
		if len(shared) > 0 {
			if err = chat.repository.checkGroupMember(runCtx, botID, item.Speaker.ID); err == nil {
				history, err = groupStepContext(snapshot.messages, "按用户原始要求使用已获准分享的汇总，缺失的数据不得推断为查询结果。", shared)
			}
			if err != nil {
				releaseMember()
				break
			}
			item.native.Resume = ""
			item.native.ReplayContext = true
		}
		approved := false
		if item.mcp.Enabled() && multiple {
			for _, next := range snapshot.replies[index+1:] {
				item.mcp.Next = append(item.mcp.Next, next.Speaker.Name+"（"+next.Speaker.ID+"）")
			}
			item.mcp.Shared = func() { approved = true }
		}
		item.localReply = localReply
		replyState, replyErr := chat.streamReply(runCtx, botID, item, history, multiple, first, emit)
		releaseMember()
		err = replyErr
		if err == nil && approved && replyState == TurnCompleted && len(item.mcp.Next) > 0 {
			var text string
			text, err = chat.repository.completedGroupResult(runCtx, snapshot.conversation, input.ID, item.ID)
			if err != nil {
				break
			}
			shared = append(shared, group.Result{Member: item.Speaker.Name, Result: text})
		}
		if multiple {
			phase := graph.Succeeded
			if replyState == TurnInterrupted {
				phase = graph.Cancelled
			} else if replyState != TurnCompleted {
				phase = graph.Failed
			}
			states[plan.Order[index].ID] = graph.State{Phase: phase}
		}
		if replyState == TurnInterrupted || (replyState == TurnFailed && state == TurnCompleted) {
			state = replyState
		}
	}
	if err != nil || runCtx.Err() != nil {
		state = TurnInterrupted
	}
	storeCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), turnSettlement)
	defer stop()
	if saveErr := chat.repository.finishTurn(storeCtx, input.ID, state); saveErr != nil {
		return errors.Join(err, fmt.Errorf("保存对话终态: %w", saveErr))
	}
	if snapshot.carryContext {
		chat.compaction.Enqueue(botID, snapshot.conversation, input.ID)
	}
	if err != nil || ctx.Err() != nil {
		return errors.Join(err, ctx.Err())
	}
	return emit(TurnEvent{Kind: ChatFinished, State: state})
}

// streamReply 登记成员自己的停止入口，并按到达顺序交付公开正文和原生事件。
// 单条回复被停止后仍保存已有正文。first 非空时先通知客户端原轮次已受理。
func (chat *ChatService) streamReply(ctx context.Context, botID string, item chatReply, history []ai.Text, multiple bool, first *TurnEvent, emit func(TurnEvent) error) (TurnState, error) {
	if item.localReply != "" {
		return chat.streamLocalReply(ctx, item, multiple, first, emit)
	}
	var eventID string
	if multiple {
		eventID = item.ID
	}
	// 原生问答可能与文本回调并行。统一锁保护正文偏移和待推送的增量，模型返回后封口再结算。
	var updates sync.Mutex
	var sealed bool
	var reply, batch strings.Builder
	isolate := item.mcp.Enabled() && (item.dispatched || item.mcp.Target.Member != "")
	var lastWrite, lastCheckpoint time.Time
	var lastBytes int
	var trace conversation.ExecutionTrace
	var deliveryErr, storageErr error
	// checkpoint 记录动作位置之前的正文，避免进程异常退出后只留下动作而丢失前文。
	checkpoint := func(saveCtx context.Context) error {
		storageErr = chat.repository.checkpointReply(saveCtx, item.ID, reply.String(), TurnRunning, "", "", nil, nil)
		if storageErr == nil {
			lastCheckpoint, lastBytes = time.Now(), reply.Len()
		}
		return storageErr
	}
	flush := func() error {
		if batch.Len() == 0 {
			return nil
		}
		deliveryErr = emit(TurnEvent{Kind: ChatDelta, ReplyID: eventID, Text: batch.String()})
		batch.Reset()
		lastWrite = time.Now()
		return deliveryErr
	}
	var emitter func(ai.NativeEvent) error
	access := ai.AccessNative
	// 受理时已按连接能力校验；原生会话保留已有文件访问权限。
	if item.fileAccess != chatsettings.FileAccessNative && adapter.SupportsRestrictedTools(item.model) {
		access = ai.AccessRestricted
	}
	model, executionErr := adapter.ExecutionModel(item.model, access)
	if executionErr != nil {
		return TurnFailed, executionErr
	}
	_, native := model.(ai.NativeModel)
	_, consent := model.(ai.ConsentModel)
	if native || consent {
		emitter = func(event ai.NativeEvent) error {
			updates.Lock()
			defer updates.Unlock()
			if sealed || event.Kind == ai.NativePromptStarted || isolate && (event.Execution != nil || event.Kind == ai.NativePlan || event.Kind == ai.NativeNotice) {
				return nil
			}
			event, recorded := trace.Position(event)
			if recorded && reply.Len() != lastBytes {
				save, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), turnSettlement)
				defer cancelSave()
				if err := checkpoint(save); err != nil {
					return err
				}
			}
			return chat.nativeReplyEvent(ctx, item.ID, event, func(next TurnEvent) error {
				if err := flush(); err != nil {
					return err
				}
				return emit(next)
			})
		}
	}
	controlCtx, release, control := chat.activeReplies.TrackNative(ctx, botID, item.ID, emitter)
	defer release()
	item.native.Control = control
	if first != nil {
		if err := emit(*first); err != nil {
			return TurnInterrupted, err
		}
	}
	if err := chat.repository.beginReply(ctx, item.ID); err != nil {
		return TurnFailed, err
	}
	if multiple {
		if err := emit(TurnEvent{Kind: ChatReplyStarted, ReplyID: eventID}); err != nil {
			return TurnInterrupted, err
		}
	}
	replyCtx, cancel := context.WithTimeout(controlCtx, conversation.InteractiveTimeout(model.Mode()))
	defer cancel()
	receive := func(text string) error {
		updates.Lock()
		defer updates.Unlock()
		if sealed {
			return context.Canceled
		}
		if len(text) > maxReplyBytes-reply.Len() {
			return ai.ErrUpstream
		}
		reply.WriteString(text)
		batch.WriteString(text)
		if emitter != nil {
			trace.AppendText(text)
		}
		if time.Since(lastCheckpoint) >= 750*time.Millisecond || reply.Len()-lastBytes >= 8192 {
			if err := checkpoint(replyCtx); err != nil {
				return err
			}
		}
		if time.Since(lastWrite) >= 35*time.Millisecond || batch.Len() >= 4096 {
			return flush()
		}
		return nil
	}
	modelCtx, usage := ai.CaptureUsage(replyCtx)
	streamErr := replyCtx.Err()
	var nativeID string
	if streamErr == nil {
		if item.readOnlyWorkspace() {
			release := chat.budget.TrackWorkspace(item.directory, conversation.WorkspaceBot)
			defer release()
		}
		messages := append([]ai.Text{{Role: ai.RoleSystem, Body: item.instructions}}, history...)
		mcpCtx, releaseMCP := context.WithCancel(modelCtx)
		defer releaseMCP()
		messages, streamErr = chat.resources.Prepare(mcpCtx, &item.native, messages, item.mcp, access == ai.AccessNative && model.Mode() == ai.ModeACP && !item.readOnlyWorkspace(), item.skill, item.dispatched)
		if streamErr == nil && chat.resources != nil {
			modelCtx, messages = chat.resources.Memory.Prepare(modelCtx, item.memoryTarget, &item.native, messages)
		}
		if access == ai.AccessNative {
			model = adapter.WithChatMCP(model, item.native.MCP)
		}
		nativeModel, native := model.(ai.NativeModel)
		if streamErr != nil {
			// 保留资源校验结果并沿用本轮失败结算。
		} else if native && model.Mode() == ai.ModeACP {
			item.native.Directory, item.native.VerifiedDirectory, item.native.Images = item.directory, item.verifiedDirectory, item.images
			nativeID, streamErr = chat.resources.Stream(modelCtx, nativeModel, messages, item.native, item.mcp, isolate, receive, releaseMCP)
		} else if imageModel, ok := model.(ai.ImageModel); ok && len(item.images) > 0 {
			streamErr = imageModel.StreamWithImages(modelCtx, item.directory, item.verifiedDirectory, messages, item.images, item.native.Control, receive)
		} else if native {
			nativeID, streamErr = nativeModel.StreamNative(modelCtx, messages, item.native, receive)
		} else if interactive, ok := model.(ai.ConsentModel); ok {
			streamErr = interactive.StreamWithConsent(modelCtx, item.directory, item.verifiedDirectory, messages, item.native.Control, receive)
		} else if item.directory == "" {
			streamErr = model.Stream(modelCtx, messages, receive)
		} else if local, ok := model.(ai.WorkspaceModel); ok {
			streamErr = local.StreamInWorkspace(modelCtx, item.directory, item.verifiedDirectory, messages, receive)
		} else {
			streamErr = ai.ErrWorkspaceUnavailable
		}
	}
	updates.Lock()
	sealed = true
	updates.Unlock()
	item.skill.Finish(replyCtx, streamErr == nil || reply.Len() > 0)
	state := TurnCompleted
	if replyCtx.Err() != nil || deliveryErr != nil {
		state = TurnInterrupted
	} else if streamErr != nil || strings.TrimSpace(reply.String()) == "" {
		state = TurnFailed
	}
	storeCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), turnSettlement)
	defer stop()
	if state != TurnCompleted || !ai.ValidNativeID(nativeID) {
		nativeID = ""
	}
	if err := chat.repository.checkpointReply(storeCtx, item.ID, reply.String(), state, nativeID, item.native.Scope, item.native.Control.Confirmed(), *usage); err != nil {
		return state, err
	}
	if deliveryErr != nil || ctx.Err() != nil || (storageErr != nil && replyCtx.Err() == nil) {
		return state, errors.Join(deliveryErr, ctx.Err(), storageErr)
	}
	if err := flush(); err != nil {
		return state, err
	}
	if errors.Is(streamErr, ai.ErrNativeResume) || errors.Is(streamErr, ai.ErrImageInput) ||
		errors.Is(streamErr, ai.ErrAuthenticationRequired) || errors.Is(streamErr, ai.ErrToolProtocol) ||
		errors.Is(streamErr, ai.ErrPermissionUnconfirmed) || errors.Is(streamErr, adapter.ErrManualApprovalUnconfirmed) ||
		errors.Is(streamErr, chatresources.ErrSelection) || errors.Is(streamErr, ai.ErrChatMCPUnsupported) ||
		errors.Is(streamErr, ai.ErrChatSkillFiles) {
		event := ai.NativeEvent{Kind: ai.NativeIssue, Text: streamErr.Error()}
		if err := emit(TurnEvent{Kind: conversation.ChatNative, ReplyID: item.ID, Native: &event}); err != nil {
			return state, err
		}
	}
	if multiple {
		return state, emit(TurnEvent{Kind: ChatReplyFinished, ReplyID: eventID, State: state})
	}
	return state, nil
}

// streamLocalReply 保存工作台反馈并复用普通对话事件，无模型执行或工具授权。
func (chat *ChatService) streamLocalReply(ctx context.Context, item chatReply, multiple bool, first *TurnEvent, emit func(TurnEvent) error) (TurnState, error) {
	if first != nil {
		if err := emit(*first); err != nil {
			return TurnInterrupted, err
		}
	}
	var id string
	if multiple {
		id = item.ID
		if err := emit(TurnEvent{Kind: ChatReplyStarted, ReplyID: id}); err != nil {
			return TurnInterrupted, err
		}
	}
	if err := chat.repository.beginReply(ctx, item.ID); err != nil {
		return TurnFailed, err
	}
	// 沿用本轮准备阶段已核验的原生会话，以便后续普通消息继续此前的会话。
	if err := chat.repository.checkpointReply(ctx, item.ID, item.localReply, TurnCompleted, item.native.Resume, item.native.Scope, nil, &ai.Usage{}); err != nil {
		return TurnFailed, err
	}
	if err := emit(TurnEvent{Kind: ChatDelta, ReplyID: id, Text: item.localReply}); err != nil {
		return TurnInterrupted, err
	}
	if multiple {
		return TurnCompleted, emit(TurnEvent{Kind: ChatReplyFinished, ReplyID: id, State: TurnCompleted})
	}
	return TurnCompleted, nil
}

// Control 将原生卡片的用户动作限定在该 Bot 会话活动回复。
func (chat *ChatService) Control(ctx context.Context, botID, replyID string, input conversation.NativeInput) error {
	return chat.activeReplies.Control(ctx, botID, replyID, input)
}
