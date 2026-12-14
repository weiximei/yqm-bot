// Package visualization 保存聊天中生成的交互式 HTML，按不可猜测的 ID 提供只读访问。
package visualization

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// maxHTMLBytes 是单个可视化 HTML 片段的字节上限。
const maxHTMLBytes = 1 << 20

// idPattern 匹配服务生成的规范小写 UUID。
var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// Store 将模型可写的临时目录与已归档文件隔离。文件归属通过回复内的随机 ID 建立。
type Store struct {
	// root 是数据根下只用于已归档 HTML 的目录。
	root string
	// staging 是临时输出目录的父目录。
	staging string
}

// New 绑定工作台数据根。首次接收产物时创建目录，重启后使用同一归档位置。
//
//	store := visualization.New(dataDir)
//	html, err := store.Read(ctx, artifactID)
func New(dataDir string) *Store {
	return &Store{
		root:    filepath.Join(dataDir, "data", "chat-visualizations"),
		staging: filepath.Join(dataDir, "data", "chat-visualizations-staging"),
	}
}

// Start 建立当前轮次独有的写入目录。调用方应在 CLI 退出后调用 Close。
func (s *Store) Start(ctx context.Context, deliver func(string) error) (*Turn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(s.staging, 0700); err != nil {
		return nil, err
	}
	path, err := os.MkdirTemp(s.staging, "turn-")
	if err != nil {
		return nil, err
	}
	return &Turn{directory: path, store: s, context: ctx, deliver: deliver}, nil
}

// Read 按随机 ID 读取归档快照。未知 ID、删除或归档损坏以读取失败返回。
func (s *Store) Read(ctx context.Context, id string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !idPattern.MatchString(id) {
		return "", fs.ErrNotExist
	}
	return readHTML(s.root, id+".html")
}

// archive 核验引用属于本轮目录，然后原子发布供历史读取的独立 HTML。
func (s *Store) archive(directory, absolute string) (string, error) {
	if !filepath.IsAbs(absolute) || filepath.Ext(absolute) != ".html" {
		return "", fs.ErrInvalid
	}
	local, err := filepath.Rel(directory, absolute)
	if err != nil || !filepath.IsLocal(local) || filepath.Base(local) != local {
		return "", fs.ErrInvalid
	}
	html, err := readHTML(directory, local)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(s.root, 0700); err != nil {
		return "", err
	}
	id := uuid.NewString()
	f, err := os.CreateTemp(s.root, ".archive-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, writeErr := f.WriteString(html)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return "", err
	}
	return id, os.Rename(f.Name(), filepath.Join(s.root, id+".html"))
}

// readHTML 只读取有界、普通的 UTF-8 文件。os.Root 阻止符号链接越过授权根。
func readHTML(directory, name string) (string, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxHTMLBytes {
		return "", fs.ErrNotExist
	}
	file, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	if opened, err := file.Stat(); err != nil || !os.SameFile(info, opened) {
		return "", fs.ErrInvalid
	}
	body, err := io.ReadAll(io.LimitReader(file, maxHTMLBytes+1))
	if err != nil {
		return "", err
	}
	if len(body) == 0 || len(body) > maxHTMLBytes || !utf8.Valid(body) || strings.IndexByte(string(body), 0) >= 0 {
		return "", fs.ErrInvalid
	}
	return string(body), nil
}
