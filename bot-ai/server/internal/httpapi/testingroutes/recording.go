package testingroutes

import (
	"net/http"
	"strconv"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	test "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
)

// registerRecording 挂载受控浏览器会话，画面、控制及凭据仅对本机工作台开放。
func registerRecording(mux *http.ServeMux, service *test.Service) {
	mux.HandleFunc("GET "+prefix+"/recordings", func(w http.ResponseWriter, request *http.Request) {
		if transport.RequireLocalRead(w, request) {
			w.Header().Set("Cache-Control", "no-store")
			transport.WriteJSON(w, http.StatusOK, service.ActiveRecordingLinks(request.URL.Query().Get("project")))
		}
	})
	mux.HandleFunc("POST "+prefix+"/recordings", writeStatus(http.StatusAccepted, func(request *http.Request, input test.RecordingRequest) (test.RecordingSnapshot, error) {
		return service.StartRecording(request.Context(), input)
	}))
	mux.HandleFunc("POST "+prefix+"/runs/{id}/publish-tested", write(func(request *http.Request, _ struct{}) (test.Asset, error) {
		return service.PublishTestedCase(request.Context(), request.PathValue("id"))
	}))
	mux.HandleFunc("POST "+prefix+"/runs/{id}/save-tested", write(func(request *http.Request, _ struct{}) (test.Asset, error) {
		return service.SaveTestedCase(request.Context(), request.PathValue("id"))
	}))
	mux.HandleFunc("POST "+prefix+"/runs/{id}/revision-retest", writeStatus(http.StatusAccepted, func(request *http.Request, input struct {
		Version  int `json:"version"`  // 旧客户端指定的历史版本。
		Revision int `json:"revision"` // 刚保存的当前定义修订。
	}) (test.Run, error) {
		if input.Revision != 0 {
			if input.Version != 0 {
				return test.Run{}, test.ErrInput
			}
			return service.RetestCurrentRevision(request.Context(), request.PathValue("id"), input.Revision)
		}
		return service.RetestRevision(request.Context(), request.PathValue("id"), input.Version)
	}))

	mux.HandleFunc("GET "+prefix+"/recordings/{id}", func(w http.ResponseWriter, request *http.Request) {
		if !transport.RequireToolOrigin(w, request) {
			return
		}
		if site := request.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			transport.WriteError(w, http.StatusForbidden, "仅本机工作台可读取录制画面")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		after, _ := strconv.ParseUint(request.URL.Query().Get("after"), 10, 64)
		result, err := service.Recording(request.PathValue("id"), after)
		respond(w, http.StatusOK, result, err)
	})
	mux.HandleFunc("POST "+prefix+"/recordings/{id}/control", write(func(request *http.Request, input test.RecordingControl) (test.RecordingSnapshot, error) {
		return service.ControlRecording(request.Context(), request.PathValue("id"), input)
	}))
	mux.HandleFunc("POST "+prefix+"/recordings/{id}/stop", write(func(request *http.Request, _ struct{}) (struct{}, error) {
		return struct{}{}, service.StopRecording(request.Context(), request.PathValue("id"))
	}))
}
