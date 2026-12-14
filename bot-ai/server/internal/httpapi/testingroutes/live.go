package testingroutes

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	test "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
)

// streamBrowserFrames 将最新画面推送给同源工作台。断开或写入超时只结束订阅。
func streamBrowserFrames(service *test.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		controller := http.NewResponseController(w)
		started := false
		err := service.StreamFrames(r.Context(), r.PathValue("id"), func(view test.LiveView) error {
			data, err := json.Marshal(view)
			if err != nil {
				return err
			}
			if err := controller.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
				return err
			}
			if !started {
				w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
				w.Header().Set("Cache-Control", "no-store")
				started = true
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return err
			}
			if err := controller.Flush(); err != nil {
				return err
			}
			return controller.SetWriteDeadline(time.Time{})
		})
		if err != nil && !started && r.Context().Err() == nil {
			respond(w, http.StatusOK, nil, err)
		}
	}
}
