// Package skillroutes 为本机工作台装配 Skill 浏览、发布和 Agent 创建流。
package skillroutes

import (
	"context"
	"encoding/base64"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/center"
	"net/http"
	"path"
	"strings"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/authoring"
)

// endpoint 是从本机 Web 设置访问 Skill 库的固定路径。
const endpoint = "/api/v1/settings/skills"

// bundle 是客户端明确选择或生成的文件，来源决定列表的显示。
type bundle struct {
	skills.Package
	// Source 是发布后保存的来源值。
	Source skills.Source `json:"source"`
}

// change 绑定详情的修订，编辑时还携带用户确认的正文。
type change struct {
	// Revision 是已读取的主文件修订号。
	Revision string `json:"revision"`
	// Text 是编辑后的完整 Markdown。删除省略。
	Text string `json:"text,omitempty"`
}

// fileView 提供无执行能力的只读文件内容。
type fileView struct {
	// Text 是可预览的 UTF-8 正文，二进制文件为空。
	Text *string `json:"text,omitempty"`
}

// Register 接入已初始化的数据根和 Agent 文本策略。模型为空时只提供文件管理。
//
//	skillroutes.Register(mux, skills.New(dataDir), streams, agents.StreamDraft)
func Register(mux *http.ServeMux, library *skills.Library, streams *conversation.TurnStreams, model authoring.StreamModel, centers ...*center.Service) {
	if library == nil {
		return
	}
	edit, remove := library.Edit, library.Delete
	if len(centers) > 0 && centers[0] != nil {
		registerCenter(mux, centers[0])
		edit, remove = centers[0].Edit, centers[0].Delete
	}
	mux.HandleFunc("GET "+endpoint, func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		items, err := library.List(r.Context())
		respond(w, http.StatusOK, items, err)
	})
	mux.HandleFunc("GET "+endpoint+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		item, err := library.Detail(r.Context(), r.PathValue("id"))
		respond(w, http.StatusOK, item, err)
	})
	mux.HandleFunc("GET "+endpoint+"/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		name := r.URL.Query().Get("path")
		data, err := library.ReadFile(r.Context(), r.PathValue("id"), name)
		if err != nil {
			respond(w, 0, nil, err)
			return
		}
		if r.URL.Query().Has("download") {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Disposition", "attachment")
			_, _ = w.Write(data)
			return
		}
		result := fileView{}
		if utf8.Valid(data) && !strings.ContainsRune(string(data), 0) {
			text := string(data)
			if path.Ext(name) == ".md" && !r.URL.Query().Has("raw") {
				text = markdownBody(text)
			}
			result.Text = &text
		}
		respond(w, http.StatusOK, result, nil)
	})
	mux.HandleFunc("POST "+endpoint+"/preview", func(w http.ResponseWriter, r *http.Request) {
		var input bundle
		if !read(w, r, &input, int64(base64.StdEncoding.EncodedLen(skills.MaxBytes)+(1<<20))) {
			return
		}
		item, err := library.Preview(r.Context(), input.Package, input.Source)
		respond(w, http.StatusOK, item, err)
	})
	mux.HandleFunc("POST "+endpoint, func(w http.ResponseWriter, r *http.Request) {
		var input bundle
		if !read(w, r, &input, int64(base64.StdEncoding.EncodedLen(skills.MaxBytes)+(1<<20))) {
			return
		}
		item, err := library.Publish(r.Context(), input.Package, input.Source)
		respond(w, http.StatusCreated, item, err)
	})
	mux.HandleFunc("PUT "+endpoint+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		var input change
		if !read(w, r, &input, 2<<20) {
			return
		}
		respond(w, http.StatusNoContent, nil, edit(r.Context(), r.PathValue("id"), input.Revision, input.Text))
	})
	mux.HandleFunc("DELETE "+endpoint+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		var input change
		if !read(w, r, &input, 4096) {
			return
		}
		respond(w, http.StatusNoContent, nil, remove(r.Context(), r.PathValue("id"), input.Revision))
	})
	if model != nil && streams != nil {
		mux.HandleFunc("POST "+endpoint+"/author/{task}", func(w http.ResponseWriter, r *http.Request) {
			var input authoring.Input
			if !read(w, r, &input, 512<<10) {
				return
			}
			id := r.PathValue("task")
			key := conversation.StreamKey{Scope: conversation.StreamSkill, Owner: id, ID: input.ID}
			transport.WriteTurnStream(w, r, streams, key, func(ctx context.Context, emit func(conversation.TurnEvent) error) error {
				return authoring.Stream(ctx, id, input, model, emit)
			}, transport.FinishError)
		})
	}
}

// markdownBody 移除可选首部元数据，预览只展示文件正文。
func markdownBody(text string) string {
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff")
	if rest, ok := strings.CutPrefix(text, "---\n"); ok {
		if _, body, found := strings.Cut(rest, "\n---\n"); found {
			return body
		}
	}
	return text
}

// read 对写入及导入预览执行同源与有界 JSON 校验。
func read(w http.ResponseWriter, r *http.Request, input any, limit int64) bool {
	return transport.RequireToolOrigin(w, r) && transport.ReadJSONLimit(w, r, input, limit)
}

// respond 保留可恢复错误的状态，系统路径与盘符不进入公开反馈。
func respond(w http.ResponseWriter, status int, value any, err error) {
	switch {
	case err == nil && status == http.StatusNoContent:
		w.WriteHeader(status)
	case err == nil:
		transport.WriteJSON(w, status, value)
	case errors.Is(err, skills.ErrMissing):
		transport.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, skills.ErrInput):
		transport.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, skills.ErrDuplicate), errors.Is(err, skills.ErrStale):
		transport.WriteError(w, http.StatusConflict, err.Error())
	default:
		transport.WriteError(w, http.StatusInternalServerError, "无法访问本机 Skill 文件")
	}
}
