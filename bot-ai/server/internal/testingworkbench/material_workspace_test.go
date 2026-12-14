package testingworkbench

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"github.com/google/uuid"
)

// TestMaterialDirectoryScope 核对旧项目请求兼容、工作空间归属、修订与相对路径约束。
func TestMaterialDirectoryScope(t *testing.T) {
	s, _, project, _ := setupService(t)
	ctx := t.Context()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "rules.md"), []byte("# 验收规则"), 0600); err != nil {
		t.Fatal(err)
	}
	registry := workspace.New(s.repo.db)
	item, err := registry.SaveWorkspace(ctx, workspace.Workspace{ID: uuid.NewString(), Name: "项目目录", Root: root})
	if err != nil {
		t.Fatal(err)
	}
	missing := uuid.NewString()
	project.WorkspaceID = &missing
	if _, err := s.SaveProject(ctx, project); !errors.Is(err, ErrInput) {
		t.Fatalf("不存在的公共目录应被拒绝，实际 %v", err)
	}
	project.WorkspaceID = &item.ID
	project, err = s.SaveProject(ctx, project)
	if err != nil {
		t.Fatal(err)
	}
	// 旧客户端省略新增字段时仍可正常编辑环境，保留既有工作空间。
	project.WorkspaceID = nil
	project, err = s.SaveProject(ctx, project)
	if err != nil || project.WorkspaceID == nil || *project.WorkspaceID != item.ID {
		t.Fatalf("兼容保存未保留原关联，实际 %+v，%v", project, err)
	}
	task, err := s.SaveTask(ctx, DevelopmentTask{
		ProjectID: project.ID, EnvironmentID: project.Environments[0].ID, Name: "目录导入",
	})
	if err != nil {
		t.Fatal(err)
	}
	view, err := s.BrowseMaterialDirectory(ctx, task.ID, MaterialDirectorySelection{WorkspaceID: item.ID})
	if err != nil || len(view.Directories) != 1 || view.Directories[0].Path != "docs" {
		t.Fatalf("根目录应只列出项目下的 docs，实际 %+v，%v", view, err)
	}
	selection := MaterialDirectorySelection{WorkspaceID: item.ID, WorkspaceVersion: view.WorkspaceVersion}
	for _, path := range []string{"", "../docs", item.Root, ".private"} {
		selection.Path = path
		if _, err := s.ImportMaterialDirectory(ctx, task.ID, selection, ""); !errors.Is(err, ErrInput) {
			t.Errorf("无效目录 %q 应被拒绝，实际 %v", path, err)
		}
	}
	selection.Path, selection.WorkspaceID = "docs", uuid.NewString()
	if _, err := s.ImportMaterialDirectory(ctx, task.ID, selection, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("其他工作空间应被拒绝，实际 %v", err)
	}
	selection.WorkspaceID = item.ID
	item.Name = "更新过的项目目录"
	item, err = registry.SaveWorkspace(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportMaterialDirectory(ctx, task.ID, selection, ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("过期选择应被拒绝，实际 %v", err)
	}
	selection.WorkspaceVersion = item.Version
	imported, err := s.ImportMaterialDirectory(ctx, task.ID, selection, "")
	if err != nil || len(imported.Materials) != 1 || imported.Materials[0].Name != "docs/rules.md" {
		t.Fatalf("有效子目录应导入相对路径，实际 %+v，%v", imported.Materials, err)
	}
	imported, err = s.ImportMaterialDirectory(ctx, task.ID, selection, "")
	if err != nil || len(imported.Materials) != 1 {
		t.Fatalf("重复导入应复用现有文件快照，实际 %+v，%v", imported.Materials, err)
	}
}
