// Package workbenchroutes 注册跨领域的工作空间、本机资料和用量接口。
package workbenchroutes

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/systemusage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/profile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/usage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
)

// registerSystemUsage 提供本机资源占用指标，采样器由路由持有。
func registerSystemUsage(mux *http.ServeMux) {
	var sampler systemusage.Sampler
	mux.HandleFunc("GET /api/v1/system-usage", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		view, err := sampler.Read(ctx, r.URL.Query().Get("detail") == "1")
		if err != nil {
			transport.WriteError(w, http.StatusServiceUnavailable, "无法采集本机资源占用")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		transport.WriteJSON(w, http.StatusOK, view)
	})
}

// registerUsage 注册用量汇总与分页报表。
func registerUsage(mux *http.ServeMux, service *usage.Service) {
	if service == nil {
		return
	}
	mux.HandleFunc("GET /api/v1/usage", func(w http.ResponseWriter, r *http.Request) {
		days := 30
		if raw := r.URL.Query().Get("days"); raw != "" {
			var err error
			days, err = strconv.Atoi(raw)
			if err != nil {
				transport.WriteError(w, http.StatusBadRequest, "请选择有效的用量时间范围")
				return
			}
		}
		view, err := service.Usage(r.Context(), days)
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, view)
		}
	})
	mux.HandleFunc("GET /api/v1/usage/report", usageReport(service))
}

// registerProfile 注册本机个人资料读写。
func registerProfile(mux *http.ServeMux, service *profile.Service) {
	if service == nil {
		return
	}
	mux.HandleFunc("GET /api/v1/profile", func(w http.ResponseWriter, r *http.Request) {
		item, err := service.PersonalProfile(r.Context())
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, item)
		}
	})
	mux.HandleFunc("PUT /api/v1/profile", func(w http.ResponseWriter, r *http.Request) {
		var input profile.PersonalProfile
		if transport.ReadJSON(w, r, &input) {
			item, err := service.SavePersonalProfile(r.Context(), input)
			if transport.FinishError(w, err) {
				transport.WriteJSON(w, http.StatusOK, item)
			}
		}
	})
}

// usageReport 解码查询字段，业务范围在工作台服务内验证。
func usageReport(service *usage.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		params := r.URL.Query()
		days, dayErr := usageNumber(params.Get("days"), 30)
		page, pageErr := usageNumber(params.Get("page"), 1)
		if dayErr != nil || pageErr != nil || page < 1 {
			transport.FinishError(w, conversation.ErrInput)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		view, err := service.UsageReport(ctx, usage.UsageReportQuery{
			Days: days, Zone: params.Get("tz"), Source: usage.UsageSource(params.Get("source")),
			CLI: ai.CatalogID(params.Get("cli")), Page: page,
		})
		if transport.FinishError(w, err) {
			w.Header().Set("Cache-Control", "no-store")
			transport.WriteJSON(w, http.StatusOK, view)
		}
	}
}

// usageNumber 为可选整数查询字段使用约定的默认值。
func usageNumber(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	return strconv.Atoi(value)
}

// Register 装配工作空间、本机资料及用量路由。缺少对应服务时跳过该领域。
//
//	workbenchroutes.Register(mux, workspaceService, profileService, usageService, budget, testingService)
func Register(mux *http.ServeMux, projects *workspace.Service, personal *profile.Service, reports *usage.Service, budget *conversation.Budget, testing *testingworkbench.Service) {
	registerWorkspaces(mux, projects, budget, testing)
	registerProfile(mux, personal)
	registerUsage(mux, reports)
	if personal != nil || reports != nil {
		registerSystemUsage(mux)
	}
}
