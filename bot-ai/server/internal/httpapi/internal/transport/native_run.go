package transport

import (
	"context"
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// ControlNative 用同源受控请求接收用户主动提交的回答或追加。
func ControlNative(run func(context.Context, string, string, conversation.NativeInput) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input conversation.NativeInput
		if !RequireToolOrigin(w, r) || !ReadJSON(w, r, &input) {
			return
		}
		if FinishError(w, run(r.Context(), r.PathValue("id"), r.PathValue("reply"), input)) {
			w.WriteHeader(http.StatusNoContent)
		}
	}
}
