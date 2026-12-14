package localprogram

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPackageEntry 验证 Node 包清单不能把启动入口指向工具目录之外。
func TestPackageEntry(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "package")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{filepath.Join(dir, "cli.cjs"), filepath.Join(base, "outside.cjs")} {
		if err := os.WriteFile(file, []byte(""), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		name     string
		manifest string
		want     bool
	}{
		{"已知 package 和本地入口", `{"name":"@moonshot-ai/kimi-code","version":"2.9.1","bin":{"kimi":"cli.cjs"}}`, true},
		{"拒绝逃逸目录", `{"name":"@moonshot-ai/kimi-code","version":"2.9.1","bin":{"kimi":"../outside.cjs"}}`, false},
		{"拒绝同名不同来源", `{"name":"unrelated","version":"2.9.1","bin":{"kimi":"cli.cjs"}}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(test.manifest), 0600); err != nil {
				t.Fatal(err)
			}
			entry, version := PackageEntry(dir, "@moonshot-ai/kimi-code", "kimi")
			if test.want && (entry != filepath.Join(dir, "cli.cjs") || version != "2.9.1") {
				t.Fatalf("有效包入口未载入：%q %q", entry, version)
			}
			if !test.want && (entry != "" || version != "") {
				t.Fatalf("不能使用无效入口：%q %q", entry, version)
			}
		})
	}
}
