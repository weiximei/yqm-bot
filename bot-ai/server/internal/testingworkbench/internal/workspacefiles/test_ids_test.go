package workspacefiles

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// TestFindTestIDs 验证普通静态声明和受限证据，确保隐藏项、依赖和动态表达式不进入结果。
func TestFindTestIDs(t *testing.T) {
	root := t.TempDir()
	sources := map[string]string{
		"src/Orders.vue": `<template>
<!-- <i data-testid="commented"></i> -->
<div title="contains data-testid='quoted'">
  <button
    data-testid="order.status"
    title="private-other-attribute"
  />
  <div :data-testid="'bound'"></div>
</div>
</template>`,
		"src/OrderItem.tsx":   `<div><span data-testid={'order.row'}></span><i data-testid={dynamic}></i><i data-testid={variable ? 'expression' : 'next'} /></div>`,
		"src/auth.html":       `<form data-testid="login"></form>`,
		"tests/orders.vue":    `<div data-testid="test-only"></div>`,
		"src/UI.spec.tsx":     `<i data-testid="test-source"></i>`,
		"node_modules/x.html": `<div data-testid="dependency"></div>`,
		".config/secret.html": `<div data-testid="hidden"></div>`,
		".env":                `<div data-testid="local-setting"></div>`,
	}
	for relative, content := range sources {
		file := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS != "windows" {
		outside := t.TempDir()
		if err := os.WriteFile(filepath.Join(outside, "remote.html"), []byte(`<i data-testid="outside"></i>`), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(root, "remote")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(outside, "remote.html"), filepath.Join(root, "remote.html")); err != nil {
			t.Fatal(err)
		}
	}
	result, err := FindTestIDs(t.Context(), root, "Orders order")
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(result.Matches))
	for _, match := range result.Matches {
		ids = append(ids, match.TestID)
	}
	if !slices.Equal(ids, []string{"order.status", "order.row", "login"}) {
		t.Fatalf("定位证据或相关性顺序不符，实际 %+v", result)
	}
	expected := SourceTestID{TestID: "order.status", Path: "src/Orders.vue", Line: 5, Element: "button", Snippet: `data-testid="order.status"`}
	if result.Matches[0] != expected {
		t.Fatalf("模型只应收到实际属性及相对来源，实际 %+v", result.Matches[0])
	}
}
