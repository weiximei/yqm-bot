// Package filereference 搜索已授权工作区中的可见文件，并读取用户明确选中的有界快照。
package filereference

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/workspace/fileaccess"
)

// Workspace 由调用领域核验归属后提供，路径只在服务内部使用。
type Workspace struct {
	Root string // 已核验的本机目录，空值表示没有绑定。
	Name string // 工作区显示名。
	Key  string // 登记版本或业务身份，随目录关系变化。
}

// Result 仅包含工作区显示名、不透明根标记和相对路径。
type Result struct {
	Workspace string  `json:"workspace"` // 空值表示当前对话没有工作区。
	Scope     string  `json:"scope"`     // 选中和发送时用于核对目录，空值表示未绑定。
	Files     []Entry `json:"files"`     // 匹配的普通文件，最多 40 条。
}

// Entry 是一个可供选择的文件，搜索阶段不读文件正文。
type Entry struct {
	Name string `json:"name"` // 基础文件名。
	Path string `json:"path"` // 使用斜杠分隔的相对路径。
}

// Snapshot 返回一个已明确选择的文件快照。复核成功时仅返回修订。
type Snapshot struct {
	Revision string `json:"revision"`        // 含文件内容摘要的版本。
	Media    string `json:"media,omitempty"` // 非复核请求的 MIME 类型。
	Data     []byte `json:"data,omitempty"`  // 非复核请求的原始字节，JSON 采用 base64。
}

var (
	// ErrChanged 表示先前找到的目录或文件版本已失效。
	ErrChanged = errors.New("文件或工作区已更新，请重新选择")
	// ErrFile 表示选中的文件已经不可读。
	ErrFile = errors.New("文件不可用，请重新选择")
	// ErrFormat 表示当前领域不接受此文件的格式或容量。
	ErrFormat = errors.New("文件格式或容量超出当前对话的附件限制")
	// ErrBusy 表示服务正执行其他有界文件查找或读取。
	ErrBusy = errors.New("正在读取其他工作区文件，请稍后重试")
)

// Policy 负责从实际文件内容与扩展名判断当前业务能否接收此附件。
type Policy func(extension, media string, size int) bool

// slots 限制同一进程最多执行 4 个搜索或读取。
var slots = make(chan struct{}, 4)

// start 预留一次文件访问名额，繁忙时立即返回。
func start(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	default:
		return nil, ErrBusy
	}
}

// token 只公开范围摘要，用来检测旧结果，目录授权由调用方每次重新解析。
func (root Workspace) token() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(root.Root+"\x00"+root.Key)))
}

// Search 在工作区内按相对路径匹配全部查询词，并优先显示完整文件名匹配。
// 取消时停止遍历。无绑定或空查询时不访问磁盘。
//
//	result, err := filereference.Search(ctx, currentWorkspace, "login")
func Search(ctx context.Context, root Workspace, query string) (Result, error) {
	result := Result{Files: []Entry{}}
	if root.Root == "" {
		return result, nil
	}
	result.Workspace, result.Scope = root.Name, root.token()
	query = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(query, "\\", "/")))
	if query == "" {
		return result, nil
	}
	if len(query) > fileaccess.MaxRelativePath || !utf8.ValidString(query) {
		return result, nil
	}
	release, err := start(ctx)
	if err != nil {
		return result, err
	}
	defer release()
	folder, err := fileaccess.OpenDirectory(ctx, root.Root, "")
	if err != nil {
		return result, err
	}
	defer folder.Close()

	const resultLimit = 40
	budget := 12_000
	words := strings.Fields(query)
	var matches []Entry
	err = walk(ctx, folder, "", &budget, func(entry Entry) {
		relative := strings.ToLower(entry.Path)
		for _, word := range words {
			if !strings.Contains(relative, word) {
				return
			}
		}
		matches = append(matches, entry)
	})
	if err != nil && !errors.Is(err, fileaccess.ErrScanLimit) {
		return result, err
	}
	slices.SortFunc(matches, func(a, b Entry) int {
		rank := func(name string) int {
			name = strings.ToLower(name)
			switch {
			case name == query:
				return 0
			case strings.HasPrefix(name, query):
				return 1
			case strings.Contains(name, query):
				return 2
			default:
				return 3
			}
		}
		if order := rank(a.Name) - rank(b.Name); order != 0 {
			return order
		}
		return strings.Compare(a.Path, b.Path)
	})
	result.Files = append(result.Files, matches[:min(len(matches), resultLimit)]...)
	return result, ctx.Err()
}

