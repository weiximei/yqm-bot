package workspace

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"github.com/google/uuid"
)

// Workspace 是公共设置读写的本机工作空间记录。
type Workspace = storage.Workspace

// Workspaces 返回最多 50 个已确认的本机工作空间。
//
//	items, err := service.Workspaces(ctx)
func (service *Service) Workspaces(ctx context.Context) ([]Workspace, error) {
	return service.repository.workspaces(ctx)
}

// SaveWorkspace 验证可访问的本机目录并原子保存其元数据，不建立目录或授权。
//
//	workspace, err := service.SaveWorkspace(ctx, draft)
func (service *Service) SaveWorkspace(ctx context.Context, value Workspace) (Workspace, error) {
	return service.saveWorkspace(ctx, value, false, nil)
}

// CreateWorkspace 在已存在的本机父目录中排他创建一个项目，并登记其元数据。
func (service *Service) CreateWorkspace(ctx context.Context, value Workspace) (Workspace, error) {
	return service.saveWorkspace(ctx, value, true, nil)
}

// ProjectRegistration 在注册事务中写入关联业务记录，回调可返回提交后执行的产物镜像。
type ProjectRegistration func(context.Context, *sql.Tx, Workspace) (afterCommit func(), err error)

// RegisterAgentWorkspace 登记 Agent 的新项目及其依赖记录。已有项目重试复用原登记。
//
//	item, err := projects.RegisterAgentWorkspace(ctx, draft, createDirectory, register)
func (service *Service) RegisterAgentWorkspace(ctx context.Context, value Workspace, create bool, register ProjectRegistration) (Workspace, error) {
	if value.Version != 0 || register == nil {
		return Workspace{}, fmt.Errorf("%w: 只能为新登记目录创建测试项目", conversation.ErrInput)
	}
	return service.saveWorkspace(ctx, value, create, register)
}

// saveWorkspace 共用登记校验，创建时只在成功核对注册表后写出一个子目录。
func (service *Service) saveWorkspace(ctx context.Context, value Workspace, create bool, register ProjectRegistration) (Workspace, error) {
	id, err := uuid.Parse(value.ID)
	value.Name = strings.TrimSpace(value.Name)
	if err != nil || id.String() != value.ID || value.Name == "" || displaytext.Length(value.Name) > 40 ||
		strings.ContainsRune(value.Name, 0) || displaytext.Length(value.Root) > 2000 || value.Version < 0 || value.Worktree != nil {
		return Workspace{}, fmt.Errorf("%w: 请填写有效的空间名称与根目录", conversation.ErrInput)
	}
	rootInput := strings.TrimSpace(value.Root)
	var root string
	if create {
		if value.Version != 0 || value.Name == "." || value.Name == ".." ||
			strings.ContainsAny(value.Name, `/\:<>"|?*`) || strings.HasSuffix(value.Name, ".") {
			return Workspace{}, fmt.Errorf("%w: 请输入有效的项目目录名", conversation.ErrInput)
		}
		var parent string
		parent, err = ai.WorkspacePath(rootInput)
		root = filepath.Join(parent, value.Name)
	} else {
		root, err = ai.WorkspacePath(rootInput)
	}
	if err != nil {
		return Workspace{}, fmt.Errorf("%w: 请输入当前系统存在的本机绝对目录", conversation.ErrInput)
	}
	value.Root = root
	var created bool
	var afterCommit func()
	err = service.repository.writeWorkspaces(ctx, func(tx workspaceTransaction) error {
		items, err := tx.list(ctx)
		if err != nil {
			return err
		}
		var version int64
		for _, item := range items {
			if item.ID == value.ID {
				if item.Worktree != nil {
					return fmt.Errorf("%w: 独立工作区由任务管理", conversation.ErrInput)
				}
				if (create || register != nil) && item.Root == root && item.Name == value.Name {
					value = item
					return nil
				}
				version = item.Version
			} else if displaytext.Fold(item.Name) == displaytext.Fold(value.Name) {
				return fmt.Errorf("%w: 已有同名工作空间", conversation.ErrInput)
			}
		}
		if value.Version != version {
			return conversation.ErrSettingsConflict
		}
		if version == 0 && len(items) >= 50 {
			return fmt.Errorf("%w: 已达到 50 个工作空间的上限", conversation.ErrInput)
		}
		if create {
			if err := os.Mkdir(root, 0o700); err != nil {
				return fmt.Errorf("%w: 无法创建项目目录，请检查位置、访问权限或同名目录", conversation.ErrInput)
			}
			created = true
		}
		if err := tx.save(ctx, value, version); err != nil {
			return err
		}
		value.Version++
		if register != nil {
			afterCommit, err = register(ctx, tx.tx, value)
			return err
		}
		return nil
	})
	if err != nil && created {
		// 只清理由此次事务创建且仍为空的目录。
		_ = os.Remove(root)
	}
	if err == nil && afterCommit != nil {
		afterCommit()
	}
	return value, err
}
