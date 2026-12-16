// Package memoryroutes 装配同源记忆管理接口，禁止外部来源绕过本机授权。
//
//	memoryroutes.Register(mux, service)
package memoryroutes

import (
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/mainbot/proactive"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/insights"
	"net/http"
	"strconv"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
)

// Register 注册查询与动作。旧宿主未装配服务时不开放接口。
func Register(mux *http.ServeMux, s *memory.Service) {
	if s == nil {
		return
	}
	// read 只接受允许的本机来源，不允许缓存记忆正文。
	read := func(path string, fn func(*http.Request) (any, error)) {
		mux.HandleFunc("GET /api/v1/"+path, func(w http.ResponseWriter, r *http.Request) {
			if !transport.RequireLocalRead(w, r) {
				return
			}
			value, err := fn(r)
			respond(w, value, err)
		})
	}
	for path, section := range map[string]memory.InsightSection{"": memory.OverviewSection, "/items/{id}": memory.DetailSection, "/usage": memory.UsageSection, "/growth": memory.GrowthSection, "/relations": memory.RelationSection} {
		read("memory/insights"+path, func(r *http.Request) (any, error) {
			q := r.URL.Query()
			var turns []string
			if ids := q.Get("turnIds"); ids != "" {
				turns = strings.Split(ids, ",")
			}
			return s.Insights(r.Context(), memory.InsightQuery{Turns: turns, Section: section, All: q.Get("all") == "true", Session: q.Get("sessionId"), Kind: memory.InsightSession(q.Get("sessionKind")), Scope: q.Get("scope"), Turn: q.Get("turnId"), Item: r.PathValue("id"), Memory: q.Get("memoryId"), Week: q.Get("week"), Metric: insights.Metric(q.Get("metric")), After: q.Get("after")})
		})
	}
	mux.HandleFunc("POST /api/v1/memory/insights/actions", func(w http.ResponseWriter, r *http.Request) {
		var c insights.Command
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &c, 8192) {
			return
		}
		v, e := s.ChangeInsight(r.Context(), c)
		respond(w, v, e)
	})
	read("memory/reviews/{id}", func(r *http.Request) (any, error) {
		return s.ReviewDetail(r.Context(), r.URL.Query().Get("scope"), r.PathValue("id"))
	})
	read("memory/reviews", func(r *http.Request) (any, error) {
		q := r.URL.Query()
		var since, after int64
		var err error
		if q.Get("since") != "" {
			since, err = strconv.ParseInt(q.Get("since"), 10, 64)
			if err != nil || since < 0 {
				return nil, memory.ErrInput
			}
		}
		if q.Get("after") != "" {
			after, err = strconv.ParseInt(q.Get("after"), 10, 64)
			if err != nil || after < 0 {
				return nil, memory.ErrInput
			}
		}
		return s.Learning(r.Context(), q.Get("scope"), since, after, q.Get("window"))
	})
	mux.HandleFunc("POST /api/v1/memory/jobs", func(w http.ResponseWriter, r *http.Request) {
		var c memory.LearningCommand
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &c, 16384) {
			return
		}
		result, err := s.Learn(r.Context(), c)
		if err == nil && c.Action == memory.Organize {
			w.Header().Set("Cache-Control", "no-store")
			transport.WriteJSON(w, http.StatusAccepted, result)
			return
		}
		respond(w, result, err)
	})
	read("memory/settings", func(r *http.Request) (any, error) { return s.Overview(r.Context()) })
	read("memory/maintenance", func(r *http.Request) (any, error) { return s.Maintenance().View(r.Context()) })
	mux.HandleFunc("POST /api/v1/memory/maintenance", func(w http.ResponseWriter, r *http.Request) {
		var c memory.MaintenanceChange
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &c, 4096) {
			return
		}
		v, err := s.Maintenance().Apply(r.Context(), c)
		respond(w, v, err)
	})
	read("memory/storage", func(r *http.Request) (any, error) { return s.Preview(r.Context()) })
	read("memory/sources", func(r *http.Request) (any, error) { return s.Sources(r.Context()) })
	read("memories", func(r *http.Request) (any, error) {
		q := r.URL.Query()
		return s.List(r.Context(), q.Get("scope"), q.Get("q"), q.Get("after"))
	})
	read("memories/{id}/evidence", func(r *http.Request) (any, error) { return s.History(r.Context(), r.PathValue("id")) })
	// write 路由约束不同动作，拒绝通过创建入口替换策略。
	write := func(w http.ResponseWriter, r *http.Request) {
		var c memory.Change
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &c, 32768) {
			return
		}
		id := r.PathValue("id")
		if (r.Method == http.MethodPut) != (c.Action == memory.Configure) || (r.Method == http.MethodPost && id == "") != (c.Action == memory.Create) {
			respond(w, nil, memory.ErrInput)
			return
		}
		result, err := s.Change(r.Context(), id, c)
		respond(w, result, err)
	}
	mux.HandleFunc("PUT /api/v1/memory/settings", write)
	mux.HandleFunc("POST /api/v1/memories", write)
	mux.HandleFunc("POST /api/v1/memories/{id}/actions", write)
}

// RegisterDaily 装配主对话日程，所有写操作都需要同源授权。
//
// memoryroutes.RegisterDaily(mux, daily)
func RegisterDaily(mux *http.ServeMux, s *proactive.Service) {
	if s == nil {
		return
	}
	const path = "/api/v2/conversations/main-bot/proactive"
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		v, e := s.Overview(r.Context())
		respond(w, v, e)
	})
	write := func(w http.ResponseWriter, r *http.Request) {
		var c proactive.Command
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &c, 16384) {
			return
		}
		if (r.Method == http.MethodPut) != (c.Action == proactive.Configure) {
			respond(w, nil, memory.ErrInput)
			return
		}
		respond(w, struct{}{}, s.Change(r.Context(), c))
	}
	mux.HandleFunc("PUT "+path, write)
	mux.HandleFunc("POST "+path+"/actions", write)
}

// respond 使用固定公开文案，底层 SQL 与输入不回显。
func respond(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Cache-Control", "no-store")
	switch {
	case err == nil:
		transport.WriteJSON(w, 200, v)
	case errors.Is(err, memory.ErrMaintenanceChanged), errors.Is(err, memory.ErrConflict), errors.Is(err, memory.ErrTemporary):
		transport.WriteError(w, 409, err.Error())
	case errors.Is(err, memory.ErrMissing):
		transport.WriteError(w, 404, memory.ErrMissing.Error())
	case errors.Is(err, memory.ErrInput):
		transport.WriteError(w, 400, memory.ErrInput.Error())
	case errors.Is(err, memory.ErrSpace):
		transport.WriteError(w, 507, memory.ErrSpace.Error())
	default:
		transport.WriteError(w, 500, "记忆服务暂不可用")
	}
}
