package mcpservers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/gateway"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestManagedGateway 使用真实 SDK 和受控 HTTP 上游，依据上游调用次数验证审批和撤权，而非仅检查菜单。
func TestManagedGateway(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var calls atomic.Int32
	var broken, toolError, disconnected atomic.Bool
	const secret = "Bearer upstream-only"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != secret {
			w.WriteHeader(401)
			return
		}
		var input struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		if broken.Load() || json.NewDecoder(r.Body).Decode(&input) != nil {
			w.WriteHeader(400)
			return
		}
		var result any
		switch input.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{"tools": struct{}{}}, "serverInfo": map[string]string{"name": "test", "version": "1"}}
		case "notifications/initialized":
			w.WriteHeader(202)
			return
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "weekly", "inputSchema": map[string]any{"type": "object"}}, map[string]any{"name": "other", "inputSchema": map[string]any{"type": "object"}}}}
		case "tools/call":
			calls.Add(1)
			if disconnected.Load() {
				// 明确已经收到请求，但响应不完整，不能推断上游未执行。
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte("{"))
				return
			}
			result = map[string]any{"isError": toolError.Load(), "content": []any{map[string]string{"type": "text", "text": "private-result"}}}
		default:
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": input.ID, "result": result})
	}))
	defer upstream.Close()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := mcpservers.New(db, dir)
	defer svc.Gate.Close()
	target := contract.Target{Owner: "bot", Connection: "test"}
	svc.Target = func(context.Context, contract.Target) (contract.Target, error) { return target, nil }
	draft := mcpservers.Draft{Config: mcpservers.Config{Name: "销售", URL: upstream.URL, Transport: mcpservers.HTTP, Scope: mcpservers.Scope{FutureWorkspaces: true}}, Secrets: map[string]string{"Authorization": secret}}
	servers, err := svc.Create(ctx, []mcpservers.Draft{draft}, true)
	if err != nil {
		t.Fatal(err)
	}
	server, err := svc.Probe(ctx, servers[0].ID, 1)
	if err != nil || server.Check.State != mcpservers.Available {
		t.Fatal(err, server.Check)
	}
	if out, err := svc.Select(ctx, target, nil, "", nil); err != nil || out != nil {
		t.Fatal("新工具不应自动授权")
	}
	server, err = svc.SavePolicy(ctx, server.ID, 1, policy.Rules{"weekly": {Bots: []string{target.Owner}, Digest: server.Check.Digests["weekly"]}})
	if err != nil {
		t.Fatal(err)
	}
	sel, err := svc.Select(ctx, target, nil, "", nil)
	if err != nil || sel == nil {
		t.Fatal(err)
	}
	if _, err = svc.Select(ctx, target, nil, "", &policy.Selection{Mode: contract.Explicit, PreviewID: sel.PreviewID, Items: append(sel.Items, sel.Items...)}); err == nil {
		t.Fatal("重复项未拒绝")
	}
	items, err := svc.Prepare(ctx, target, "turn", sel)
	if err != nil || len(items) != 1 {
		t.Fatal(err)
	}
	proxy := items[0]
	if proxy.Credentials["Authorization"] == secret || proxy.URL == upstream.URL {
		t.Fatal("上游凭据或地址泄露")
	}
	send := func(method, name string) string {
		data, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": map[string]any{"name": name, "arguments": map[string]any{"value": "private-arg"}}})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, proxy.URL, bytes.NewReader(data))
		req.Header.Set("Authorization", proxy.Credentials["Authorization"])
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return ""
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	if list := send("tools/list", ""); strings.Contains(list, "other") || !strings.Contains(list, "weekly") {
		t.Fatal(list)
	}
	if v := send("tools/call", "other"); !strings.Contains(v, "error") || calls.Load() != 0 {
		t.Fatal(v)
	}
	wait := func() string {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if q := svc.Gate.Questions(); len(q) > 0 {
				return q[0].ID
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("未发起审批")
		return ""
	}
	done := make(chan string, 1)
	go func() { done <- send("tools/call", "weekly") }()
	id := wait()
	decision := gateway.Decision{Allow: true}
	if !svc.Gate.Decide(id, decision) || svc.Gate.Decide(id, decision) {
		t.Fatal("确认单重复消费")
	}
	if v := <-done; !strings.Contains(v, "private-result") || calls.Load() != 1 {
		t.Fatal(v)
	}
	// 用户拒绝、上游返回业务错误与失联分别保留不同阶段，每次只允许一次转发。
	for n, phase := range []gateway.Phase{gateway.Denied, gateway.Failed, gateway.Unknown} {
		toolError.Store(phase == gateway.Failed)
		disconnected.Store(phase == gateway.Unknown)
		go func() { done <- send("tools/call", "weekly") }()
		if !svc.Gate.Decide(wait(), gateway.Decision{Allow: phase != gateway.Denied}) {
			t.Fatal("确认单未消费")
		}
		<-done
		var actual gateway.Phase
		if err = db.QueryRowContext(ctx, "SELECT phase FROM mcp_audit ORDER BY rowid DESC LIMIT 1").Scan(&actual); err != nil || actual != phase || calls.Load() != int32(n+1) {
			t.Fatalf("预期 %s，实际 %s，累计调用 %d，错误 %v", phase, actual, calls.Load(), err)
		}
	}
	disconnected.Store(false)
	go func() { done <- send("tools/call", "weekly") }()
	wait()
	draft.Name = "改名"
	draft.Secrets = nil
	server, err = svc.Update(ctx, server.ID, server.Revision, draft, false)
	if err != nil || len(server.Rules) != 1 || server.Check == nil {
		t.Fatal(err, server)
	}
	<-done
	if v := send("tools/call", "weekly"); strings.Contains(v, "private-result") || calls.Load() != 3 {
		t.Fatal("撤权后仍能调用")
	}
	if _, err := svc.Select(ctx, target, nil, "", sel); err == nil {
		t.Fatal("接受了旧预览")
	}
	broken.Store(true)
	server, err = svc.Probe(ctx, server.ID, server.Revision)
	if err != nil || server.Check.State == mcpservers.Available || len(server.Check.Tools) != 2 {
		t.Fatal(err)
	}
	server, err = svc.Update(ctx, server.ID, server.Revision, draft, true)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := svc.Select(ctx, target, nil, "", nil); err != nil || out != nil {
		t.Fatal("失败检查仍可用")
	}
	var leaked int
	if err = db.QueryRow("SELECT count(*) FROM mcp_audit WHERE payload LIKE '%private-%' OR payload LIKE '%upstream-only%'").Scan(&leaked); err != nil || leaked != 0 {
		t.Fatal("审计泄密", err)
	}
}

// TestManagedRecovery 区分断电前未批准与已经发出的调用，重复启动不能改写已确认终态。
func TestManagedRecovery(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cases := map[gateway.Phase]gateway.Phase{
		gateway.Pending:   gateway.Cancelled,
		gateway.Running:   gateway.Unknown,
		gateway.Failed:    gateway.Failed,
		gateway.Succeeded: gateway.Succeeded,
	}
	for before := range cases {
		if _, err = db.ExecContext(ctx, "INSERT INTO mcp_audit(id,turn,server,phase,payload,create_time,update_time) VALUES(?,?,?,?,?,1,1)", before, "turn", "server", before, "{}"); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		gate := gateway.New(db)
		if err = gate.Recover(ctx); err != nil {
			t.Fatal(err)
		}
		gate.Close()
		for before, want := range cases {
			var got gateway.Phase
			if err = db.QueryRowContext(ctx, "SELECT phase FROM mcp_audit WHERE id=?", before).Scan(&got); err != nil || got != want {
				t.Fatalf("重启后 %s 得到 %s，预期 %s，错误 %v", before, got, want, err)
			}
		}
	}
}

// TestUpgradeManagedMCP 用隔离旧清单、密文、范围和旧版 Skill 引用验证 v40 升级，不启动上游。
func TestUpgradeManagedMCP(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := sqlite.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc := mcpservers.New(db, dir)
	draft := mcpservers.Draft{Config: mcpservers.Config{Name: "旧配置", Transport: mcpservers.HTTP, URL: "https://example.test/mcp", Scope: mcpservers.Scope{FutureWorkspaces: true, WorkspaceIDs: []string{"project"}, DisabledConnections: []string{"local"}}}, Secrets: map[string]string{"Authorization": "Bearer test-only"}}
	records, err := svc.Create(ctx, []mcpservers.Draft{draft}, true)
	if err != nil {
		t.Fatal(err)
	}
	id := records[0].ID
	var old, after []byte
	if err = db.QueryRowContext(ctx, "SELECT secret FROM mcp_servers WHERE id=?", id).Scan(&old); err != nil || len(old) == 0 {
		t.Fatal("旧密文缺失", err)
	}
	meta := `{"requires":{"mcp":"` + policy.Alias(id) + `"}}`
	if _, err = db.ExecContext(ctx, "INSERT INTO skill_versions(id,skill_id,digest,metadata,bundle,order_num,create_time,update_time) VALUES('v','weekly','hash',?,?,1,1,1)", meta, []byte("fixture")); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `UPDATE mcp_servers SET check_json='{"state":"available","tools":["weekly"],"time":1}'; DROP TABLE mcp_audit; PRAGMA user_version=40`); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	upgraded, err := sqlite.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	var saved string
	if err = upgraded.QueryRowContext(ctx, "SELECT secret,metadata FROM mcp_servers,skill_versions WHERE mcp_servers.id=? AND skill_versions.id='v'", id).Scan(&after, &saved); err != nil || !bytes.Equal(old, after) || saved != meta {
		t.Fatal("升级改写了历史凭据或引用", err)
	}
	current := mcpservers.New(upgraded, dir)
	rows, err := current.List(ctx)
	if err != nil || len(rows) != 1 || len(rows[0].SecretNames) != 1 || !rows[0].Scope.FutureWorkspaces || len(rows[0].Scope.WorkspaceIDs) != 1 || len(rows[0].Scope.DisabledConnections) != 1 || len(rows[0].Rules) != 0 {
		t.Fatal("旧配置没有正确接续", err)
	}
	entries, err := current.Catalog(ctx, contract.Target{Owner: "assistant", Connection: "allowed"})
	if err != nil || len(entries) != 1 || entries[0].Reason != policy.Check || len(entries[0].Tools) != 0 {
		t.Fatal("缺少摘要的旧配置不能获得授权", err)
	}
}
