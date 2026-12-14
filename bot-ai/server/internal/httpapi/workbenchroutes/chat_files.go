package workbenchroutes

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/agent"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/filereference"
)

// fileOwner 指定服务从哪个业务领域解析工作区归属。
type fileOwner string

const (
	// agentFiles 使用当前 Agent 会话。
	agentFiles fileOwner = "agent"
	// botFiles 使用当前 Bot 会话或明确选中的独立任务。
	botFiles fileOwner = "bot"
	// requirementFiles 使用需求转测试所属项目。
	requirementFiles fileOwner = "requirement"
)

// fileScope 只接受业务身份；首条 Bot 消息允许空会话 ID。
type fileScope struct {
	Owner          fileOwner `json:"owner"`                    // 当前业务域。
	ID             string    `json:"id"`                       // Agent 会话、Bot 或测试项目 ID。
	ConversationID string    `json:"conversationId,omitempty"` // Bot 历史会话。
	WorktreeID     string    `json:"worktreeId,omitempty"`     // Bot 本次显式选择的独立任务。
}

// fileQuery 保存搜索词、选择范围及选中路径，按对应路由使用。
type fileQuery struct {
	fileScope
	Query    string `json:"query,omitempty"`    // 文件名或相对路径的搜索词。
	Scope    string `json:"scope,omitempty"`    // 搜索返回的不透明工作区标记。
	Path     string `json:"path,omitempty"`     // 显式选择的相对文件路径。
	Revision string `json:"revision,omitempty"` // 发送前复核时传入已准备的修订。
}

// RegisterChatFiles 提供同源聊天文件搜索及显式读取，工作区归属由对应领域独立确认。
//
//	workbenchroutes.RegisterChatFiles(mux, agents, chat, testing)
func RegisterChatFiles(mux *http.ServeMux, agents *agent.Service, bots *chat.ChatService, testing *testingworkbench.Service) {
	if agents == nil && bots == nil && testing == nil {
		return
	}
	// 同时限制身份解析和 Git 检出复核，避免多个窗口堆积目录 I/O。
	active := make(chan struct{}, 4)
	handle := func(read bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var input fileQuery
			if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &input, 8<<10) {
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
			defer cancel()
			select {
			case active <- struct{}{}:
				defer func() { <-active }()
			default:
				finishFileRequest(w, filereference.ErrBusy, nil)
				return
			}
			var root filereference.Workspace
			var err error
			if input.ID == "" || len(input.ID) > 128 || len(input.ConversationID) > 128 {
				finishFileRequest(w, conversation.ErrInput, nil)
				return
			}
			switch {
			case input.Owner == agentFiles && agents != nil && conversation.ValidID(input.ID) && input.ConversationID == "" && input.WorktreeID == "":
				root, err = agents.FileWorkspace(ctx, input.ID)
			case input.Owner == botFiles && bots != nil && conversation.ValidID(input.ID):
				root, err = bots.FileWorkspace(ctx, input.ID, input.ConversationID, input.WorktreeID)
			case input.Owner == requirementFiles && testing != nil && input.ConversationID == "" && input.WorktreeID == "":
				root, err = testing.RequirementFileWorkspace(ctx, input.ID)
			default:
				err = conversation.ErrInput
			}
			var result any
			if err == nil {
				if read {
					result, err = filereference.Read(ctx, root, input.Scope, input.Path, input.Revision, input.Owner.accepts)
				} else {
					result, err = filereference.Search(ctx, root, input.Query)
				}
			}
			if r.Context().Err() == nil {
				finishFileRequest(w, err, result)
			}
		}
	}
	mux.HandleFunc("POST /api/v1/chat/workspace-files/search", handle(false))
	mux.HandleFunc("POST /api/v1/chat/workspace-files/read", handle(true))
}

// accepts 复用各对话已有的附件格式和单文件容量边界；发送仍按各域规则校验总量。
func (owner fileOwner) accepts(extension, media string, bytes int) bool {
	if media != "text/plain" {
		return true
	}
	switch owner {
	case agentFiles:
		return bytes <= 18_000
	case botFiles:
		return bytes <= 80_000
	case requirementFiles:
		return bytes <= 128<<10 && (strings.EqualFold(extension, ".md") || strings.EqualFold(extension, ".markdown"))
	default:
		return false
	}
}

// finishFileRequest 将文件访问失败映射为可操作的状态，响应禁止缓存。
func finishFileRequest(w http.ResponseWriter, err error, result any) {
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case errors.Is(err, filereference.ErrChanged), errors.Is(err, testingworkbench.ErrConflict):
		transport.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, filereference.ErrFile), errors.Is(err, testingworkbench.ErrMissing):
		transport.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, filereference.ErrFormat), errors.Is(err, testingworkbench.ErrInput):
		transport.WriteError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.Is(err, filereference.ErrBusy):
		transport.WriteError(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		transport.WriteError(w, http.StatusGatewayTimeout, "读取项目文件超时，请重试")
	default:
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, result)
		}
	}
}
