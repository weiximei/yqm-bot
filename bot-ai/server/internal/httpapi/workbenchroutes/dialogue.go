package workbenchroutes

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/dialogue/persona"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/orchestration"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workflow/journal"
)

// RegisterDialogue 装配本地受控的 v2 对话、任务命令和可恢复事件。
//
// workbenchroutes.RegisterDialogue(mux, engine)
func RegisterDialogue(mux *http.ServeMux, s *orchestration.Service) {
	if s == nil {
		return
	}
	mux.HandleFunc("GET /api/v2/skills/targets", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		choices, err := s.SkillTargets(r.Context())
		if transport.FinishError(w, err) {
			transport.WriteJSON(w, http.StatusOK, choices)
		}
	})
	const base = "/api/v2/conversations/{scope}/"
	handle := func(method, path string, fn func(http.ResponseWriter, *http.Request, string, *task.Target)) {
		mux.HandleFunc(method+" "+base+path, func(w http.ResponseWriter, r *http.Request) {
			if !transport.RequireLocalRead(w, r) {
				return
			}
			scope := r.PathValue("scope")
			target, err := s.Scope(r.Context(), scope)
			if err != nil {
				dialogueError(w, err)
				return
			}
			fn(w, r, scope, target)
		})
	}
	read := func(w http.ResponseWriter, r *http.Request, scope string, _ *task.Target) {
		before, ok := cursor(w, r, "before")
		if !ok {
			return
		}
		page, err := s.Snapshot(r.Context(), scope, before)
		respond(w, http.StatusOK, page, err)
	}
	handle("GET", "snapshot", read)
	handle("GET", "messages", read)
	handle("POST", "messages", func(w http.ResponseWriter, r *http.Request, scope string, target *task.Target) {
		var input task.Request
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		if target != nil {
			if input.Target != nil && (input.Target.Owner != target.Owner || input.Target.Kind != target.Kind || input.Target.Conversation != target.Conversation || input.Target.New) {
				dialogueError(w, conversation.ErrInput)
				return
			}
			if input.Target == nil && input.TaskID == "" && input.ReplyTo == "" && dialogue.Intent(input.Text) == "" {
				input.Target = target
			}
		}
		result, err := s.Submit(conversation.WithFeedback(r.Context(), transport.FeedbackTime(r)), scope, input)
		respond(w, http.StatusAccepted, result, err)
	})
	handle("GET", "events", func(w http.ResponseWriter, r *http.Request, scope string, _ *task.Target) {
		after, ok := cursor(w, r, "after")
		if ok {
			subscribe(w, r, s, scope, after)
		}
	})
	handle("POST", "attachments", func(w http.ResponseWriter, r *http.Request, scope string, _ *task.Target) {
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			r.Body = http.MaxBytesReader(w, r.Body, conversation.MaxImageBytes+(16<<10))
			if err := r.ParseMultipartForm(conversation.MaxImageBytes + (16 << 10)); err != nil {
				dialogueError(w, dialogue.ErrFile)
				return
			}
			defer r.MultipartForm.RemoveAll()
			id := r.PostFormValue("requestId")
			file, header, err := r.FormFile("file")
			if err != nil {
				dialogueError(w, dialogue.ErrFile)
				return
			}
			defer file.Close()
			if !conversation.ValidID(id) || len(r.MultipartForm.File["file"]) != 1 {
				dialogueError(w, conversation.ErrInput)
				return
			}
			data, err := io.ReadAll(file)
			if err != nil {
				dialogueError(w, dialogue.ErrFile)
				return
			}
			result, err := s.Repo.Stage(r.Context(), scope, id, header.Filename, data)
			respond(w, http.StatusCreated, result, err)
			return
		}
		var input struct {
			// ID 是本次写操作的 UUID。
			ID string `json:"requestId"`
			// Workspace 是原会话已授权的工作区。
			Workspace string `json:"workspaceId"`
			// Path 是工作区内的相对路径。
			Path string `json:"relativePath"`
			// Version 是用户看到的源文件修订。
			Version string `json:"expectedVersion"`
		}
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		if !conversation.ValidID(input.ID) {
			dialogueError(w, conversation.ErrInput)
			return
		}
		result, err := s.ProjectFile(r.Context(), scope, input.ID, input.Workspace, input.Path, input.Version)
		respond(w, http.StatusCreated, result, err)
	})
	handle("GET", "adoptions", func(w http.ResponseWriter, r *http.Request, scope string, _ *task.Target) {
		if scope != dialogue.Main {
			dialogueError(w, conversation.ErrInput)
			return
		}
		items, err := s.Adoptable(r.Context())
		respond(w, http.StatusOK, items, err)
	})
	handle("POST", "adoptions", func(w http.ResponseWriter, r *http.Request, scope string, _ *task.Target) {
		var input struct {
			// ID 是本次写操作的 UUID。
			ID string `json:"requestId"`
			// Turn 是待接管的真实轮次标识。
			Turn string `json:"turnId"`
			// Target 是本次要附着的目标域和会话。
			Target task.Target `json:"target"`
		}
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		if scope != dialogue.Main {
			dialogueError(w, conversation.ErrInput)
			return
		}
		result, err := s.Adopt(r.Context(), scope, input.ID, input.Turn, input.Target)
		respond(w, http.StatusAccepted, result, err)
	})
	handle("GET", "preferences", func(w http.ResponseWriter, r *http.Request, scope string, _ *task.Target) {
		p, err := s.Preferences(r.Context(), scope, "", nil)
		respond(w, http.StatusOK, p, err)
	})
	handle("PUT", "preferences", func(w http.ResponseWriter, r *http.Request, scope string, _ *task.Target) {
		var input struct {
			// ID 是本次写操作的 UUID。
			ID string `json:"requestId"`
			// Preferences 是完整偏好与编辑所依据的修订。
			persona.Preferences
		}
		if !transport.ReadJSON(w, r, &input) {
			return
		}
		p, err := s.Preferences(r.Context(), scope, input.ID, &input.Preferences)
		respond(w, http.StatusOK, p, err)
	})
	taskHandler := func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireLocalRead(w, r) {
			return
		}
		record, err := s.Repo.Read(r.Context(), r.PathValue("id"))
		if err != nil {
			dialogueError(w, err)
			return
		}
		if _, err := s.Scope(r.Context(), record.Scope); err != nil {
			dialogueError(w, err)
			return
		}
		if r.Method == http.MethodPost {
			var input task.Command
			if !transport.ReadJSON(w, r, &input) {
				return
			}
			result, err := s.Action(r.Context(), record.ID, input)
			respond(w, http.StatusAccepted, result, err)
			return
		}
		if run := r.PathValue("run"); run != "" {
			before, ok := cursor(w, r, "before")
			if !ok {
				return
			}
			page, err := s.Repo.RunHistory(r.Context(), record.ID, run, before)
			respond(w, http.StatusOK, page, err)
			return
		}
		respond(w, http.StatusOK, record.View, err)
	}
	mux.HandleFunc("GET /api/v2/tasks/{id}", taskHandler)
	mux.HandleFunc("GET /api/v2/tasks/{id}/runs/{run}", taskHandler)
	mux.HandleFunc("POST /api/v2/tasks/{id}/actions", taskHandler)
}

