package workspace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/gittool"
)

// WorktreeInput 是已明确请求的新建独立任务。
type WorktreeInput struct {
	// ID 由发起方生成，重试须复用。
	ID string `json:"id"`
	// Name 是任务名。
	Name string `json:"name"`
	// Base 是用户确认的完整基准提交。
	Base string `json:"base"`
}

// Find 从项目登记读取指定工作空间。
func (service *Service) Find(ctx context.Context, id string) (Workspace, error) {
	item, err := storage.LookupWorkspace(ctx, service.repository.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return item, conversation.ErrMissing
	}
	return item, err
}

// CreateTaskWorktree 将 Git 检出登记到现有工作空间注册表，Bot 和 Agent 可共用该身份。
//
//	item, err := projects.CreateTaskWorktree(ctx, git, dataDir, projectID, input)
func (service *Service) CreateTaskWorktree(ctx context.Context, git *gittool.Service, dataDir, projectID string, input WorktreeInput) (Workspace, error) {
	name := strings.TrimSpace(input.Name)
	if !conversation.ValidID(input.ID) || name == "" || displaytext.Length(name) > 40 || strings.ContainsRune(name, 0) {
		return Workspace{}, fmt.Errorf("%w: 请输入独立任务名称", conversation.ErrInput)
	}
	service.worktreeChanges.Lock()
	defer service.worktreeChanges.Unlock()
	previous, err := service.Find(ctx, input.ID)
	if err == nil {
		if previous.Worktree == nil || previous.Worktree.ProjectID != projectID || previous.Worktree.Base != input.Base || previous.Name != name {
			return Workspace{}, conversation.ErrSettingsConflict
		}
		return previous, ValidateTaskWorkspace(ctx, previous)
	}
	if !errors.Is(err, conversation.ErrMissing) {
		return Workspace{}, err
	}
	exists, err := service.repository.seenWorkspace(ctx, input.ID)
	if err != nil {
		return Workspace{}, err
	}
	if exists {
		return Workspace{}, conversation.ErrSettingsConflict
	}
	items, err := service.Workspaces(ctx)
	if err != nil {
		return Workspace{}, err
	}
	var project Workspace
	for _, item := range items {
		if item.ID == projectID {
			project = item
		}
	}
	if project.ID == "" || project.Worktree != nil || !conversation.ValidID(project.ID) {
		return Workspace{}, conversation.ErrMissing
	}
	if len(items) >= 50 {
		return Workspace{}, fmt.Errorf("%w: 已达到 50 个工作空间的上限", conversation.ErrInput)
	}
	// 使用服务私有路径，浏览器提供的任务名称不会参与文件系统路径。
	directory := filepath.Join(dataDir, "worktrees", project.ID)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return Workspace{}, err
	}
	actual, err := ai.WorkspacePath(directory)
	if err != nil || actual != directory {
		return Workspace{}, ai.ErrWorkspaceUnavailable
	}
	branch := worktreeBranch(name, input.ID)
	// Git 创建成功后必须完成登记，即使浏览器已经离开。
	writeCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 50*time.Second)
	defer stop()
	binding, err := git.CreateWorktree(writeCtx, project.Root, filepath.Join(actual, input.ID), branch, input.Base)
	if err != nil {
		return Workspace{}, err
	}
	item := Workspace{ID: input.ID, Name: name, Root: binding.Directory, Worktree: &storage.WorkspaceWorktree{
		ProjectID: project.ID, Branch: branch, Base: input.Base, Checkout: binding.Root, CommonDir: binding.CommonDir,
	}}
	err = service.repository.writeWorkspaces(writeCtx, func(tx workspaceTransaction) error {
		current, err := tx.list(writeCtx)
		if err != nil {
			return err
		}
		if len(current) >= 50 {
			return fmt.Errorf("%w: 已达到 50 个工作空间的上限", conversation.ErrInput)
		}
		for _, candidate := range current {
			if candidate.ID == project.ID && candidate.Version == project.Version {
				return tx.save(writeCtx, item, 0)
			}
		}
		return conversation.ErrSettingsConflict
	})
	if err != nil {
		// 原目录始终不写入；保留已核验的检出供相同 ID 重试登记。
		return Workspace{}, err
	}
	item.Version = 1
	return item, nil
}

// ValidateTaskWorkspace 复核受管记录仍指向原任务，普通目录沿用既有路径策略。
func ValidateTaskWorkspace(ctx context.Context, item Workspace) error {
	if item.Worktree == nil {
		return nil
	}
	return gittool.ValidateWorktree(ctx, item.Root, item.Worktree.Checkout, item.Worktree.CommonDir, item.Worktree.Branch)
}

// RemoveTaskWorktree 按明确确认清理空闲工作区。调用方须先阻止新的本机任务受理。
//
//	err := projects.RemoveTaskWorktree(ctx, git, task.ID, stillInUse)
func (service *Service) RemoveTaskWorktree(ctx context.Context, git *gittool.Service, id string, inUse func(Workspace) bool) error {
	service.worktreeChanges.Lock()
	defer service.worktreeChanges.Unlock()
	item, err := service.Find(ctx, id)
	if errors.Is(err, conversation.ErrMissing) {
		return nil
	}
	if err != nil {
		return err
	}
	if item.Worktree == nil {
		return gittool.ErrReviewInvalid
	}
	if inUse(item) {
		return gittool.ErrReviewBusy
	}
	writeCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer stop()
	binding := item.Worktree
	// 允许在目录已不存在时重新提交清理登记，保留对应分支和已保存会话。
	if _, err := os.Lstat(binding.Checkout); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return err
		}
		if err := git.RemoveWorktree(writeCtx, item.Root, binding.Checkout, binding.CommonDir, binding.Branch); err != nil {
			return err
		}
	}
	return service.repository.writeWorkspaces(writeCtx, func(tx workspaceTransaction) error {
		return tx.retire(writeCtx, item)
	})
}

// worktreeBranch 从任务名生成可读分支，完整任务 ID 保证重试稳定与并行唯一。
func worktreeBranch(name, id string) string {
	var value strings.Builder
	for _, char := range strings.ToLower(name) {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			value.WriteRune(char)
		} else if value.Len() > 0 && !strings.HasSuffix(value.String(), "-") {
			value.WriteByte('-')
		}
	}
	slug := strings.Trim(value.String(), "-")
	if slug == "" {
		slug = "worktree"
	}
	return "task/" + slug + "-" + id
}
