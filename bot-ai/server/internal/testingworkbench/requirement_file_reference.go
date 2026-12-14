package testingworkbench

import (
	"context"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/filereference"
)

// RequirementFileWorkspace 返回「需求转测试」所属项目当前关联的工作空间。
//
//	root, err := service.RequirementFileWorkspace(ctx, project.ID)
func (s *Service) RequirementFileWorkspace(ctx context.Context, projectID string) (filereference.Workspace, error) {
	var project Project
	if err := s.repo.get(ctx, projectDoc, projectID, &project); err != nil {
		return filereference.Workspace{}, err
	}
	if project.WorkspaceID == nil || *project.WorkspaceID == "" {
		return filereference.Workspace{}, nil
	}
	item, err := s.registeredWorkspace(ctx, *project.WorkspaceID)
	if err != nil {
		return filereference.Workspace{}, err
	}
	if err := checkRegisteredWorkspace(ctx, item); err != nil {
		return filereference.Workspace{}, err
	}
	return filereference.Workspace{Root: item.Root, Name: item.Name, Key: item.ID}, nil
}
