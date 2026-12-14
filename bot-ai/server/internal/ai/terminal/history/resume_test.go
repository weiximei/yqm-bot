package history

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestLegacyTerminalResume 核对两种旧归档的身份匹配与歧义拒绝。
func TestLegacyTerminalResume(t *testing.T) {
	at := time.Now().Truncate(time.Second)
	archive := uuid.New()
	const request = "继续上一轮"
	directory := t.TempDir()
	t.Run("Codex 原生消息与项目", func(t *testing.T) {
		root, native := t.TempDir(), uuid.NewString()
		day := at.Local().Format("2006/01/02")
		path := filepath.Join(root, day, "rollout-test-"+native+".jsonl")
		messageID := uuid.NewString()
		writeResumeFixture(t, path,
			map[string]any{"type": "session_meta", "payload": map[string]any{"id": native, "cwd": directory}},
			map[string]any{"type": "event_msg", "timestamp": at.Format(time.RFC3339Nano), "payload": map[string]any{
				"type": "item_completed", "thread_id": native,
				"item": map[string]any{"type": "UserMessage", "id": messageID, "content": request},
			}},
		)
		resume := ResumeHistory{ArchiveID: archive.String(), FirstTurnID: uuid.NewSHA1(archive, []byte(messageID)).String(), FirstRequest: request, FirstSavedAt: at.UnixMilli()}
		source := Transcript{root: root, format: HistoryCodex, namespace: archive, session: HistorySession{ID: archive.String(), Directory: directory}}
		if !source.locateResume(t.Context(), nil, resume) || source.nativeID != native || source.cursor == 0 {
			t.Fatal("旧 Codex 记录未绑定到原生会话与追加游标")
		}
	})
	t.Run("Antigravity 同时同内容时拒绝猜测", func(t *testing.T) {
		base := t.TempDir()
		root := filepath.Join(base, "brain")
		db, err := sql.Open("sqlite", filepath.Join(base, "conversation_summaries.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec(`CREATE TABLE conversation_summaries (conversation_id TEXT PRIMARY KEY, workspace_uris TEXT)`); err != nil {
			t.Fatal(err)
		}
		var paths []string
		for range 2 {
			native := uuid.NewString()
			path := filepath.Join(root, native, ".system_generated", "logs", "transcript_full.jsonl")
			paths = append(paths, path)
			writeResumeFixture(t, path, map[string]any{
				"step_index": 0, "type": "USER_INPUT", "source": "USER_EXPLICIT", "content": request, "created_at": at.Format(time.RFC3339Nano),
			})
			uri := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(directory), "/")}
			workspaces, _ := json.Marshal([]string{uri.String()})
			if _, err := db.Exec(`INSERT INTO conversation_summaries VALUES (?,?)`, native, string(workspaces)); err != nil {
				t.Fatal(err)
			}
		}
		resume := ResumeHistory{ArchiveID: archive.String(), FirstTurnID: uuid.NewSHA1(archive, []byte("0")).String(), FirstRequest: request, FirstSavedAt: at.UnixMilli()}
		source := Transcript{root: root, format: HistoryAntigravity, namespace: archive, session: HistorySession{ID: archive.String(), Directory: directory}}
		if source.locateResume(t.Context(), nil, resume) {
			t.Fatal("存在两个不可区分的来源时不得恢复")
		}
		if err := os.Remove(paths[1]); err != nil {
			t.Fatal(err)
		}
		if !source.locateResume(t.Context(), nil, resume) {
			t.Fatal("可唯一校验的旧 Antigravity 记录应能恢复")
		}
		if _, err := db.Exec(`DELETE FROM conversation_summaries WHERE conversation_id=?`, source.nativeID); err != nil {
			t.Fatal(err)
		}
		writeResumeFixture(t, filepath.Join(base, "cache", "last_conversations.json"), map[string]any{directory: source.nativeID})
		if !source.locateResume(t.Context(), nil, resume) {
			t.Fatal("摘要尚未落盘时应能用原生缓存核验工作目录")
		}
	})
}

// writeResumeFixture 在测试自己的目录写入原生 JSONL 片段。
func writeResumeFixture(t *testing.T, path string, records ...map[string]any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	writer := json.NewEncoder(file)
	for _, record := range records {
		if err := writer.Encode(record); err != nil {
			t.Fatal(err)
		}
	}
}
