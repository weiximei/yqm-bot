package workbenchroutes

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/comments"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/gittool"
)

// RegisterReviewComments 装配本机批注写入、审查预览及原会话显式发送。
func RegisterReviewComments(mux *http.ServeMux, notes *comments.Service, agents *agent.Service, bots *botchat.ChatService, streams *conversation.TurnStreams) {
	if notes == nil {
		return
	}
	const path = "/api/v1/settings/workspaces/{id}/git/comments"
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		var before int64
		if cursor := r.URL.Query().Get("before"); cursor != "" {
			var err error
			before, err = strconv.ParseInt(cursor, 10, 64)
			if err != nil || before <= 0 {
				finishComment(w, conversation.ErrInput)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		page, err := notes.List(r.Context(), commentPair(r), before)
		if finishComment(w, err) {
			transport.WriteJSON(w, http.StatusOK, page)
		}
	})
	mux.HandleFunc("GET "+path+"/targets", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		targets, err := notes.HistoryTargets(r.Context(), r.PathValue("id"))
		if finishComment(w, err) {
			transport.WriteJSON(w, http.StatusOK, targets)
		}
	})
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		var input comments.Change
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &input, 32<<10) {
			return
		}
		item, err := notes.Change(r.Context(), commentPair(r), input)
		if finishComment(w, err) {
			transport.WriteJSON(w, http.StatusOK, item)
		}
	})
	mux.HandleFunc("POST "+path+"/preview", func(w http.ResponseWriter, r *http.Request) {
		var input comments.PreviewInput
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &input, 24<<10) {
			return
		}
		batch, err := notes.Preview(r.Context(), commentPair(r), input)
		if finishComment(w, err) {
			transport.WriteJSON(w, http.StatusOK, batch)
		}
	})
	mux.HandleFunc("POST "+path+"/{batch}/send", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		// 浏览器关闭只中止读取。进入受理后仍在有限时间内核对持久回执。
		ctx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 35*time.Second)
		defer stop()
		receipt, err := notes.Dispatch(ctx, commentPair(r), r.PathValue("batch"), func(batch comments.Batch) error {
			return startCommentTurn(ctx, batch, r.PathValue("id"), agents, bots, streams)
		})
		if finishComment(w, err) {
			transport.WriteJSON(w, http.StatusOK, receipt)
		}
	})
}

// commentPair 只提取登记标识，路径必须由工作区服务解析。
func commentPair(r *http.Request) comments.Pair {
	return comments.Pair{SourceID: r.PathValue("id"), TargetID: r.URL.Query().Get("targetId")}
}

// finishComment 映射已变化的 Git 快照，其余错误沿用本机对话状态协议。
func finishComment(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, gittool.ErrReviewChanged), errors.Is(err, gittool.ErrReviewBusy):
		transport.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, gittool.ErrReviewInvalid):
		transport.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	default:
		return transport.FinishError(w, err)
	}
	return false
}

// startCommentTurn 等待原对话受理事件，模型执行仍由普通流负责，保留已有历史与草稿。
func startCommentTurn(ctx context.Context, batch comments.Batch, worktreeID string, agents *agent.Service, bots *botchat.ChatService, streams *conversation.TurnStreams) error {
	if streams == nil {
		return conversation.ErrBusy
	}
	key := conversation.StreamKey{Owner: batch.Recipient.ID, ID: batch.ID}
	var send func(context.Context, func(conversation.TurnEvent) error) error
	switch batch.Recipient.Kind {
	case comments.Agent:
		if agents == nil {
			return conversation.ErrMissing
		}
		key.Scope = conversation.StreamAgent
		send = func(ctx context.Context, emit func(conversation.TurnEvent) error) error {
			return agents.Send(ctx, batch.Recipient.ID, agent.Input{ID: batch.ID, Text: batch.Text}, emit)
		}
	case comments.Bot:
		if bots == nil {
			return conversation.ErrMissing
		}
		key.Scope = conversation.StreamBot
		send = func(ctx context.Context, emit func(conversation.TurnEvent) error) error {
			return bots.Send(ctx, batch.Recipient.ID, botchat.TurnInput{ID: batch.ID, ConversationID: batch.Recipient.ConversationID,
				WorktreeID: worktreeID, Text: batch.Text, MemberID: batch.MemberID}, emit)
		}
	default:
		return conversation.ErrInput
	}
	stream := streams.Find(key)
	if stream == nil {
		var err error
		stream, err = transport.StartTurnStream(streams, key, func(run context.Context, emit func(conversation.TurnEvent) error) error {
			admission, cancel := context.WithCancel(run)
			defer cancel()
			stop := context.AfterFunc(ctx, cancel)
			defer stop()
			return send(admission, func(event conversation.TurnEvent) error {
				// 第一个事件在原会话写入后到达，从这一刻起交回标准轮次生命周期。
				stop()
				return emit(event)
			})
		})
		if err != nil {
			return err
		}
	}
	_, err := stream.Read(ctx, 0)
	return err
}
