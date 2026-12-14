package visualization

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestArchiveAcrossChunks 验证引用可跨增量、归档与临时目录独立，原路径不会出现在回复中。
func TestArchiveAcrossChunks(t *testing.T) {
	home := t.TempDir()
	var body strings.Builder
	turn, err := New(home).Start(t.Context(), func(text string) error {
		body.WriteString(text)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer turn.Close()
	path := filepath.Join(turn.Directory(), "chart.html")
	const html = `<button type="button">切换季度</button>`
	if err := os.WriteFile(path, []byte(html), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(reference{Path: path, Title: "季度图", Mode: wideMode})
	if err != nil {
		t.Fatal(err)
	}
	for _, chunk := range []string{"前文\n", referenceStart[:3], referenceStart[3:] + string(data[:10]), string(data[10:]) + referenceEnd, "\n后文"} {
		if err := turn.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := turn.Finish(); err != nil {
		t.Fatal(err)
	}
	turn.Close()
	text := body.String()
	if strings.Contains(text, path) || !strings.HasPrefix(text, "前文\n") || !strings.HasSuffix(text, "\n后文") {
		t.Fatalf("回复边界错误: %q", text)
	}
	_, marker, ok := strings.Cut(text, archiveStart)
	if !ok {
		t.Fatal("没有归档引用")
	}
	encoded, _, _ := strings.Cut(marker, referenceEnd)
	var saved artifact
	if err := json.Unmarshal([]byte(encoded), &saved); err != nil || saved.Mode != wideMode || saved.Title != "季度图" {
		t.Fatalf("归档引用错误: %v %+v", err, saved)
	}
	restored, err := New(home).Read(t.Context(), saved.ID)
	if err != nil || restored != html {
		t.Fatalf("重建归档后读取失败: %q %v", restored, err)
	}
}

// TestRejectExternalFile 验证消息不能把无关本机文件、链接或不完整引用移交给浏览器。
func TestRejectExternalFile(t *testing.T) {
	home := t.TempDir()
	var body strings.Builder
	storage := New(home)
	turn, err := storage.Start(t.Context(), func(text string) error {
		body.WriteString(text)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer turn.Close()
	external := filepath.Join(home, "external.html")
	if err := os.WriteFile(external, []byte("<p>private</p>"), 0600); err != nil {
		t.Fatal(err)
	}
	paths := []string{external}
	link := filepath.Join(turn.Directory(), "link.html")
	if os.Symlink(external, link) == nil {
		paths = append(paths, link)
	}
	for _, path := range paths {
		data, err := json.Marshal(reference{Path: path})
		if err != nil {
			t.Fatal(err)
		}
		if err := turn.Write(referenceStart + string(data) + referenceEnd); err != nil {
			t.Fatal(err)
		}
	}
	if err := turn.Write(referenceStart + "incomplete"); err != nil {
		t.Fatal(err)
	}
	if err := turn.Finish(); err != nil {
		t.Fatal(err)
	}
	if text := body.String(); text != strings.Repeat(unavailableText, len(paths)+1) {
		t.Fatalf("文件路径或不完整产物进入回复: %q", text)
	}
	if _, err := storage.Read(context.Background(), "../external"); err == nil {
		t.Fatal("归档允许非 UUID 路径")
	}
}
