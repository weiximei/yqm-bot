package testingroutes

import (
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	test "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
)

// conversationRunInput 是确认卡提交的预览令牌与本轮参数。
type conversationRunInput struct {
	Token      string            `json:"token"`      // 当前任务与环境范围的预览令牌。
	Parameters map[string]string `json:"parameters"` // 表单明确填写的运行参数。
}

// registerConversationRuns 将会话内的预览和确认接到既有测试业务服务。
func registerConversationRuns(mux *http.ServeMux, service *test.Service) {
	const path = prefix + "/conversations/{kind}/{session}/run-previews"
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		value, err := service.ConversationRuns(r.Context(), test.SourceKind(r.PathValue("kind")), r.PathValue("session"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+path+"/{id}/revise", write(func(r *http.Request, in struct {
		Token   string   `json:"token"`   // 用户所见的版本。
		RuleIDs []string `json:"ruleIds"` // 仅允许缩小原有范围。
		Reject  bool     `json:"reject"`  // 明确放弃。
	}) (test.ProposalState, error) {
		return service.ReviseProposal(r.Context(), test.SourceKind(r.PathValue("kind")), r.PathValue("session"), r.PathValue("id"), in.Token, in.RuleIDs, in.Reject)
	}))
	mux.HandleFunc("POST "+path+"/{id}/confirm", writeStatus(http.StatusAccepted, func(r *http.Request, value conversationRunInput) (*test.ConversationRunProgress, error) {
		return service.ConfirmConversationRun(r.Context(), test.SourceKind(r.PathValue("kind")), r.PathValue("session"), r.PathValue("id"), value.Token, value.Parameters)
	}))
}
