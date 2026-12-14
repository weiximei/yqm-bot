package testingworkbench

import (
	"context"
	"database/sql"
	"errors"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/materialfiles"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace"
	"github.com/google/uuid"
)

// MaterialDirectorySelection 以测试项目的现行关联为范围，仅接收相对路径。
type MaterialDirectorySelection struct {
	WorkspaceID      string `json:"workspaceId"`      // 界面预期的登记 ID，服务从任务所属项目验证。
	WorkspaceVersion int64  `json:"workspaceVersion"` // 首次从根浏览可为零，其余请求使用读回的修订。
	Path             string `json:"path"`             // 工作空间中的斜杠路径。浏览时空值表示根目录。
}

// MaterialDirectory 是关联目录选择器的一页数据与登记修订。
type MaterialDirectory struct {
	materialfiles.Directory        // 当前层相对路径与可进入的子目录。
	WorkspaceName           string `json:"workspaceName"`    // 公共登记显示名。
	WorkspaceVersion        int64  `json:"workspaceVersion"` // 确认导入时复用的公共登记修订。
}

// BrowseMaterialDirectory 读取任务关联工作空间中的一层目录，只返回选择所需的元数据。
//
//	view, err := service.BrowseMaterialDirectory(ctx, taskID, testingworkbench.MaterialDirectorySelection{WorkspaceID: workspaceID})
func (s *Service) BrowseMaterialDirectory(ctx context.Context, taskID string, selection MaterialDirectorySelection) (MaterialDirectory, error) {
	if selection.WorkspaceVersion < 0 || (selection.Path != "" && selection.WorkspaceVersion == 0) {
		return MaterialDirectory{}, invalid("请先从关联工作空间根目录开始浏览")
	}
	if err := s.acquireWorkspaceRead(ctx); err != nil {
		return MaterialDirectory{}, err
	}
	defer func() { <-s.workspaceReadSlots }()
	_, _, item, err := s.materialWorkspace(ctx, taskID, selection)
	if err != nil {
		return MaterialDirectory{}, err
	}
	if err := checkRegisteredWorkspace(ctx, item); err != nil {
		return MaterialDirectory{}, err
	}
	folder, err := materialfiles.Browse(ctx, item.Root, selection.Path)
	if err != nil {
		return MaterialDirectory{}, materialDirectoryError(ctx, err)
	}
	return MaterialDirectory{Directory: folder, WorkspaceName: item.Name, WorkspaceVersion: item.Version}, nil
}

// ImportMaterialDirectory 读取已确认子目录，并复用现有资料校验、归档及后台分析。
//
//	task, err := service.ImportMaterialDirectory(ctx, taskID, selected, "")
func (s *Service) ImportMaterialDirectory(ctx context.Context, taskID string, selection MaterialDirectorySelection, connection string) (DevelopmentTask, error) {
	if selection.WorkspaceVersion <= 0 || selection.Path == "" || len(connection) > 100 {
		return DevelopmentTask{}, invalid("请先选择关联工作空间中的子目录")
	}
	if err := s.acquireWorkspaceRead(ctx); err != nil {
		return DevelopmentTask{}, err
	}
	defer func() { <-s.workspaceReadSlots }()
	_, _, item, err := s.materialWorkspace(ctx, taskID, selection)
	if err != nil {
		return DevelopmentTask{}, err
	}
	if err := checkRegisteredWorkspace(ctx, item); err != nil {
		return DevelopmentTask{}, err
	}
	files, err := materialfiles.Read(ctx, item.Root, selection.Path)
	if err != nil {
		return DevelopmentTask{}, materialDirectoryError(ctx, err)
	}
	uploads := make([]MaterialUpload, len(files))
	for index, file := range files {
		uploads[index] = MaterialUpload{Name: file.Name, Data: file.Data, Unreadable: file.Unreadable}
	}
	// 目录 I/O 在写锁外完成。提交时重新核对任务归属、项目关联及工作空间修订。
	s.mu.Lock()
	defer s.mu.Unlock()
	task, project, _, err := s.materialWorkspace(ctx, taskID, selection)
	if err != nil {
		return DevelopmentTask{}, err
	}
	return s.importMaterialsLocked(ctx, task, project, connection, uploads)
}

// acquireWorkspaceRead 在目录读取已满时提示用户重试，避免无界排队占用服务资源。
func (s *Service) acquireWorkspaceRead(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case s.workspaceReadSlots <- struct{}{}:
		return nil
	default:
		return invalid("正在读取其他工作空间目录，请稍后重试")
	}
}

// registeredWorkspace 解析有效公共登记，缺失或错误 ID 均给出可操作的提示。
func (s *Service) registeredWorkspace(ctx context.Context, id string) (storage.Workspace, error) {
	if parsed, err := uuid.Parse(id); err != nil || parsed.String() != id {
		return storage.Workspace{}, invalid("请选择设置中已登记的工作空间")
	}
	item, err := s.repo.workspace(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return storage.Workspace{}, invalid("关联工作空间已移除，请在项目设置中重新选择")
	}
	return item, err
}

// materialWorkspace 从任务读取当前项目，拒绝旧页面提交的其他登记或过期修订。
func (s *Service) materialWorkspace(ctx context.Context, taskID string, selection MaterialDirectorySelection) (DevelopmentTask, Project, storage.Workspace, error) {
	var task DevelopmentTask
	var project Project
	if err := s.repo.get(ctx, taskDoc, taskID, &task); err != nil {
		return task, project, storage.Workspace{}, err
	}
	if err := s.repo.get(ctx, projectDoc, task.ProjectID, &project); err != nil {
		return task, project, storage.Workspace{}, err
	}
	if project.WorkspaceID == nil || *project.WorkspaceID == "" {
		return task, project, storage.Workspace{}, invalid("请先在项目设置关联一个工作空间")
	}
	if *project.WorkspaceID != selection.WorkspaceID {
		return task, project, storage.Workspace{}, ErrConflict
	}
	item, err := s.registeredWorkspace(ctx, *project.WorkspaceID)
	if err == nil && selection.WorkspaceVersion > 0 && item.Version != selection.WorkspaceVersion {
		err = ErrConflict
	}
	return task, project, item, err
}

// checkRegisteredWorkspace 防止实际目录被改指到别处，受管独立任务复用其现有校验。
func checkRegisteredWorkspace(ctx context.Context, item storage.Workspace) error {
	actual, err := ai.WorkspacePath(item.Root)
	if err != nil || actual != item.Root {
		return invalid("关联工作空间目录不可用，请检查设置")
	}
	if err := workspace.ValidateTaskWorkspace(ctx, item); err != nil {
		return invalid("关联的独立任务目录不可用，请检查 Agent 工作台")
	}
	return nil
}

// materialDirectoryError 保留取消语义，并将不含绝对路径的目录诊断映射到输入错误。
func materialDirectoryError(ctx context.Context, err error) error {
	if cause := ctx.Err(); cause != nil {
		return cause
	}
	return invalid(err.Error())
}
