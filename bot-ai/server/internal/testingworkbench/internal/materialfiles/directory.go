// Package materialfiles 以已登记的本机根目录为边界，浏览子目录并读取明确选中的测试资料。
package materialfiles

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/internal/workspacefiles"
)

const (
	// MaxFiles 是一次提交的文件数量上限。
	MaxFiles = 32
	// MaxBytes 是一次提交的原始文件字节上限。
	MaxBytes = 10 << 20
	// MaxPath 是资料相对路径的字节上限。
	MaxPath = workspacefiles.MaxRelativePath
	// MaxMarkdownBytes 是单份 Markdown 的大小上限。
	MaxMarkdownBytes = 128 << 10
	// MaxImageBytes 是单份原型图的大小上限。
	MaxImageBytes = 2 << 20
	// scanLimit 是浏览或导入一次最多检查的目录条目数。
	scanLimit = 8192
	// directoryLimit 是一页最多返回的子目录数。
	directoryLimit = 300
)

// Entry 是用户可进入的一层可见子目录。
type Entry struct {
	Name string `json:"name"` // 子目录显示名。
	Path string `json:"path"` // 相对于工作空间根的斜杠路径。
}

// Directory 是浏览器的一页目录结果。
type Directory struct {
	Path        string  `json:"path"`        // 当前相对路径，空字符串表示工作空间根。
	Parent      string  `json:"parent"`      // 上一级相对路径，根和根的直接子目录均返回空字符串。
	Directories []Entry `json:"directories"` // 可浏览的直接子目录。
	Truncated   bool    `json:"truncated"`   // 达到条目或返回数量上限。
}

// File 是受限的资料内容或文件级读取失败。
type File struct {
	Name       string // 相对于工作空间根的资料路径。
	Data       []byte // 保留至对应文件上限加一字节，以便上层给出超限诊断。
	Unreadable bool   // 文件消失、变化或未能读取。
}

// Browse 只枚举实际子目录，不读取文件内容。root 必须是已登记并重新核验的本机根。
//
//	view, err := materialfiles.Browse(ctx, workspace.Root, "docs")
func Browse(ctx context.Context, root, relative string) (Directory, error) {
	folder, err := workspacefiles.OpenDirectory(ctx, root, relative)
	if err != nil {
		return Directory{}, err
	}
	defer folder.Close()
	view := Directory{Path: relative, Directories: []Entry{}}
	if parent := path.Dir(relative); parent != "." {
		view.Parent = parent
	}
	budget := scanLimit
	err = workspacefiles.Scan(ctx, folder, &budget, func(entry fs.DirEntry) error {
		child := path.Join(relative, entry.Name())
		if !entry.IsDir() || !workspacefiles.ValidRelative(child) {
			return nil
		}
		if len(view.Directories) >= directoryLimit {
			return workspacefiles.ErrScanLimit
		}
		view.Directories = append(view.Directories, Entry{Name: entry.Name(), Path: child})
		return nil
	})
	if errors.Is(err, workspacefiles.ErrScanLimit) {
		view.Truncated = true
	} else if err != nil {
		return Directory{}, err
	}
	slices.SortFunc(view.Directories, func(a, b Entry) int { return strings.Compare(a.Name, b.Name) })
	return view, nil
}

// Read 读取用户确认的非根子目录，递归收集可见的 Markdown 和原型图。
// 取消、文件数或总读取量超限时，调用方不会登记部分批次。
//
//	files, err := materialfiles.Read(ctx, workspace.Root, "docs/specs")
func Read(ctx context.Context, root, relative string) ([]File, error) {
	if !workspacefiles.ValidRelative(relative) {
		return nil, workspacefiles.ErrUnavailable
	}
	folder, err := workspacefiles.OpenDirectory(ctx, root, relative)
	if err != nil {
		return nil, err
	}
	defer folder.Close()
	batch := fileBatch{remaining: scanLimit}
	if err := batch.readFolder(ctx, folder, relative); err != nil {
		return nil, err
	}
	if len(batch.files) == 0 {
		return nil, errors.New("此子目录没有 Markdown 或受支持的原型图片")
	}
	slices.SortFunc(batch.files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	return batch.files, nil
}

// fileBatch 贯穿一次递归读取，限制条目、内容和文件数量。
type fileBatch struct {
	files     []File // 当前已收集的文件及诊断。
	bytes     int    // 已读取的总字节。
	remaining int    // 可继续检查的目录条目数。
}

// readFolder 在当前已固定的目录句柄中读取一层，并逐个进入实际子目录。
func (b *fileBatch) readFolder(ctx context.Context, folder *os.Root, relative string) error {
	return workspacefiles.Scan(ctx, folder, &b.remaining, func(entry fs.DirEntry) error {
		name := entry.Name()
		relativeName := path.Join(relative, name)
		if !workspacefiles.ValidRelative(relativeName) {
			return nil
		}
		if entry.IsDir() {
			child, err := workspacefiles.OpenChild(folder, name)
			if err != nil {
				return err
			}
			defer child.Close()
			return b.readFolder(ctx, child, relativeName)
		}
		size := fileLimit(name)
		if !entry.Type().IsRegular() || size == 0 {
			return nil
		}
		if len(b.files) >= MaxFiles {
			return errors.New("每批最多 32 份资料，请选择更小的子目录")
		}
		data, err := workspacefiles.ReadRegular(folder, name, size)
		b.bytes += len(data)
		if b.bytes > MaxBytes {
			return errors.New("每批资料合计最多 10 MiB，请选择更小的子目录")
		}
		b.files = append(b.files, File{Name: relativeName, Data: data, Unreadable: err != nil})
		return nil
	})
}

// fileLimit 为可导入资料返回内容上限，其他扩展名返回零。
func fileLimit(name string) int {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown":
		return MaxMarkdownBytes
	case ".png", ".jpg", ".jpeg", ".gif":
		return MaxImageBytes
	default:
		return 0
	}
}
