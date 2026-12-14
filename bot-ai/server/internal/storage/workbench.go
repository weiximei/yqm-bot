package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// WorkbenchSettingKind 区分设置表中由模型和工作空间共用的持久化记录。
type WorkbenchSettingKind string

const (
	// ModelSettingKind 是现有设置表的模型偏好类型值。
	ModelSettingKind WorkbenchSettingKind = "ai"
	// WorkspaceSettingKind 是现有设置表的工作空间类型值。
	WorkspaceSettingKind WorkbenchSettingKind = "workspace"
)

// RowQuerier 允许请求使用数据库或事务读取一行记录。
type RowQuerier interface {
	// QueryRowContext 调用一次有界单行查询，错误由 Scan 返回。
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// RowsQuerier 允许请求使用数据库或事务读取多行记录。
type RowsQuerier interface {
	// QueryContext 返回由调用者关闭的结果集，查询失败时返回错误。
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// ModelPreferenceKey 保留历史 Codex 偏好标识，为其他品牌增加命名空间。
func ModelPreferenceKey(provider ai.Provider, mode ai.Mode) string {
	if provider == ai.ProviderCodex {
		return string(mode)
	}
	return string(provider) + ":" + string(mode)
}

// ReadModelPreferences 读回指定连接保存的偏好与修订。缺失记录用默认偏好和修订零。
//
//	preferences, revision, err := storage.ReadModelPreferences(ctx, db, ai.ProviderClaude, ai.ModeACP)
func ReadModelPreferences(ctx context.Context, db RowQuerier, provider ai.Provider, mode ai.Mode) (ai.Preferences, int64, error) {
	var value ai.Preferences
	var raw string
	var version int64
	err := db.QueryRowContext(ctx, "SELECT revision,value FROM workbench_settings WHERE id=? AND kind=? AND del_flag='0'",
		ModelPreferenceKey(provider, mode), ModelSettingKind).Scan(&version, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return value, 0, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &value)
	}
	return value, version, err
}

// TokenValues 将模型未上报的用量映射为 SQLite NULL。
func TokenValues(value *ai.Usage) (*int64, *int64, *int64) {
	if value == nil {
		return nil, nil, nil
	}
	return &value.Input, &value.Output, value.Cached
}

// Workspace 是浏览器可编辑的本机目录元数据。
type Workspace struct {
	// ID 是稳定的 UUID。
	ID string `json:"id"`
	// Version 是当前记录版本。新建时为 0。
	Version int64 `json:"version"`
	// Name 是最多 40 个 UTF-16 单元的显示名称。
	Name string `json:"name"`
	// Root 是 Go 校验过的本机绝对目录，不授予写入权限。
	Root string `json:"root"`
	// Worktree 是服务创建的独立任务绑定；普通目录为空。
	Worktree *WorkspaceWorktree `json:"worktree,omitempty"`
}

// WorkspaceWorktree 保存已提交起点、父项目及受管检出的稳定身份。
type WorkspaceWorktree struct {
	// ProjectID 是原始项目身份，用于归组并选择默认合并目标。
	ProjectID string `json:"projectId"`
	// Branch 是任务分支名。
	Branch string `json:"branch"`
	// Base 是创建时的完整提交 ID。
	Base string `json:"base"`
	// Checkout 是受管 Git 检出的规范根目录。
	Checkout string `json:"checkout"`
	// CommonDir 是创建时的 Git 共享元数据目录。
	CommonDir string `json:"commonDir"`
}

// ReadWorkspaces 为公共设置、目录下拉和事务校验读取同一份有界注册表。
//
//	workspaces, err := storage.ReadWorkspaces(ctx, db)
func ReadWorkspaces(ctx context.Context, db RowsQuerier) ([]Workspace, error) {
	items := make([]Workspace, 0)
	rows, err := db.QueryContext(ctx, "SELECT id,revision,value FROM workbench_settings WHERE kind=? AND del_flag='0' ORDER BY create_time,id LIMIT 50", WorkspaceSettingKind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item, value Workspace
		var raw string
		if err := rows.Scan(&item.ID, &item.Version, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			return nil, err
		}
		item.Name, item.Root, item.Worktree = value.Name, value.Root, value.Worktree
		items = append(items, item)
	}
	return items, rows.Err()
}

// LookupWorkspace 读取一条活跃工作空间登记并还原其修订。
func LookupWorkspace(ctx context.Context, db RowQuerier, id string) (Workspace, error) {
	var item Workspace
	var version int64
	var raw string
	err := db.QueryRowContext(ctx, "SELECT revision,value FROM workbench_settings WHERE id=? AND kind=? AND del_flag='0'", id, WorkspaceSettingKind).Scan(&version, &raw)
	if err != nil {
		return item, err
	}
	if err := json.Unmarshal([]byte(raw), &item); err != nil {
		return item, err
	}
	item.ID, item.Version = id, version
	return item, nil
}

// SaveWorkbenchSetting 在现有写事务中按已核对的版本增加一次修订。
//
//	err := storage.SaveWorkbenchSetting(ctx, tx, id, storage.ModelSettingKind, revision, preferences)
func SaveWorkbenchSetting(ctx context.Context, tx *sql.Tx, id string, kind WorkbenchSettingKind, version int64, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	if version == 0 {
		_, err = tx.ExecContext(ctx, "INSERT INTO workbench_settings(id,kind,value,create_time,update_time) VALUES(?,?,?,?,?)", id, kind, string(data), now, now)
	} else {
		_, err = tx.ExecContext(ctx, "UPDATE workbench_settings SET revision=?,value=?,update_time=? WHERE id=?",
			version+1, string(data), now, id)
	}
	return err
}
