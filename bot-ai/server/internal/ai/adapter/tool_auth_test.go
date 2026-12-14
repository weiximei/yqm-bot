//go:build darwin || linux

package adapter

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/google/uuid"
)

// TestNativeCodexAuth 验证设备码限于本机流程、终态复查、退出以及进程取消。
func TestNativeCodexAuth(t *testing.T) {
	directory := t.TempDir()
	marker := filepath.Join(directory, "signed-in")
	path := filepath.Join(directory, "codex")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("YQM_AUTH_TEST_MARKER", marker)
	script := `#!/bin/sh
case "$1 $2" in
  "--version ") printf 'codex-cli 1.2.3\n' ;;
  "login status") if [ -f "$YQM_AUTH_TEST_MARKER" ]; then printf 'Logged in using ChatGPT\n'; else printf 'Not logged in\n'; exit 1; fi ;;
  "login --device-auth")
    printf 'https://evil.example/codex/device\nhttps://auth.openai.com/codex/device\nABCD-1234\n'
    until [ -f "$YQM_AUTH_TEST_MARKER" ]; do sleep 0.05; done ;;
  "logout ") rm -f "$YQM_AUTH_TEST_MARKER" ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	model := &acpModel{brand: acpCodex, tool: path}
	auth := NewToolAuth()
	defer auth.Close()
	id := uuid.NewString()
	if _, err := auth.Start(model, ai.ProviderCodex, id); err != nil {
		t.Fatal(err)
	}
	wait := func(done func(LoginView) bool) LoginView {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			view, err := auth.State(ai.ProviderCodex, id)
			if err != nil {
				t.Fatal(err)
			}
			if done(view) {
				return view
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("timed out waiting for authentication state")
		return LoginView{}
	}
	view := wait(func(view LoginView) bool { return view.Code != "" })
	if view.URL != "https://auth.openai.com/codex/device" || view.Code != "ABCD-1234" {
		t.Fatalf("unexpected public login info: %+v", view)
	}
	if _, err := auth.Logout(t.Context(), model, ai.ProviderCodex); !errors.Is(err, ErrToolAuthBusy) {
		t.Fatalf("logout while login was accepted: %v", err)
	}
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	view = wait(func(view LoginView) bool { return view.State == LoginConfirmed })
	if view.Code != "" || view.URL != "" {
		t.Fatal("finished login exposed temporary credentials")
	}
	diagnostic, err := auth.Logout(t.Context(), model, ai.ProviderCodex)
	if err != nil || diagnostic.Status != DiagnosticSignedOut {
		t.Fatalf("did not confirm logout: %+v, %v", diagnostic, err)
	}
	id = uuid.NewString()
	if _, err := auth.Start(model, ai.ProviderCodex, id); err != nil {
		t.Fatal(err)
	}
	wait(func(view LoginView) bool { return view.URL != "" })
	view, err = auth.Cancel(ai.ProviderCodex, id)
	if err != nil || view.State != LoginCancelled || view.URL != "" {
		t.Fatalf("bad cancellation: %+v, %v", view, err)
	}
}
