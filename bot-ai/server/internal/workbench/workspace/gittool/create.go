package gittool

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// BaseRef 是已核验的本机分支及当前提交。
type BaseRef struct {
	// Name 是不含 refs 前缀的显示名。
	Name string `json:"name"`
	// Commit 是可作为创建起点的对象 ID。
	Commit string `json:"commit"`
}

// CheckoutBinding 描述新建的 Git 检出及项目子目录。
type CheckoutBinding struct {
	// Root 是 Git 检出根。
	Root string
	// Directory 是登记项目相对于仓库根的对应目录。
	Directory string
	// CommonDir 是 Git 共享元数据目录。
	CommonDir string
}

// Bases 读取本机仓库当前分支和可用的本地／远端跟踪分支。
//
//	bases, err := git.Bases(ctx, project.Root)
func (service *Service) Bases(ctx context.Context, directory string) ([]BaseRef, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	git := detect(ctx)
	if git.Status != Available {
		return nil, fmt.Errorf("%w: 本机 Git 不可用", ErrReviewFailed)
	}
	current, err := readCheckout(ctx, git.Path, directory)
	if err != nil {
		return nil, ErrReviewInvalid
	}
	raw, err := run(ctx, git.Path, directory, "for-each-ref", "--count=80", "--format=%(refname)%00%(objectname)%00%(symref)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, ErrReviewFailed
	}
	items := []BaseRef{{Name: current.Branch, Commit: current.Commit}}
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Split(strings.TrimSuffix(line, "\r"), "\x00")
		if len(fields) != 3 || fields[2] != "" || !validObjectID(fields[1]) || fields[0] == current.ref {
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(fields[0], "refs/heads/"), "refs/remotes/")
		items = append(items, BaseRef{Name: name, Commit: fields[1]})
	}
	return items, nil
}

// CreateWorktree 创建或核对本服务确定的任务检出。复用相同目录只用于幂等恢复。
//
//	binding, err := git.CreateWorktree(ctx, project.Root, destination, branch, base)
func (service *Service) CreateWorktree(ctx context.Context, directory, destination, branch, base string) (CheckoutBinding, error) {
	if !validObjectID(base) || !strings.HasPrefix(branch, "task/") {
		return CheckoutBinding{}, ErrReviewInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	select {
	case service.merges <- struct{}{}:
		defer func() { <-service.merges }()
	case <-ctx.Done():
		return CheckoutBinding{}, ErrReviewBusy
	}
	git := detect(ctx)
	if git.Status != Available {
		return CheckoutBinding{}, fmt.Errorf("%w: 本机 Git 尚未就绪", ErrReviewFailed)
	}
	current, err := readCheckout(ctx, git.Path, directory)
	if err != nil {
		return CheckoutBinding{}, err
	}
	relative, err := filepath.Rel(current.Directory, directory)
	if err != nil || !filepath.IsLocal(relative) {
		return CheckoutBinding{}, ErrReviewInvalid
	}
	if _, err := run(ctx, git.Path, current.Directory, "rev-parse", "--verify", "--end-of-options", base+"^{commit}"); err != nil {
		return CheckoutBinding{}, fmt.Errorf("%w: 基准提交已不可用", ErrReviewInvalid)
	}
	if relative != "." {
		kind, err := run(ctx, git.Path, current.Directory, "cat-file", "-t", base+":"+filepath.ToSlash(relative))
		if err != nil || strings.TrimSpace(kind) != "tree" {
			return CheckoutBinding{}, fmt.Errorf("%w: 所选基准缺少项目子目录", ErrReviewInvalid)
		}
	}
	if _, err := os.Lstat(destination); errors.Is(err, os.ErrNotExist) {
		if _, err := run(ctx, git.Path, current.Directory, "worktree", "add", "-b", branch, "--", destination, base); err != nil {
			return CheckoutBinding{}, fmt.Errorf("%w: 无法创建独立工作区，请检查目录权限和任务分支", ErrReviewFailed)
		}
	} else if err != nil {
		return CheckoutBinding{}, ErrReviewFailed
	}
	root, err := readCheckout(ctx, git.Path, destination)
	if err != nil || root.Directory != destination || root.common != current.common || root.Branch != branch ||
		root.gitDir == root.common {
		return CheckoutBinding{}, fmt.Errorf("%w: 无法核验独立工作区归属", ErrReviewInvalid)
	}
	contains, err := ancestor(ctx, git.Path, root.Directory, base, root.Commit)
	if err != nil || !contains {
		return CheckoutBinding{}, ErrReviewInvalid
	}
	actual, err := ai.WorkspacePath(filepath.Join(root.Directory, relative))
	if err != nil || actual != filepath.Join(root.Directory, relative) {
		return CheckoutBinding{}, fmt.Errorf("%w: 所选基准缺少项目子目录", ErrReviewInvalid)
	}
	return CheckoutBinding{Root: root.Directory, Directory: actual, CommonDir: root.common}, nil
}

// ValidateWorktree 在即将使用已登记任务时核对目录、Git 所属仓库和任务分支。
func ValidateWorktree(ctx context.Context, directory, checkout, common, branch string) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	git := detect(ctx)
	if git.Status != Available {
		return ErrReviewFailed
	}
	current, err := readCheckout(ctx, git.Path, directory)
	if err != nil || current.Directory != checkout || current.common != common || current.Branch != branch {
		return fmt.Errorf("%w: 工作区已移动、不可用或任务分支已切换", ErrReviewInvalid)
	}
	return nil
}

// RemoveWorktree 清理已核验的检出，默认由 Git 拒绝有本地改动的目录并保留分支。
func (service *Service) RemoveWorktree(ctx context.Context, directory, checkout, common, branch string) error {
	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	select {
	case service.merges <- struct{}{}:
		defer func() { <-service.merges }()
	case <-ctx.Done():
		return ErrReviewBusy
	}
	git := detect(ctx)
	if err := ValidateWorktree(ctx, directory, checkout, common, branch); err != nil {
		return err
	}
	// Git 默认会忽略某些未跟踪文件。显式检查忽略项，保护任务内的本地配置。
	state, err := run(ctx, git.Path, checkout, "status", "--porcelain=v1", "--untracked-files=all", "--ignored=matching", "-z")
	if err != nil || state != "" {
		return fmt.Errorf("%w: 工作区仍有本地文件或改动，请处理后重试", ErrReviewFailed)
	}
	if _, err := run(ctx, git.Path, common, "--git-dir=.", "worktree", "remove", "--", checkout); err != nil {
		return fmt.Errorf("%w: 工作区有本地改动、被锁定或正在使用", ErrReviewFailed)
	}
	return nil
}
