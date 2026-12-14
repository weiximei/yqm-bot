package serverconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/terminal"
)

// TestStorePersistsBackend 验证局部更新保持其它字段，并验证重新加载和失败后保留旧值。
func TestStorePersistsBackend(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, fileName)
	if err := os.WriteFile(path, []byte(`{"ptyBackend":"invalid","future":{"keep":true}}`), 0600); err != nil {
		t.Fatal(err)
	}
	store := Load(root)
	if got := store.Backend(); got != terminal.BackendAuto {
		t.Fatalf("invalid backend did not fall back: %q", got)
	}
	if err := store.SetBackend(terminal.BackendGo); err != nil {
		t.Fatal(err)
	}
	if reloaded := Load(root); reloaded.Backend() != terminal.BackendGo || reloaded.instanceID == store.instanceID {
		t.Fatalf("configuration or instance identity not reloaded: %+v", reloaded.Snapshot())
	}
	data, err := readFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var future map[string]bool
	if err := json.Unmarshal(data["future"], &future); err != nil || !future["keep"] {
		t.Fatalf("unrelated setting overwritten: %s, %v", data["future"], err)
	}
	store.file = filepath.Join(root, "missing", fileName)
	if err := store.SetBackend(terminal.BackendNode); err == nil || store.Backend() != terminal.BackendGo {
		t.Fatalf("failed save replaced current backend: %v, %s", err, store.Backend())
	}
}
