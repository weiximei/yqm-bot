package mcpservers_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
)

// TestPersistenceAndAtomicImport 验证迁移公共列、密文存储、版本冲突和批量原子性。
func TestPersistenceAndAtomicImport(t *testing.T) {
	ctx := t.Context()
	data := t.TempDir()
	db, err := sqlite.Open(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, "PRAGMA table_info(mcp_servers)")
	if err != nil {
		t.Fatal(err)
	}
	columns := map[string]bool{}
	for rows.Next() {
		var position, required, primary int
		var name, kind string
		var defaultValue *string
		if err := rows.Scan(&position, &name, &kind, &required, &defaultValue, &primary); err != nil {
			t.Fatal(err)
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	for _, column := range []string{"id", "revision", "create_by", "create_time", "update_by", "update_time", "del_flag", "status", "tenant_id", "order_num", "remark", "config", "secret", "check_json"} {
		if !columns[column] {
			t.Errorf("缺少持久化字段 %s", column)
		}
	}

	service := mcpservers.New(db, data)
	const secret = "Bearer fixture-private-token"
	draft := mcpservers.Draft{
		Config:  mcpservers.Config{Name: "文档工具", Transport: mcpservers.HTTP, URL: "https://example.test/mcp"},
		Secrets: map[string]string{"Authorization": secret},
	}
	created, err := service.Create(ctx, []mcpservers.Draft{draft}, true)
	if err != nil {
		t.Fatal(err)
	}
	server := created[0]
	var config string
	var ciphertext []byte
	if err := db.QueryRowContext(ctx, "SELECT config, secret FROM mcp_servers WHERE id = ?", server.ID).Scan(&config, &ciphertext); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(config, secret) || strings.Contains(string(ciphertext), secret) || len(ciphertext) == 0 {
		t.Fatal("凭据必须独立加密")
	}
	if _, err := os.Stat(filepath.Join(data, "data", "mcp-server.key")); err != nil {
		t.Fatal(err)
	}
	another := draft
	another.Name = "另一项"
	if _, err := service.Create(ctx, []mcpservers.Draft{another, draft}, false); !errors.Is(err, mcpservers.ErrConflict) {
		t.Fatalf("重复名称: %v", err)
	}
	all, err := service.List(ctx)
	if err != nil || len(all) != 1 || len(all[0].SecretNames) != 1 {
		t.Fatalf("应保留原项与凭据状态: %v, %v", all, err)
	}
	draft.Secrets = nil
	draft.URL = "https://other.example.test/mcp"
	changed, err := service.Update(ctx, server.ID, server.Revision, draft, false)
	if err != nil || len(changed.SecretNames) != 0 || changed.Enabled {
		t.Fatalf("目标变更时不得沿用凭据: %v, %v", changed, err)
	}
	if err := service.Remove(ctx, server.ID, server.Revision); !errors.Is(err, mcpservers.ErrConflict) {
		t.Fatalf("旧版本删除: %v", err)
	}
	if err := service.Remove(ctx, server.ID, changed.Revision); err != nil {
		t.Fatal(err)
	}
}

// TestParseDoesNotStartPrograms 验证逐项校验和普通 CLI 配置的结构化拆分。
func TestParseDoesNotStartPrograms(t *testing.T) {
	ctx := t.Context()
	data := t.TempDir()
	db, err := sqlite.Open(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := mcpservers.New(db, data)
	fixtures := []struct {
		text string
		want mcpservers.Transport
	}{
		{"https://example.test/mcp", mcpservers.HTTP},
		{`claude mcp add --transport http test https://example.test/mcp --header "Authorization: Bearer fixture"`, mcpservers.HTTP},
		{`codex mcp add test -- "C:\Program Files\Tool\mcp.exe" "a b"`, mcpservers.Stdio},
		{`"my-prog" "arg one"`, mcpservers.Stdio},
	}
	for _, item := range fixtures {
		result, err := service.Parse(ctx, item.text)
		if err != nil || len(result) != 1 || result[0].Error != "" || result[0].Draft.Transport != item.want {
			t.Fatalf("配置解析 %q: %v, %v", item.text, result, err)
		}
	}
	items, err := service.Parse(ctx, `{"mcpServers":{"bad":{"args":[]},"encrypted":{"url":"https://example.test/mcp?token=value"},"ok":{"command":"program"}}}`)
	if err != nil || len(items) != 3 || items[0].Error == "" || items[1].Error == "" || items[2].Error != "" {
		t.Fatalf("逐项结果: %v, %v", items, err)
	}
	list, err := service.List(ctx)
	if err != nil || len(list) != 0 {
		t.Fatalf("解析不应写入设置: %v, %v", list, err)
	}
}

// TestCanceledProbeLeavesSavedCheckEmpty 校验重叠检查得到明确反馈，取消后不保存失败结论。
func TestCanceledProbeLeavesSavedCheckEmpty(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	received := make(chan struct{}, 1)
	release := make(chan struct{})
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case received <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer fixture.Close()
	defer close(release)

	data := t.TempDir()
	db, err := sqlite.Open(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := mcpservers.New(db, data)
	servers, err := service.Create(ctx, []mcpservers.Draft{{Config: mcpservers.Config{
		Name: "等待检查", Transport: mcpservers.HTTP, URL: fixture.URL,
	}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	server := servers[0]
	probeCtx, stop := context.WithCancel(ctx)
	defer stop()
	finished := make(chan error, 1)
	go func() {
		_, err := service.Probe(probeCtx, server.ID, server.Revision)
		finished <- err
	}()
	select {
	case <-received:
	case <-ctx.Done():
		t.Fatal("未收到 MCP 握手")
	}
	if _, err := service.Probe(ctx, server.ID, server.Revision); !errors.Is(err, mcpservers.ErrBusy) {
		t.Fatalf("并发检查应返回冲突: %v", err)
	}
	stop()
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("检查应响应取消: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("检查未及时退出")
	}
	list, err := service.List(ctx)
	if err != nil || len(list) != 1 || list[0].Check != nil {
		t.Fatalf("取消不应落库: %v, %v", list, err)
	}
}

// TestStartupChecksOnlyEnabledHTTP 验证启动检查筛选、等待方独立取消和最终状态落库。
func TestStartupChecksOnlyEnabledHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	entered := make(chan struct{}, 4)
	release := make(chan struct{})
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/enabled" {
			t.Errorf("启动检查请求了停用地址 %s", r.URL.Path)
		}
		select {
		case entered <- struct{}{}:
		default:
		}
		select {
		case <-release:
			w.WriteHeader(http.StatusUnauthorized)
		case <-r.Context().Done():
		}
	}))
	defer fixture.Close()
	var releaseOnce sync.Once
	releaseResponses := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseResponses()

	data := t.TempDir()
	db, err := sqlite.Open(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	service := mcpservers.New(db, data)
	items, err := service.Create(ctx, []mcpservers.Draft{
		{Config: mcpservers.Config{Name: "启用远端", Transport: mcpservers.HTTP, URL: fixture.URL + "/enabled"}},
		{Config: mcpservers.Config{Name: "启用本地", Transport: mcpservers.Stdio, Command: "fixture-startup-must-not-run"}},
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Create(ctx, []mcpservers.Draft{
		{Config: mcpservers.Config{Name: "停用远端", Transport: mcpservers.HTTP, URL: fixture.URL + "/disabled"}},
	}, false); err != nil {
		t.Fatal(err)
	}
	done := service.StartStartupChecks(ctx)
	if duplicate := service.StartStartupChecks(ctx); duplicate != done {
		t.Fatal("重复调用应返回同一批检查")
	}
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("启动检查未连接已启用的 HTTP 服务器")
	}
	before, err := service.Overview(ctx)
	if err != nil || !before.StartupChecking {
		t.Fatalf("应可读取启动检查进度: %v, %v", before, err)
	}
	waiter, stop := context.WithTimeout(ctx, 40*time.Millisecond)
	defer stop()
	if _, err := service.Probe(waiter, items[0].ID, items[0].Revision); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("手动检查应等待启动结果并可独立中止: %v", err)
	}
	releaseResponses()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("启动检查未及时结束")
	}
	after, err := service.Overview(ctx)
	if err != nil || after.StartupChecking || len(after.Servers) != 3 {
		t.Fatalf("启动检查完成后的总览: %v, %v", after, err)
	}
	for _, server := range after.Servers {
		if server.ID == items[0].ID {
			if server.Check == nil || server.Check.State != mcpservers.NeedsAuth {
				t.Fatalf("HTTP 失败结果应真实落库: %v", server.Check)
			}
		} else if server.Check != nil {
			t.Errorf("启动检查不应处理 %s", server.Name)
		}
	}
}
