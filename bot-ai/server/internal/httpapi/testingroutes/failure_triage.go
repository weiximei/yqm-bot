package testingroutes

import (
	"net/http"
	"strconv"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	test "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
)

// registerFailureTriage 将同源的聚合和缺陷摘要请求映射到运行报告服务。
func registerFailureTriage(mux *http.ServeMux, service *test.Service) {
	mux.HandleFunc("GET "+prefix+"/failure-groups", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		groups, err := service.FailureGroups(r.Context(), r.URL.Query().Get("project"))
		respond(w, http.StatusOK, groups, err)
	})
	mux.HandleFunc("GET "+prefix+"/runs/{id}/defect-summary", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		batch, step := r.URL.Query().Get("batch"), r.URL.Query().Get("index")
		var coordinate *test.AssertionResultRef
		if batch != "" || step != "" {
			group, groupErr := strconv.Atoi(batch)
			index, indexErr := strconv.Atoi(step)
			if groupErr != nil || indexErr != nil || group < 0 || index < 0 {
				respond(w, http.StatusOK, test.DefectSummary{}, test.ErrInput)
				return
			}
			coordinate = &test.AssertionResultRef{Batch: group, Index: index}
		}
		summary, err := service.BuildDefectSummary(r.Context(), r.PathValue("id"), coordinate)
		respond(w, http.StatusOK, summary, err)
	})
}
