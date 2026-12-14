package browser

import (
	"os"
	"path/filepath"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/projectfs"
)

// TestProjectEvidenceLocations 验证旧报告证据和项目目录下的新证据同时可读。
func TestProjectEvidenceLocations(t *testing.T) {
	root := t.TempDir()
	files := projectfs.New(root)
	driver := New(files, "", root)
	oldPath := filepath.Join(root, "testing", "artifacts", "old")
	if err := os.MkdirAll(oldPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldPath, "0-0.png"), []byte("已有证据"), 0o600); err != nil {
		t.Fatal(err)
	}
	old, err := driver.Artifact(testingworkbench.Run{ID: "old"}, "0-0.png")
	if err != nil || string(old) != "已有证据" {
		t.Fatalf("旧报告证据读取错误：%q %v", old, err)
	}

	const directory = "yqm-site-java"
	if err := files.SaveProjectFile(directory, "runs/new/0-0.png", []byte("本轮证据")); err != nil {
		t.Fatal(err)
	}
	current, err := driver.Artifact(testingworkbench.Run{ID: "new", ProjectDirectory: directory}, "0-0.png")
	if err != nil || string(current) != "本轮证据" {
		t.Fatalf("项目报告证据读取错误：%q %v", current, err)
	}
	if err := files.SaveProjectFile(directory, "../project.json", []byte("无效路径")); err == nil {
		t.Fatal("拒绝写出项目目录")
	}
}
