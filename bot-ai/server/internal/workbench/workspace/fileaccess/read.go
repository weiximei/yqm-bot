// Package fileaccess 通过已核验的工作空间句柄实现有界的只读文件访问。
//
// 调用方从自身领域核验根目录后打开句柄，读取完成后释放：
//
//	folder, err := fileaccess.OpenDirectory(ctx, workspace.Root, "docs")
//	if err != nil { return err }
//	defer folder.Close()
//	data, err := fileaccess.ReadRegular(folder, "requirements.md", 18_000)
package fileaccess

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// MaxRelativePath 限制工作空间相对路径的字节数。
const MaxRelativePath = 360

// ErrUnavailable 表示目标路径越界、已变化或当前无法打开。
var ErrUnavailable = errors.New("无法访问此工作空间子目录，请重新选择")

// ErrScanLimit 表示目录大于单次读取预算。
var ErrScanLimit = errors.New("此目录条目过多，请选择更小的子目录")

// Scan 使用有界批次枚举一个目录，并在每个条目前检查取消。
func Scan(ctx context.Context, folder *os.Root, budget *int, visit func(fs.DirEntry) error) error {
	file, err := folder.Open(".")
	if err != nil {
		return ErrUnavailable
	}
	defer file.Close()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := file.ReadDir(128)
		if err != nil && !errors.Is(err, io.EOF) {
			return ErrUnavailable
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			if *budget == 0 {
				return ErrScanLimit
			}
			*budget -= 1
			if err := visit(entry); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return ctx.Err()
		}
	}
}

// ValidRelative 统一拒绝绝对路径、回退、隐藏项、平台特殊名字和过深的目录。
func ValidRelative(relative string) bool {
	if relative == "." || len(relative) > MaxRelativePath || strings.ContainsAny(relative, "\\\x00") {
		return false
	}
	if _, err := filepath.Localize(relative); err != nil {
		return false
	}
	parts := strings.Split(relative, "/")
	if len(parts) > 32 {
		return false
	}
	for _, part := range parts {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

// OpenDirectory 固定已登记根的身份，再逐层进入实际子目录，路径符号链接不参与。
func OpenDirectory(ctx context.Context, root, relative string) (*os.Root, error) {
	if relative != "" && !ValidRelative(relative) {
		return nil, ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	expected, err := os.Lstat(root)
	if err != nil || !expected.IsDir() {
		return nil, ErrUnavailable
	}
	folder, err := os.OpenRoot(root)
	if err != nil {
		return nil, ErrUnavailable
	}
	if actual, err := folder.Stat("."); err != nil || !os.SameFile(expected, actual) {
		folder.Close()
		return nil, ErrUnavailable
	}
	if relative == "" {
		return folder, nil
	}
	for _, part := range strings.Split(relative, "/") {
		if err := ctx.Err(); err != nil {
			folder.Close()
			return nil, err
		}
		child, err := OpenChild(folder, part)
		folder.Close()
		if err != nil {
			return nil, err
		}
		folder = child
	}
	return folder, nil
}

// OpenChild 确保打开前后是同一个实际目录，读取始终由父句柄限定。
func OpenChild(parent *os.Root, name string) (*os.Root, error) {
	expected, err := parent.Lstat(name)
	if err != nil || !expected.IsDir() {
		return nil, ErrUnavailable
	}
	folder, err := parent.OpenRoot(name)
	if err != nil {
		return nil, ErrUnavailable
	}
	if actual, err := folder.Stat("."); err != nil || !os.SameFile(expected, actual) {
		folder.Close()
		return nil, ErrUnavailable
	}
	return folder, nil
}

// ReadRegular 只读取当前句柄内经核验的普通文件，超限时最多多读一个字节。
func ReadRegular(parent *os.Root, name string, size int) ([]byte, error) {
	expected, err := parent.Lstat(name)
	if err != nil || !expected.Mode().IsRegular() {
		return nil, ErrUnavailable
	}
	file, err := parent.OpenFile(name, os.O_RDONLY|openWithoutBlocking, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if actual, err := file.Stat(); err != nil || !os.SameFile(expected, actual) {
		return nil, ErrUnavailable
	}
	return io.ReadAll(io.LimitReader(file, int64(size+1)))
}
