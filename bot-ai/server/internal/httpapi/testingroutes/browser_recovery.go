package testingroutes

import (
	"net/http"

	test "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
)

// browserRecoveryRetryInput 明确绑定已经检测成功的尝试及业务重跑确认。
type browserRecoveryRetryInput struct {
	Attempt   string `json:"attempt"`   // 报告中最近一次成功检测的身份。
	Confirmed bool   `json:"confirmed"` // 用户已明确接受重跑或切换配置。
}

// registerBrowserRecovery 复用 API 的同源写入校验；修复进度由运行报告的读取接口提供。
func registerBrowserRecovery(mux *http.ServeMux, s *test.Service) {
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
