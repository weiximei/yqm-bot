//go:build darwin

package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestClaudeSystemLoginLauncher 验证手动 Claude 授权只把固定 CLI 参数交给系统终端。
func TestClaudeSystemLoginLauncher(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", directory)
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "")
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	marker := filepath.Join(directory, "terminal-argv")
	t.Setenv("YQM_TEST_TERMINAL_ARGS", marker)
	fixture := filepath.Join(directory, "osascript")
	if err := os.WriteFile(fixture, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$YQM_TEST_TERMINAL_ARGS\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	tool := filepath.Join(directory, "Claude CLI", "claude")
	service := NewToolAuth()
	defer service.Close()
	if err := service.OpenClaudeLoginTerminal(t.Context(), &acpModel{brand: acpClaude, tool: tool}); err != nil {
		t.Fatal(err)
	}
	for range 100 {
		data, err := os.ReadFile(marker)
		if err == nil && strings.HasSuffix(string(data), "\n"+tool+"\nauth\nlogin\n") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("系统终端未收到完整命令参数")
}
