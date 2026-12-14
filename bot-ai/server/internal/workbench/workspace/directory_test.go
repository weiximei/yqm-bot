package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestBrowseDirectoryFromHome 检查默认目录、直接子目录上限和已取消请求。
func TestBrowseDirectoryFromHome(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("USERPROFILE", root)
	for index := range directoryResultLimit + 1 {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("项目 %03d", index)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	service := New(nil)
	view, err := service.BrowseDirectory(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := filepath.EvalSymlinks(root)
	if err != nil || view.Path != actual {
		t.Fatalf("默认目录为 %q，预期为 %q，解析错误为 %v", view.Path, actual, err)
	}
	if !view.Truncated || len(view.Directories) != directoryResultLimit {
		t.Fatalf("超大目录返回数为 %d，部分结果状态为 %v", len(view.Directories), view.Truncated)
	}
	for _, entry := range view.Directories {
		if filepath.Dir(entry.Path) != view.Path {
			t.Fatal("仅能返回当前目录的直接子目录")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := service.BrowseDirectory(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消请求的错误为 %v", err)
	}
}
