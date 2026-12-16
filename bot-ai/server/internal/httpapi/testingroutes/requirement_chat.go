package testingroutes

import (
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	test "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	chat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/requirementchat"
)

// requirementChatRequestLimit 为 10 MiB 原件的 Base64 表示及消息字段预留有界空间。
const requirementChatRequestLimit = 15 << 20

// registerRequirementChat 按项目注册需求会话，沿用现有本机 HTTP 边界。
func registerRequirementChat(mux *http.ServeMux, s *test.Service) {
	const sessions = prefix + "/projects/{project}/requirement-chats"
	const session = sessions + "/{chat}"
	mux.HandleFunc("GET "+sessions, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		value, err := s.RequirementChats(r.Context(), r.PathValue("project"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+sessions, writeStatus(http.StatusCreated, func(r *http.Request, _ struct{}) (chat.Session, error) {
		return s.NewRequirementChat(r.Context(), r.PathValue("project"))
	}))
	mux.HandleFunc("GET "+session, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		value, err := s.RequirementChat(r.Context(), r.PathValue("project"), r.PathValue("chat"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+session+"/messages", writeJSON(requirementChatRequestLimit, func(r *http.Request, v chat.Submission) (chat.Session, error) {
		return s.SubmitRequirementChat(r.Context(), r.PathValue("project"), r.PathValue("chat"), v)
	}))
	mux.HandleFunc("GET "+session+"/sources/{source}", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		file, err := s.RequirementChatSourceContent(r.Context(), r.PathValue("project"), r.PathValue("chat"), r.PathValue("source"))
		if err != nil {
			respond(w, http.StatusOK, nil, err)
			return
		}
		w.Header().Set("Content-Type", file.MIME)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(file.Bytes)
	})
	mux.HandleFunc("POST "+session+"/retry/{item}", write(func(r *http.Request, v chat.ModelSelection) (chat.Session, error) {
		return s.RetryRequirementChat(r.Context(), r.PathValue("project"), r.PathValue("chat"), r.PathValue("item"), v)
	}))
	mux.HandleFunc("POST "+session+"/confirm", write(func(r *http.Request, v chat.Selection) (chat.Session, error) {
		return s.ConfirmRequirementChat(r.Context(), r.PathValue("project"), r.PathValue("chat"), v)
	}))
	mux.HandleFunc("POST "+session+"/generate", writeStatus(http.StatusAccepted, func(r *http.Request, v requirementChatGeneration) (chat.Session, error) {
		return s.GenerateRequirementChat(r.Context(), r.PathValue("project"), r.PathValue("chat"), v.Selection, v.ModelSelection)
	}))
	mux.HandleFunc("PUT "+session+"/task", write(func(r *http.Request, v requirementChatLink) (chat.Session, error) {
		if v.Name != "" || v.EnvironmentID != "" {
			if v.TaskID != "" {
				return chat.Session{}, test.ErrInput
			}
			return s.CreateChatTask(r.Context(), r.PathValue("project"), r.PathValue("chat"), v.Name, v.EnvironmentID)
		}
		return s.LinkRequirementChat(r.Context(), r.PathValue("project"), r.PathValue("chat"), v.TaskID)
	}))
	mux.HandleFunc("POST "+session+"/points/{point}/apply", write(func(r *http.Request, v requirementChatRevision) (chat.Session, error) {
		return s.ApplyRequirementChatRevision(r.Context(), r.PathValue("project"), r.PathValue("chat"), r.PathValue("point"), v.RuleRevision, v.DraftRevision)
	}))
	mux.HandleFunc("POST "+prefix+"/links/requirement-confirmation", write(func(r *http.Request, v test.RequirementChatCorrection) (test.DevelopmentTask, error) {
		return s.CorrectRequirementFromConversation(r.Context(), v)
	}))
}

// requirementChatGeneration 提交已确认的测试点和本轮起草的模型选择。
type requirementChatGeneration struct {
	chat.Selection      // 已确认的测试点及会话修订。
	chat.ModelSelection // 本轮起草的受限连接和可选模型偏好。
}

// requirementChatLink 固定会话要接入的同项目开发任务。
type requirementChatLink struct {
	Name          string `json:"name"`          // 新任务名称。
	EnvironmentID string `json:"environmentId"` // 已登记的目标环境。
	TaskID        string `json:"taskId"`        // 持久开发任务 ID。
}

// requirementChatRevision 防止复核期间用例或规则更新后沿用旧确认。
type requirementChatRevision struct {
	RuleRevision  int `json:"ruleRevision"`  // 复核时的业务规则版本。
	DraftRevision int `json:"draftRevision"` // 被复核建议稿的修订号。
}
