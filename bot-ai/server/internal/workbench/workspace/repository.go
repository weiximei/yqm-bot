package workspace

import (
	"context"
	"database/sql"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// retire 隐藏已清理的目录，保留 Bot 和 Agent 历史指向的原身份。
func (transaction workspaceTransaction) retire(ctx context.Context, value Workspace) error {
	result, err := transaction.tx.ExecContext(ctx, "UPDATE workbench_settings SET del_flag='1',update_time=? WHERE id=? AND kind=? AND revision=? AND del_flag='0'",
		time.Now().UnixMilli(), value.ID, storage.WorkspaceSettingKind, value.Version)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != 1 {
		return conversation.ErrSettingsConflict
	}
	return err
}

// repository 使用服务入口提供的 SQLite，关闭连接由服务入口负责。
type repository struct {
	// db 是已完成初始化的 SQLite 连接。
	db *sql.DB
}

// seenWorkspace 判断身份是否曾登记，已清理的任务身份也不能重复分配。
func (repo repository) seenWorkspace(ctx context.Context, id string) (bool, error) {
	var exists bool
	err := repo.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM workbench_settings WHERE id=?)", id).Scan(&exists)
	return exists, err
}

// workspaces 读取已登记目录。
func (repo repository) workspaces(ctx context.Context) ([]Workspace, error) {
	return storage.ReadWorkspaces(ctx, repo.db)
}

// writeWorkspaces 在共享写事务中读取注册表并执行工作空间变更。
func (repo repository) writeWorkspaces(ctx context.Context, action func(workspaceTransaction) error) error {
	return storage.Write(ctx, repo.db, func(tx *sql.Tx) error {
		return action(workspaceTransaction{tx: tx})
	})
}

// workspaceTransaction 提供一轮工作空间校验和更新所需的 SQLite 操作。
type workspaceTransaction struct {
	// tx 是当前注册表写事务。
	tx *sql.Tx
}

// list 读取事务中的一致目录快照。
func (transaction workspaceTransaction) list(ctx context.Context) ([]Workspace, error) {
	return storage.ReadWorkspaces(ctx, transaction.tx)
}

// save 保存规范化的名称和路径并推进快照修订。
func (transaction workspaceTransaction) save(ctx context.Context, value Workspace, version int64) error {
	return storage.SaveWorkbenchSetting(ctx, transaction.tx, value.ID, storage.WorkspaceSettingKind, version, struct {
		// Name 是空间的显示名称。
		Name string `json:"name"`
		// Root 是持久化的本机绝对路径。
		Root string `json:"root"`
		// Worktree 是持久化的服务创建记录。
		Worktree *storage.WorkspaceWorktree `json:"worktree,omitempty"`
	}{Name: value.Name, Root: value.Root, Worktree: value.Worktree})
}