// cursor 拒绝负数和无效游标，空值从零开始。
func cursor(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		dialogueError(w, conversation.ErrInput)
		return 0, false
	}
	return n, true
}

// respond 保留接口自己的受理状态和错误语义。
func respond(w http.ResponseWriter, status int, value any, err error) {
	if err != nil {
		dialogueError(w, err)
		return
	}
	transport.WriteJSON(w, status, value)
}

// dialogueError 对外仅发布可安全显示的领域错误。
func dialogueError(w http.ResponseWriter, err error) {
	status, code, msg := 500, "internal", "无法访问本地会话"
	switch {
	case errors.Is(err, dialogue.ErrMissing), errors.Is(err, conversation.ErrMissing):
		status, code, msg = 404, "missing", dialogue.ErrMissing.Error()
	case errors.Is(err, task.ErrConflict):
		status, code, msg = 409, "conflict", task.ErrConflict.Error()
	case errors.Is(err, dialogue.ErrFile):
		status, code, msg = 400, "attachment", dialogue.ErrFile.Error()
	case errors.Is(err, conversation.ErrInput):
		status, code, msg = 400, "invalid", conversation.ErrInput.Error()
	}
	transport.WriteJSON(w, status, map[string]string{"code": code, "message": msg})
}

// subscribe 先登记唤醒再补读；写入超时或页面离开只结束本读者。
func subscribe(w http.ResponseWriter, r *http.Request, s *orchestration.Service, scope string, after int64) {
	ctx := r.Context()
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	controller := http.NewResponseController(w)
	if controller.Flush() != nil {
		return
	}
	enc := json.NewEncoder(w)
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		wake := s.Changed()
		events, reset, err := s.Repo.Events(ctx, scope, after)
		if err != nil {
			return
		}
		if reset {
			events = []journal.Event{{Kind: journal.Reset, Scope: scope}}
		}
		if len(events) > 0 {
			if controller.SetWriteDeadline(time.Now().Add(5*time.Second)) != nil {
				return
			}
			for _, e := range events {
				if enc.Encode(e) != nil {
					return
				}
				after = e.Cursor
			}
			if controller.Flush() != nil || reset || controller.SetWriteDeadline(time.Time{}) != nil {
				return
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-ticker.C:
			if _, err := s.Scope(ctx, scope); err != nil {
				return
			}
		}
	}
}
