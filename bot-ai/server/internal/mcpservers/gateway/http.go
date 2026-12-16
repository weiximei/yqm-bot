package gateway

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net"
	"net/http"
	"slices"
	"sync/atomic"
	"time"
)

// request 仅解析支持的工具协议字段。
type request struct {
	// Version 固定 JSON-RPC 2.0。
	Version string `json:"jsonrpc"`
	// ID 为空表示通知。
	ID json.RawMessage `json:"id"`
	// Method 限制为握手、工具和健康检查。
	Method string `json:"method"`
	// Params 只向上游传工具原名及参数。
	Params struct {
		// Name 为精确匹配的工具名。
		Name string `json:"name"`
		// Arguments 缺省为空对象。
		Arguments map[string]any `json:"arguments"`
		// ProtocolVersion 用于协商客户端协议。
		ProtocolVersion string `json:"protocolVersion"`
	} `json:"params"`
}

// Open 创建独立回环端点，生命周期跟随轮次且最多三十分钟。客户端只得到随机短期令牌。
func (s *Service) Open(parent context.Context, a *Attempt, r Record, tools []*mcp.Tool, rules policy.Rules, handle Handle) (ai.ChatMCP, error) {
	var empty ai.ChatMCP
	var succeeded atomic.Bool
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return empty, err
	}
	host := listener.Addr().String()
	token := "Bearer " + uuid.NewString() + uuid.NewString()
	ctx, stop := context.WithTimeout(parent, 30*time.Minute)
	r.ID, r.Attempt, r.Phase = uuid.NewString(), a.ID, Offered
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		stop()
		listener.Close()
		return empty, ErrRefused
	}
	s.active[r.ID] = lease{r.Server, stop}
	s.mu.Unlock()
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second}
	context.AfterFunc(ctx, func() { listener.Close(); srv.Close(); s.mu.Lock(); delete(s.active, r.ID); s.mu.Unlock() })
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, h *http.Request) {
		if ctx.Err() != nil || h.Host != host || h.URL.Path != "/mcp" || h.Method != http.MethodPost || h.Header.Get("Origin") != "" || subtle.ConstantTimeCompare([]byte(h.Header.Get("Authorization")), []byte(token)) != 1 {
			w.WriteHeader(403)
			return
		}
		var req request
		if json.NewDecoder(http.MaxBytesReader(w, h.Body, 1<<20)).Decode(&req) != nil || req.Version != "2.0" {
			w.WriteHeader(400)
			return
		}
		if len(req.ID) > 256 {
			w.WriteHeader(400)
			return
		}
		if len(req.ID) == 0 {
			if req.Method == "notifications/initialized" {
				w.WriteHeader(202)
			} else {
				w.WriteHeader(400)
			}
			return
		}
		out := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		switch req.Method {
		case "initialize":
			version := req.Params.ProtocolVersion
			if !slices.Contains([]string{"2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25"}, version) {
				version = "2025-06-18"
			}
			out["result"] = map[string]any{"protocolVersion": version, "capabilities": map[string]any{"tools": struct{}{}}, "serverInfo": map[string]string{"name": "yqm-managed", "version": "2.5.0"}}
		case "ping":
			out["result"] = struct{}{}
		case "tools/list":
			out["result"] = map[string]any{"tools": tools}
		case "tools/call":
			name := req.Params.Name
			args := req.Params.Arguments
			if args == nil {
				args = map[string]any{}
			}
			var rule policy.Rule
			if slices.Contains(r.Tools, name) {
				rule = rules[name]
			}
			if len(name) > 256 {
				w.WriteHeader(400)
				return
			}
			raw, _ := json.Marshal(args)
			call, cancel := context.WithCancel(ctx)
			defer cancel()
			end := context.AfterFunc(h.Context(), cancel)
			defer end()
			v, e := s.invoke(call, a, r, name, args, string(raw), rule, handle)
			if e == nil {
				if result, ok := v.(*mcp.CallToolResult); ok && result != nil && !result.IsError {
					succeeded.Store(true)
				}
				out["result"] = v
			} else {
				out["error"] = map[string]any{"code": -32001, "message": "调用未完成，请核对工作台记录"}
			}
		default:
			out["error"] = map[string]any{"code": -32601, "message": "不支持该方法"}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
	go func() { defer stop(); _ = srv.Serve(listener) }()
	return ai.ChatMCP{Name: policy.Alias(r.Server), DisplayName: r.Name, URL: "http://" + host + "/mcp", Credentials: map[string]string{"Authorization": token}, Managed: true, Succeeded: succeeded.Load, Offered: func() error { return insert(ctx, s.repo.db, r) }}, nil
}
