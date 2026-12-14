package agent

import (
	"context"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/filereference"
)

// FileWorkspace 返回 Agent 会话当前检出的登记目录，临时会话返回空目录。
//
//	root, err := service.FileWorkspace(ctx, session.ID)
func (service *Service) FileWorkspace(ctx context.Context, id string) (filereference.Workspace, error) {
	session, err := service.repository.session(ctx, id)
	if err != nil || session.WorkspaceID == "" {
		return filereference.Workspace{}, err
	}
	item, err := service.repository.workspace(ctx, session.WorkspaceID)
	if err != nil {
		return filereference.Workspace{}, err
	}
	root, err := ai.WorkspacePath(item.Root)
	if err != nil || root != item.Root {
		return filereference.Workspace{}, ai.ErrWorkspaceUnavailable
	}
	return filereference.Workspace{Root: root, Name: item.Name, Key: item.ID}, nil
}