// walk 通过父目录的受限句柄递归，只发送有效的相对路径。
func walk(ctx context.Context, folder *os.Root, prefix string, budget *int, visit func(Entry)) error {
	return fileaccess.Scan(ctx, folder, budget, func(item fs.DirEntry) error {
		name := item.Name()
		relative := prefix + name
		if !fileaccess.ValidRelative(relative) || strings.ContainsAny(name, "\r\n\t") || !utf8.ValidString(name) {
			return nil
		}
		if item.IsDir() {
			switch name {
			case "node_modules", "vendor", "dist", "build", "coverage", "__pycache__":
				return nil
			}
			child, err := fileaccess.OpenChild(folder, name)
			if err != nil {
				return nil
			}
			defer child.Close()
			err = walk(ctx, child, relative+"/", budget, visit)
			if errors.Is(err, fileaccess.ErrUnavailable) {
				return nil
			}
			return err
		}
		if item.Type().IsRegular() {
			visit(Entry{Name: name, Path: relative})
		}
		return nil
	})
}

// Read 核对范围并读取一个普通文件。传入 revision 时复核内容，不回传文件字节。
//
//	file, err := filereference.Read(ctx, currentWorkspace, scope, selectedPath, "", accepts)
func Read(ctx context.Context, root Workspace, scope, relative, revision string, accepts Policy) (Snapshot, error) {
	if root.Root == "" || root.token() != scope {
		return Snapshot{}, ErrChanged
	}
	if relative == "" || !fileaccess.ValidRelative(relative) || !utf8.ValidString(relative) || strings.ContainsAny(relative, "\r\n\t") {
		return Snapshot{}, ErrFile
	}
	release, err := start(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	defer release()
	parent, name := path.Split(relative)
	folder, err := fileaccess.OpenDirectory(ctx, root.Root, strings.TrimSuffix(parent, "/"))
	if err != nil {
		if ctx.Err() != nil {
			return Snapshot{}, ctx.Err()
		}
		return Snapshot{}, ErrFile
	}
	defer folder.Close()
	const maxBytes = 2 << 20
	before, err := folder.Lstat(name)
	if err != nil || !before.Mode().IsRegular() {
		return Snapshot{}, ErrFile
	}
	if before.Size() == 0 || before.Size() > maxBytes {
		return Snapshot{}, ErrFormat
	}
	data, err := fileaccess.ReadRegular(folder, name, maxBytes)
	if err != nil {
		return Snapshot{}, ErrFile
	}
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	after, err := folder.Lstat(name)
	if err != nil || !os.SameFile(before, after) || before.Size() != int64(len(data)) ||
		after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return Snapshot{}, ErrChanged
	}
	stamp := fmt.Sprintf("%x", sha256.Sum256(data))
	if revision != "" {
		if stamp != revision {
			return Snapshot{}, ErrChanged
		}
		return Snapshot{Revision: stamp}, nil
	}
	media := http.DetectContentType(data)
	switch media {
	case "image/png", "image/jpeg", "image/gif":
	default:
		if !utf8.Valid(data) || strings.IndexFunc(string(data), func(r rune) bool {
			return r < ' ' && r != '\r' && r != '\n' && r != '\t'
		}) != -1 {
			return Snapshot{}, ErrFormat
		}
		media = "text/plain"
	}
	if !accepts(filepath.Ext(name), media, len(data)) {
		return Snapshot{}, ErrFormat
	}
	return Snapshot{Revision: stamp, Media: media, Data: data}, nil
}
