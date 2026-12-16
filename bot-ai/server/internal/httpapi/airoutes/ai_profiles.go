package airoutes

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/picker"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
)

// registerAIProfiles 提供只读和整套保存入口，敏感配置仅接受工作台同源写入。
func registerAIProfiles(mux *http.ServeMux, chat *botchat.ChatService) {
	service := chat.Profiles()
	const path = "/api/v1/settings/ai/profiles"
	selector := new(picker.ProgramPicker)
	mux.HandleFunc("POST /api/v1/settings/workspaces/choose-directory", func(w http.ResponseWriter, r *http.Request) {
		if !localPickerHost(w, r) || !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		selected, err := selector.ChooseDirectory(r.Context())
		switch {
		case err == nil:
			transport.WriteJSON(w, http.StatusOK, map[string]string{"path": selected})
		case r.Context().Err() != nil:
			return
		case errors.Is(err, picker.ErrProgramPickerBusy):
			transport.WriteError(w, http.StatusConflict, "已有系统选择窗口，请先完成选择")
		case errors.Is(err, context.DeadlineExceeded):
			transport.WriteError(w, http.StatusGatewayTimeout, "系统目录选择已超时。请重新选择或手动填写绝对路径")
		default:
			transport.WriteError(w, http.StatusServiceUnavailable, "无法打开系统目录选择器，可以手动填写绝对路径")
		}
	})
	mux.HandleFunc("POST "+path+"/choose-program", func(w http.ResponseWriter, r *http.Request) {
		chooseAIProgram(w, r, selector)
	})
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		view, err := service.Load(r.Context())
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, view)
		}
	})
	mux.HandleFunc("POST "+path+"/{id}/check", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &struct{}{}) {
			return
		}
		view, err := chat.CheckAIProfile(r.Context(), r.PathValue("id"))
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, view)
		}
	})
	mux.HandleFunc("POST "+path+"/{id}/catalog", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			// Model 为空时读取当前工具返回的初始目录。
			Model string `json:"model"`
			// AllModels 表示在临时会话同步读取已公布模型的档位。
			AllModels bool `json:"allModels"`
		}
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &input) {
			return
		}
		if input.AllModels && input.Model == "" {
			view, err := chat.Feedback().Catalog(r.Context(), aiprofile.Selection{ID: r.PathValue("id")}, r.URL.Query().Get("refresh") == "1")
			if transport.FinishError(w, err) {
				transport.WriteJSON(w, 200, view)
			}
			return
		}
		view, err := chat.AIProfileCatalog(r.Context(), r.PathValue("id"), input.Model, input.AllModels)
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, view)
		}
	})
	mux.HandleFunc("PUT "+path, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		var input struct {
			aiprofile.Settings
			// TrustToken 是用户确认本次自定义程序后带回的草稿签名。
			TrustToken string `json:"trustToken"`
		}
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		view, review, err := service.SaveUser(r.Context(), input.Settings, input.TrustToken)
		if review != nil {
			transport.WriteJSON(w, http.StatusPreconditionRequired, review)
			return
		}
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, view)
		}
	})
}

// localPickerHost 拒绝非本机主机名，避免通过重新解析域名打开系统选择窗口。
func localPickerHost(w http.ResponseWriter, r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = strings.Trim(r.Host, "[]")
	}
	if !strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback() {
		transport.WriteError(w, http.StatusForbidden, "仅本机工作台可以打开系统选择窗口")
		return false
	}
	return true
}

// chooseAIProgram 只接受同源本机 JSON 请求，模式由 Go 校验；无需已保存连接。
func chooseAIProgram(w http.ResponseWriter, r *http.Request, selector *picker.ProgramPicker) {
	var input struct {
		// Provider 是当前草稿的品牌。
		Provider ai.Provider `json:"provider"`
		// Mode 是当前草稿的接入方式。
		Mode ai.Mode `json:"mode"`
	}
	if !localPickerHost(w, r) || !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &input) {
		return
	}
	if input.Mode != ai.ModeACP {
		transport.WriteError(w, http.StatusBadRequest, "当前仅支持选择 CLI 程序")
		return
	}
	path, err := selector.Choose(r.Context(), input.Provider, input.Mode)
	switch {
	case r.Context().Err() != nil:
		return
	case errors.Is(err, picker.ErrProgramSelectionInvalid):
		transport.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, picker.ErrProgramPickerBusy):
		transport.WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		transport.WriteError(w, http.StatusGatewayTimeout, "程序选择已超时，请重试")
	case err != nil:
		transport.WriteError(w, http.StatusServiceUnavailable, picker.ErrProgramPickerUnavailable.Error())
	default:
		transport.WriteJSON(w, http.StatusOK, struct {
			// Path 是选中的本机绝对路径，取消时为空串。
			Path string `json:"path"`
		}{Path: path})
	}
}
