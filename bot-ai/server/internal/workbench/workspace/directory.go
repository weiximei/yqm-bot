package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
)

const (
	// directoryBatch 是一次从文件系统读取的条目数。
	directoryBatch = 128
	// directoryScanLimit 限制单次枚举的总条目数，包括普通文件。
	directoryScanLimit = 8192
	// directoryResultLimit 限制传给浏览器的子目录数量。
	directoryResultLimit = 300
)

// ErrDirectoryBusy 表示同一 Go 服务的目录读取已占满并行配额。
var ErrDirectoryBusy = errors.New("正在读取其他本机目录，请稍后重试")

// WorkspaceDirectoryEntry 是可进入的一条直接子目录。
type WorkspaceDirectoryEntry struct {
	// Name 是用于显示的子目录名。
	Name string `json:"name"`
	// Path 是用于进入此目录的本机绝对路径，进入时重新校验。
	Path string `json:"path"`
}

// WorkspaceDirectory 是工作台页内选择器读取的一层目录，独立于已登记工作空间。
type WorkspaceDirectory struct {
	// Path 是当前目录解析后的本机绝对路径。
	Path string `json:"path"`
	// Parent 是上一级绝对路径，位于当前卷的根目录时为空串。
	Parent string `json:"parent"`
	// Directories 仅包含直接子目录，空目录返回空数组。
	Directories []WorkspaceDirectoryEntry `json:"directories"`
	// Volumes 是 Windows 可浏览的本机盘符根目录，其他平台省略。
	Volumes []string `json:"volumes,omitempty"`
	// Truncated 表示还有条目未扫描或未返回，可直接输入目标路径继续。
	Truncated bool `json:"truncated"`
}

// BrowseDirectory 按本机路径读取一层子目录，空路径从用户主目录开始。
// 请求取消后停止后续批次。此方法只读取目录项，不保存项目或读取普通文件内容。
//
//	directory, err := service.BrowseDirectory(ctx, "")
func (service *Service) BrowseDirectory(ctx context.Context, path string) (WorkspaceDirectory, error) {
	if err := ctx.Err(); err != nil {
		return WorkspaceDirectory{}, err
	}
	select {
	case service.directoryReads <- struct{}{}:
		defer func() { <-service.directoryReads }()
	default:
		return WorkspaceDirectory{}, ErrDirectoryBusy
	}

	if displaytext.Length(path) > 2000 {
		return WorkspaceDirectory{}, fmt.Errorf("%w: 目录路径过长", conversation.ErrInput)
	}
	var err error
	if path == "" {
		path, err = os.UserHomeDir()
		if err != nil {
			return WorkspaceDirectory{}, fmt.Errorf("%w: 无法定位主目录，请输入本机绝对路径", conversation.ErrInput)
		}
	}
	actual, err := ai.WorkspacePath(path)
	if err != nil {
		return WorkspaceDirectory{}, fmt.Errorf("%w: 请输入存在且可访问的本机绝对目录", conversation.ErrInput)
	}
	folder, err := os.Open(actual)
	if err != nil {
		return WorkspaceDirectory{}, fmt.Errorf("%w: 无法读取此目录，请检查访问权限", conversation.ErrInput)
	}
	defer folder.Close()

	view := WorkspaceDirectory{Path: actual, Directories: []WorkspaceDirectoryEntry{}}
	if parent := filepath.Dir(actual); parent != actual {
		view.Parent = parent
	}
	if err := view.readEntries(ctx, folder); err != nil {
		return WorkspaceDirectory{}, err
	}
	view.Volumes = workspaceVolumes()
	return view, ctx.Err()
}

// readEntries 只枚举当前层，限制扫描量，顺序以显示名排序。
func (view *WorkspaceDirectory) readEntries(ctx context.Context, folder *os.File) error {
	for scanned := 0; scanned < directoryScanLimit; {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := folder.ReadDir(directoryBatch)
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("%w: 无法读取此目录，请检查访问权限", conversation.ErrInput)
		}
		scanned += len(entries)
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
				continue
			}
			candidate := filepath.Join(view.Path, entry.Name())
			if !entry.IsDir() {
				if _, err := ai.WorkspacePath(candidate); err != nil {
					continue
				}
			}
			if len(view.Directories) == directoryResultLimit {
				view.Truncated = true
				break
			}
			view.Directories = append(view.Directories, WorkspaceDirectoryEntry{Name: entry.Name(), Path: candidate})
		}
		if err == io.EOF || view.Truncated {
			break
		}
		view.Truncated = scanned >= directoryScanLimit
	}
	slices.SortFunc(view.Directories, func(a, b WorkspaceDirectoryEntry) int {
		if order := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); order != 0 {
			return order
		}
		return strings.Compare(a.Name, b.Name)
	})
	return nil
}
