package testingworkbench

import (
	"context"
	"database/sql"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
)

// RegisterAgentWorkspace 同时保存 Agent 项目目录与其无环境的测试项目，产物目录独立分配。
// 任一 SQLite 写入失败则回滚两条记录。项目镜像只在事务提交后写入。
//
//	item, err := service.RegisterAgentWorkspace(ctx, workspaceService, draft, false)
func (s *Service) RegisterAgentWorkspace(ctx context.Context, workspaces *workspace.Service, draft workspace.Workspace, create bool) (workspace.Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return workspaces.RegisterAgentWorkspace(ctx, draft, create, func(ctx context.Context, tx *sql.Tx, item workspace.Workspace) (func(), error) {
		p := newWorkspaceProject(item)
		if err := s.repo.registerWorkspaceProject(ctx, tx, &p); err != nil {
			return nil, err
		}
		return func() { s.archiveProject(p) }, nil
	})
}

// newWorkspaceProject 通过统一规则创建关联项目，测试环境由用户配置。
func newWorkspaceProject(item workspace.Workspace) Project {
	return Project{
		ID: newID(), Revision: 1, Name: item.Name, WorkspaceID: &item.ID,
		Kind: ProjectManaged, Environments: []Environment{},
	}
}

// restoreWorkspaceProjects 在启动阶段一次性接续旧登记，提交后写入测试产物的项目镜像。
func (s *Service) restoreWorkspaceProjects(ctx context.Context) error {
	created, err := s.repo.restoreWorkspaceProjects(ctx, missingWorkspaceProjects)
	if err != nil {
		return err
	}
	for _, project := range created {
		s.archiveProject(project)
	}
	return nil
}

// missingWorkspaceProjects 用工作空间 ID 去重，按注册表顺序为普通目录生成测试项目。
// 独立任务沿用其父项目。已关联项目的配置保留原值。
func missingWorkspaceProjects(workspaces []workspace.Workspace, projects []Project) []Project {
	linked := make(map[string]struct{}, len(projects))
	for _, project := range projects {
		if project.WorkspaceID != nil {
			linked[*project.WorkspaceID] = struct{}{}
		}
	}
	var created []Project
	for _, item := range workspaces {
		if _, exists := linked[item.ID]; exists || item.Worktree != nil {
			continue
		}
		project := newWorkspaceProject(item)
		assignProjectDirectory(&project, projects)
		projects = append(projects, project)
		created = append(created, project)
	}
	return created
}
