package adapter

import (
	"context"
	"os"
	"runtime"
	"testing"
)

// TestConnectionDiagnostic 验证受限版本输出、明确退出状态、其他程序故障和缺失。
func TestConnectionDiagnostic(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("夹具使用 POSIX 可执行脚本")
	}
	dir := t.TempDir()
	for name, definition := range map[string]struct {
		body   string
		status Diagnostic
	}{
		"signed-out": {"echo 'Not logged in' >&2; exit 1", DiagnosticSignedOut},
		"signed-in":  {"echo 'Logged in using ChatGPT'", DiagnosticAuthenticated},
		"broken":     {"echo 'Unexpected error' >&2; exit 1", DiagnosticCheckFailed},
	} {
		t.Run(name, func(t *testing.T) {
			tool := dir + "/" + name
			body := "#!/bin/sh\nif [ \"$1\" = '--version' ]; then echo 'codex-cli 1.2.3'; exit 0; fi\n" + definition.body + "\n"
			if err := os.WriteFile(tool, []byte(body), 0700); err != nil {
				t.Fatal(err)
			}
			got := Check(context.Background(), &acpModel{brand: acpCodex, tool: tool})
			if got.Status != definition.status || got.Version != "1.2.3" || got.CheckedAt.IsZero() {
				t.Fatalf("got %+v", got)
			}
		})
	}
	if got := Check(context.Background(), &acpModel{brand: acpCodex}); got.Status != DiagnosticMissing {
		t.Fatalf("got %+v", got)
	}
}
