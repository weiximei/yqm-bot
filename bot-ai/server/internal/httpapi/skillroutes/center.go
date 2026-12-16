package skillroutes

import (
	"net/http"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/center"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
)

// registerCenter 复用设置页同源校验，不允许客户端指定快照文件路径。
func registerCenter(mux *http.ServeMux, s *center.Service) {
	const root = "/api/v2/skills"
	// get 为每个查询安装本机来源检查和统一错误响应。
	get := func(path string, fn func(*http.Request) (any, error)) {
		mux.HandleFunc("GET "+root+path, func(w http.ResponseWriter, r *http.Request) {
			if !transport.RequireLocalRead(w, r) {
				return
			}
			value, err := fn(r)
			respond(w, 200, value, err)
		})
	}
	get("/capabilities", func(r *http.Request) (any, error) {
		return map[string]bool{"builtin": true, "skillSelection": true, "bindings": true, "versions": true}, nil
	})
	get("", func(r *http.Request) (any, error) { return s.List(r.Context()) })
	get("/{id}/versions", func(r *http.Request) (any, error) { return s.Versions(r.Context(), r.PathValue("id")) })
	get("/bindings", func(r *http.Request) (any, error) { return s.Bindings(r.Context()) })
	get("/invocations", func(r *http.Request) (any, error) { return s.Uses(r.Context(), r.URL.Query().Get("turn")) })
	mux.HandleFunc("POST "+root+"/catalog", func(w http.ResponseWriter, r *http.Request) {
		var t contract.Target
		if !read(w, r, &t, 4096) {
			return
		}
		v, err := s.CatalogFor(r.Context(), t)
		respond(w, 200, v, err)
	})
	mux.HandleFunc("POST "+root+"/resolve", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			// Target 是待核对的业务目标。
			Target contract.Target `json:"target"`
			// Selection 是用户所见的版本或清空意图。
			Selection *contract.Selection `json:"skillSelection"`
		}
		if !read(w, r, &in, 16384) {
			return
		}
		v, err := s.Resolve(r.Context(), in.Target, "", in.Selection)
		if v != nil {
			v.Targets = nil
		}
		respond(w, 200, v, err)
	})
	mux.HandleFunc("PUT "+root+"/bindings", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			// Target 决定允许配置的作用域。
			Target contract.Target `json:"target"`
			// Policy 是完整的范围修订。
			Policy center.Policy `json:"policy"`
		}
		if !read(w, r, &in, 128<<10) {
			return
		}
		respond(w, 204, nil, s.Bind(r.Context(), in.Target, in.Policy))
	})
	mux.HandleFunc("POST "+root+"/{id}/copy", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			// VersionID 为用户查看的系统快照。
			VersionID string `json:"versionId"`
			// Slug 是新个人目录。
			Slug string `json:"slug"`
		}
		if !read(w, r, &in, 4096) {
			return
		}
		v, err := s.Copy(r.Context(), r.PathValue("id"), in.VersionID, in.Slug)
		respond(w, 201, v, err)
	})
	mux.HandleFunc("POST "+root+"/{id}/releases", func(w http.ResponseWriter, r *http.Request) {
		var in center.Release
		if !read(w, r, &in, 4096) {
			return
		}
		respond(w, 204, nil, s.Release(r.Context(), r.PathValue("id"), in))
	})
	mux.HandleFunc("POST "+root+"/invocations/{id}/feedback", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			// Feedback 只表示用户对本次交付的评价。
			Feedback center.Feedback `json:"feedback"`
		}
		if !read(w, r, &in, 1024) {
			return
		}
		respond(w, 204, nil, s.Rate(r.Context(), r.PathValue("id"), in.Feedback))
	})
}
