// Package transport 复用工作台路由的同源请求校验、错误映射和响应格式。
package transport

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

// botBodyLimit 是 Bot 写请求的上限，覆盖最大允许的 UTF-8 指令。
const botBodyLimit = 128 << 10

// botError 是可直接显示的本地业务错误。
type botError struct {
	// Message 是简洁的错误原因。
	Message string `json:"message"`
}

// ReadJSON 限制本地写操作的来源和请求大小，拒绝未定义字段和追加内容。
//
//	if !transport.ReadJSON(w, r, &input) { return }
func ReadJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	return ReadJSONLimit(w, r, target, botBodyLimit)
}

// ReadJSONLimit 共用同源与 JSON 校验，并允许受控附件路由配置独立体积上限。
func ReadJSONLimit(w http.ResponseWriter, r *http.Request, target any, limit int64) bool {
	if source := r.Header.Get("Sec-Fetch-Site"); source != "" && source != "same-origin" {
		WriteError(w, http.StatusForbidden, "跨来源写入不可用")
		return false
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		WriteError(w, http.StatusUnsupportedMediaType, "需要 JSON 请求")
		return false
	}
	reader := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	reader.DisallowUnknownFields()
	if err := reader.Decode(target); err != nil || reader.Decode(new(any)) != io.EOF {
		WriteError(w, http.StatusBadRequest, "请求字段或长度无效")
		return false
	}
	return true
}

// FinishError 把业务错误转换为稳定的 HTTP 状态，系统错误只记在本机日志。
func FinishError(w http.ResponseWriter, err error) bool {
	if WriteWorkspaceConflict(w, err) {
		return false
	}
	switch {
	case err == nil:
		return true
	case errors.Is(err, ai.ErrUnavailable):
		WriteError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, conversation.ErrMissing):
		WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, conversation.ErrBusy), errors.Is(err, conversation.ErrDuplicate), errors.Is(err, conversation.ErrSettingsConflict):
		WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ai.ErrNativeInactive), errors.Is(err, ai.ErrNativeUnconfirmed):
		WriteError(w, http.StatusConflict, err.Error())
	case errors.Is(err, ai.ErrNativeInput), errors.Is(err, ai.ErrWorkspaceUnavailable), errors.Is(err, ai.ErrRestrictedTools), errors.Is(err, conversation.ErrInput):
		WriteError(w, http.StatusBadRequest, err.Error())
	default:
		log.Printf("Bot 仓库操作失败: %v", err)
		WriteError(w, http.StatusInternalServerError, "无法访问本地 Bot 数据")
	}
	return false
}

// workspaceErrorCode 是工作区冲突的公开协议码。
type workspaceErrorCode string

// workspaceOccupiedCode 要求客户端取得用户确认后创建独立 worktree。
const workspaceOccupiedCode workspaceErrorCode = "workspace-occupied"

// WriteWorkspaceConflict 返回创建表单所需的受控冲突信息，其他错误交给调用方处理。
func WriteWorkspaceConflict(w http.ResponseWriter, err error) bool {
	var conflict conversation.WorkspaceOccupied
	if !errors.As(err, &conflict) {
		return false
	}
	WriteJSON(w, http.StatusConflict, struct {
		// Message 是用户可读的占用说明。
		Message string `json:"message"`
		// Code 区分目录占用和会话并发上限。
		Code workspaceErrorCode `json:"code"`
		// WorkspaceID 是发起请求使用的登记身份，Bot 默认目录可能为空。
		WorkspaceID string `json:"workspaceId,omitempty"`
		// Directory 是服务已经核验的实际目录。
		Directory string `json:"directory"`
	}{Message: conflict.Error(), Code: workspaceOccupiedCode, WorkspaceID: conflict.WorkspaceID, Directory: conflict.Directory})
	return true
}

// WriteError 输出适合页面展示的错误响应。
func WriteError(w http.ResponseWriter, statusCode int, message string) {
	WriteJSON(w, statusCode, botError{Message: message})
}

// WriteJSON 写入不可缓存的 API 响应；中断的客户端连接无需再次送达。
func WriteJSON(w http.ResponseWriter, statusCode int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(statusCode)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("Bot 响应写入失败: %v", err)
	}
}

// RequireToolOrigin 禁止其他网站发起本机安装、连接配置和认证命令。
func RequireToolOrigin(w http.ResponseWriter, r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		WriteError(w, http.StatusForbidden, "仅本机工作台可以管理 AI 工具")
		return false
	}
	return true
}

// FeedbackTime 仅为 v2 新请求记录完整输入接收时间，不影响指纹和订阅重放。
func FeedbackTime(r *http.Request) time.Time {
	if strings.HasPrefix(r.URL.Path, "/api/v2/") && r.Header.Get("X-YQM-Feedback") == "async-v1" {
		return time.Now()
	}
	return time.Time{}
}
