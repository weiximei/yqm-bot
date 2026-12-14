package localprogram

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestFindProgramFallback 验证 PATH 优先、补查 ~/.local/bin 和显式路径失败行为。
func TestFindProgramFallback(t *testing.T) {
	home, primary := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", primary)
	fallback := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(fallback, 0700); err != nil {
		t.Fatal(err)
	}
	name := "yqm-program-fixture"
	file := name
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	found := filepath.Join(fallback, file)
	if err := os.WriteFile(found, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if actual, err := Find(name); err != nil || actual != found {
		t.Fatalf("fallback = %q, %v; want %q", actual, err, found)
	}
	if actual, err := Find(filepath.Join(primary, file)); err == nil {
		t.Fatalf("replaced explicit path with %q", actual)
	}
	expected := filepath.Join(primary, file)
	if err := os.WriteFile(expected, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if actual, err := Find(name); err != nil || actual != expected {
		t.Fatalf("PATH = %q, %v; want %q", actual, err, expected)
	}
	path := strings.TrimPrefix(WithPath([]string{"PATH=" + primary})[0], "PATH=")
	if !strings.HasPrefix(path, primary+string(os.PathListSeparator)) ||
		!containsProgramDirectory(filepath.SplitList(path), fallback) {
		t.Fatalf("child PATH lacks ordered search directories: %q", path)
	}
}
