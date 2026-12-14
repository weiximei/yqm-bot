package testingroutes

import (
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	test "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
)

// browserRecoveryRetryInput 明确绑定已经检测成功的尝试及业务重跑确认。
type browserRecoveryRetryInput struct {
	Attempt   string `json:"attempt"`   // 报告中最近一次成功检测的身份。
	Confirmed bool   `json:"confirmed"` // 用户已明确接受重跑或切换配置。
}

// registerBrowserRecovery 注册共用的本机环境检测和报告恢复入口，写请求沿用同源校验。
func registerBrowserRecovery(mux *http.ServeMux, s *test.Service) {
	environment := prefix + "/browser-environment"
	mux.HandleFunc("GET "+environment, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		progress, err := s.BrowserEnvironment(r.Context())
		respond(w, http.StatusOK, progress, err)
	})
	mux.HandleFunc("POST "+environment, writeStatus(http.StatusAccepted, func(r *http.Request, input test.BrowserRecoveryRequest) (test.BrowserRecovery, error) {
		return s.StartBrowserEnvironment(r.Context(), input.Action)
	}))
	path := prefix + "/runs/{id}/browser-recovery"
	mux.HandleFunc("POST "+path, writeStatus(http.StatusAccepted, func(r *http.Request, request test.BrowserRecoveryRequest) (test.BrowserRecovery, error) {
		return s.StartBrowserRecovery(r.Context(), r.PathValue("id"), request)
	}))
	mux.HandleFunc("POST "+path+"/retry", writeStatus(http.StatusAccepted, func(r *http.Request, input browserRecoveryRetryInput) (test.Run, error) {
		return s.RetryBrowserRecovery(r.Context(), r.PathValue("id"), input.Attempt, input.Confirmed)
	}))
	mux.HandleFunc("POST "+path+"/advice", write(func(r *http.Request, _ struct{}) (test.BrowserRecoveryAdvice, error) {
		return s.ExplainBrowserRecovery(r.Context(), r.PathValue("id"))
	}))
}
