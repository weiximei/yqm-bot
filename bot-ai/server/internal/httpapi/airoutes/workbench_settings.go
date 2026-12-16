package airoutes

import (
	"context"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	botchat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/chat"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
)

// registerSettings 提供 Go 管理的 AI 连接和模型偏好。
func registerSettings(mux *http.ServeMux, chat *botchat.ChatService) {
	if chat != nil {
		mux.HandleFunc("GET /api/v1/settings/ai/runtime", func(w http.ResponseWriter, r *http.Request) {
			access := ai.ExecutionAccess(r.URL.Query().Get("access"))
			switch access {
			case "":
				access = ai.AccessConfigured
			case ai.AccessConfigured, ai.AccessRestricted:
			default:
				transport.WriteError(w, http.StatusBadRequest, "未知的 AI 执行权限")
				return
			}
			choices, err := chat.RuntimeChoices(r.Context(), access)
			if transport.FinishError(w, err) {
				transport.WriteJSON(w, http.StatusOK, choices)
			}
		})
		mux.HandleFunc("GET /api/v1/settings/ai/connections", func(w http.ResponseWriter, r *http.Request) {
			view, err := chat.AIConnections(r.Context())
			if transport.FinishError(w, err) {
				transport.WriteJSON(w, http.StatusOK, view)
			}
		})
		mux.HandleFunc("PUT /api/v1/settings/ai/connections", func(w http.ResponseWriter, r *http.Request) {
			var input botchat.AIConnectionUpdate
			if transport.ReadJSON(w, r, &input) {
				view, err := chat.SaveAIConnection(r.Context(), input)
				if transport.FinishError(w, err) {
					transport.WriteJSON(w, http.StatusOK, view)
				}
			}
		})
		mux.HandleFunc("POST /api/v1/settings/ai/catalog", func(w http.ResponseWriter, r *http.Request) {
			var input struct {
				// Model 为空时查看适配器或 Go 启动配置提供的默认模型。
				Model string `json:"model"`
				// AllModels 表示在临时会话同步读取已公布模型的档位。
				AllModels bool `json:"allModels"`
			}
			if transport.ReadJSON(w, r, &input) {
				if input.AllModels && input.Model == "" {
					view, err := chat.Feedback().Catalog(r.Context(), aiprofile.Selection{Provider: settingsProvider(r)}, r.URL.Query().Get("refresh") == "1")
					if transport.FinishError(w, err) {
						transport.WriteJSON(w, 200, view)
					}
					return
				}
				view, err := chat.AICatalog(r.Context(), settingsProvider(r), input.Model, input.AllModels)
				if transport.FinishError(w, err) {
					transport.WriteJSON(w, http.StatusOK, view)
				}
			}
		})
		mux.HandleFunc("POST /api/v1/settings/ai/permissions", func(w http.ResponseWriter, r *http.Request) {
			var input struct {
				// ConnectionID 为空时探测查询参数指定的固定品牌连接。
				ConnectionID string `json:"connectionId"`
				// Model 为空时使用连接默认模型。
				Model string `json:"model"`
			}
			if transport.RequireToolOrigin(w, r) && transport.ReadJSON(w, r, &input) {
				view, err := chat.AIPermissions(r.Context(), settingsProvider(r), input.ConnectionID, input.Model)
				if transport.FinishError(w, err) {
					transport.WriteJSON(w, http.StatusOK, view)
				}
			}
		})
		mux.HandleFunc("POST /api/v1/settings/ai/commands", func(w http.ResponseWriter, r *http.Request) {
			var input struct {
				// ConnectionID 是命名连接，空值由固定品牌决定。
				ConnectionID string `json:"connectionId"`
				// Model 是当前显式选中的模型，空值使用连接默认模型。
				Model string `json:"model"`
			}
			if transport.RequireToolOrigin(w, r) && transport.ReadJSON(w, r, &input) {
				commands, err := chat.AICommands(r.Context(), settingsProvider(r), input.ConnectionID, input.Model)
				if errors.Is(err, context.DeadlineExceeded) {
					transport.WriteError(w, http.StatusGatewayTimeout, "当前 CLI 连接建立会话超时")
					return
				}
				if errors.Is(err, ai.ErrUpstream) || errors.Is(err, ai.ErrUnsupportedOption) || errors.Is(err, ai.ErrAuthenticationRequired) {
					transport.WriteError(w, http.StatusBadGateway, err.Error())
					return
				}
				if transport.FinishError(w, err) {
					transport.WriteJSON(w, http.StatusOK, commands)
				}
			}
		})
		mux.HandleFunc("POST /api/v1/settings/ai/skills", func(w http.ResponseWriter, r *http.Request) {
			var input struct {
				// ConnectionID 是当前命名连接，空表示固定品牌。
				ConnectionID string `json:"connectionId"`
				// Model 是显式选择的模型，空表示连接默认。
				Model string `json:"model"`
				botchat.SkillContext
			}
			if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &input) {
				return
			}
			view, err := chat.AISkills(r.Context(), settingsProvider(r), input.ConnectionID, input.Model, input.SkillContext)
			if errors.Is(err, context.DeadlineExceeded) {
				transport.WriteError(w, http.StatusGatewayTimeout, "CLI Skill 目录读取超时")
				return
			}
			if transport.FinishError(w, err) {
				transport.WriteJSON(w, http.StatusOK, view)
			}
		})
		mux.HandleFunc("GET /api/v1/settings/ai", func(w http.ResponseWriter, r *http.Request) {
			view, err := chat.AIPreferences(r.Context(), settingsProvider(r))
			if transport.FinishError(w, err) {
				transport.WriteJSON(w, http.StatusOK, view)
			}
		})
		mux.HandleFunc("POST /api/v1/settings/ai/check", func(w http.ResponseWriter, r *http.Request) {
			if transport.ReadJSON(w, r, &struct{}{}) {
				transport.WriteJSON(w, http.StatusOK, chat.CheckAI(r.Context(), settingsProvider(r)))
			}
		})
		mux.HandleFunc("PUT /api/v1/settings/ai", func(w http.ResponseWriter, r *http.Request) {
			var input struct {
				// Mode 是读取配置时 Go 返回的连接方式。
				Mode ai.Mode `json:"mode"`
				// Version 是读取时返回的保存版本。
				Version *int64 `json:"version"`
				// Preferences 是允许保存的模型和思考等级。
				Preferences struct {
					// Model 为空时显式恢复启动模型。
					Model *string `json:"model"`
					// Effort 为空时显式恢复工具默认等级。
					Effort *ai.Effort `json:"effort"`
				} `json:"preferences"`
			}
			if !transport.ReadJSON(w, r, &input) {
				return
			}
			if input.Version == nil || *input.Version < 0 || input.Preferences.Model == nil || input.Preferences.Effort == nil {
				transport.WriteError(w, http.StatusBadRequest, "请提供完整的连接偏好")
				return
			}
			view, err := chat.SaveAIPreferences(r.Context(), input.Mode, *input.Version, ai.Preferences{
				Model: *input.Preferences.Model, Effort: *input.Preferences.Effort,
			}, settingsProvider(r))
			if transport.FinishError(w, err) {
				transport.WriteJSON(w, http.StatusOK, view)
			}
		})
	}
}

// settingsProvider 将缺省设置入口映射到 Codex，保留旧客户端兼容。
func settingsProvider(r *http.Request) bot.Provider {
	if value := r.URL.Query().Get("provider"); value != "" {
		return bot.Provider(value)
	}
	return bot.ProviderCodex
}
