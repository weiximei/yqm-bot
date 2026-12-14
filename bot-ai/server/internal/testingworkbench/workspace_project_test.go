package testingworkbench

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"github.com/google/uuid"
)

// TestRegisterAgentWorkspace 核对新建失败回滚，以及同一次确认重试只产生一个测试项目。
func TestRegisterAgentWorkspace(t *testing.T) {
	s, _, original, _ := setupService(t)
	ctx := t.Context()
	registry := workspace.New(s.repo.db)
	parent := t.TempDir()
	draft := workspace.Workspace{ID: uuid.NewString(), Name: original.Name, Root: parent}
	// 在目录已经创建后令测试项目写入失败，确认空间登记和新目录都回滚。
	if _, err := s.repo.db.ExecContext(ctx, `CREATE TEMP TRIGGER reject_agent_project BEFORE INSERT ON testing_documents
		WHEN NEW.kind='project' BEGIN SELECT RAISE(ABORT, 'fixture write failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterAgentWorkspace(ctx, registry, draft, true); err == nil {
		t.Fatal("项目写入失败时不应确认目录登记")
	}
	if _, err := os.Stat(filepath.Join(parent, original.Name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("失败后应清理新建的空目录，实际 %v", err)
	}
	spaces, err := registry.Workspaces(ctx)
	if err != nil || len(spaces) != 0 {
		t.Fatalf("失败后应回滚工作空间登记，实际 %+v，%v", spaces, err)
	}
	if _, err := s.repo.db.ExecContext(ctx, "DROP TRIGGER reject_agent_project"); err != nil {
		t.Fatal(err)
	}
	item, err := s.RegisterAgentWorkspace(ctx, registry, draft, true)
	if err != nil {
		t.Fatal(err)
	}
	retried, err := s.RegisterAgentWorkspace(ctx, registry, draft, true)
	if err != nil || retried.ID != item.ID || retried.Version != item.Version {
		t.Fatalf("重试应复用初次登记，实际 %+v，%v", retried, err)
	}
	projects, err := list[Project](ctx, s.repo, projectDoc, -1)
	if err != nil || len(projects) != 2 {
		t.Fatalf("应只自动创建一次，实际 %+v，%v", projects, err)
	}
	for _, project := range projects {
		if project.ID == original.ID {
			continue
		}
		if project.Name != draft.Name || project.WorkspaceID == nil || *project.WorkspaceID != item.ID ||
			len(project.Environments) != 0 || project.Directory == original.Directory {
			t.Errorf("同名测试项目应使用独立产物目录，无默认测试地址，实际 %+v", project)
		}
	}
}

// TestRestoreWorkspaceProjects 验证补建失败回滚、已有关系按 ID 去重以及跳过独立任务。
func TestRestoreWorkspaceProjects(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := NewRepository(db)
	registry := workspace.New(db)
	for _, name := range []string{"旧项目一", "旧项目二", "已有关系"} {
		item, err := registry.SaveWorkspace(ctx, workspace.Workspace{ID: uuid.NewString(), Name: name, Root: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		if name == "已有关系" {
			project := newWorkspaceProject(item)
			project.Name = "已改名的测试项目"
			if err := repo.save(ctx, projectDoc, project.ID, project); err != nil {
				t.Fatal(err)
			}
		}
	}
	task := workspace.Workspace{
		ID: uuid.NewString(), Name: "独立工作区", Root: t.TempDir(),
		Worktree: &storage.WorkspaceWorktree{ProjectID: uuid.NewString()},
	}
	if err := storage.Write(ctx, db, func(tx *sql.Tx) error {
		return storage.SaveWorkbenchSetting(ctx, tx, task.ID, storage.WorkspaceSettingKind, 0, task)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TEMP TRIGGER reject_workspace_restore BEFORE INSERT ON testing_documents
		WHEN NEW.id='settings:workspace-projects-restore-v1' BEGIN SELECT RAISE(ABORT, 'fixture write failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.restoreWorkspaceProjects(ctx, missingWorkspaceProjects); err == nil {
		t.Fatal("完成标记写入失败时应回滚已补建项目")
	}
	projects, err := list[Project](ctx, repo, projectDoc, -1)
	if err != nil || len(projects) != 1 {
		t.Fatalf("回滚后仅应保留原关联，实际 %+v，%v", projects, err)
	}
	if _, err := db.ExecContext(ctx, "DROP TRIGGER reject_workspace_restore"); err != nil {
		t.Fatal(err)
	}
	created, err := repo.restoreWorkspaceProjects(ctx, missingWorkspaceProjects)
	if err != nil || len(created) != 2 {
		t.Fatalf("仅应补建缺少测试项目的普通工作空间，实际 %+v，%v", created, err)
	}
	for _, project := range created {
		if project.Name != "旧项目一" && project.Name != "旧项目二" {
			t.Errorf("意外补建项目 %q", project.Name)
		}
	}
	if again, err := repo.restoreWorkspaceProjects(ctx, missingWorkspaceProjects); err != nil || len(again) != 0 {
		t.Fatalf("再次启动应跳过已完成的补建，实际 %+v，%v", again, err)
	}
}
