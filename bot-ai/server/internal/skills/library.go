// Package skills 管理本机个人 Skill 文件库及生成、导入和编辑共用的校验规则。
package skills

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Source 是个人库中 Skill 的创建来源，磁盘元数据长期保留该值。
type Source string

const (
	// SourceImported 是从用户选定目录复制的 Skill，也是无元数据文件夹的默认来源。
	SourceImported Source = "imported"
	// SourceAgent 是通过创建对话生成的 Skill。
	SourceAgent Source = "agent"
	// MainFile 是 Skill 根目录的说明文件。
	MainFile = "SKILL.md"
	// MaxBytes 是整个导入目录允许的原始字节数。
	MaxBytes = 8 << 20
	// MaxFiles 是一次发布允许的常规文件数。
	MaxFiles = 128
	// maxMarkdown 是主文件允许的原始字节数。
	maxMarkdown = 256 << 10
	// maxPathBytes 是相对文件路径允许的字节数。
	maxPathBytes = 240
	// sourceFile 是服务私有的来源信息，不向浏览器公开。
	sourceFile = ".yqm-source"
)

var (
	// ErrInput 表示文件、目录名或内容无法安全使用。
	ErrInput = errors.New("Skill 数据无效")
	// ErrMissing 表示技能或指定文件已不存在。
	ErrMissing = errors.New("Skill 或文件已不存在")
	// ErrDuplicate 表示目录身份已被占用。
	ErrDuplicate = errors.New("同名 Skill 已存在，请修改目录名称")
	// ErrStale 表示另一个写入已改变当前技能。
	ErrStale = errors.New("Skill 已更新，请重新打开后操作")
	// slug 约束持久目录名，与平台保留名的检查组合使用。
	slug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// File 是一个文件夹中的普通文件，JSON 中 Data 使用 Base64 保留原字节。
type File struct {
	// Path 是相对 Skill 根的路径，以 / 分隔。
	Path string `json:"path"`
	// Data 是普通文件的原字节，附带文件可为二进制。
	Data []byte `json:"data"`
}

// Package 是已选目录的内容，或 Agent 生成后等待发布的文件。
type Package struct {
	// ID 是小写 a-z、数字和单连字符组成的目录名。
	ID string `json:"id"`
	// Files 为 Skill 根目录内的文件，须包含唯一的 SKILL.md。
	Files []File `json:"files"`
}

// Summary 是列表、详情和发布共用的真实文件信息。
type Summary struct {
	// ID 是本机个人库中稳定的目录名。
	ID string `json:"id"`
	// Name 是 Markdown 标题或 frontmatter 名称，缺省为目录名。
	Name string `json:"name"`
	// Description 是 frontmatter 描述或 Markdown 首段，可为空。
	Description string `json:"description"`
	// Source 是持久化的来源。
	Source Source `json:"source"`
	// UpdatedAt 是 SKILL.md 的最后更新时间，Unix 毫秒。预览时为零。
	UpdatedAt int64 `json:"updatedAt"`
	// Revision 绑定当前 SKILL.md 的内容和修改时间，导入预览为空。
	Revision string `json:"revision"`
}

// Detail 是一个 Skill 的公共元数据及可浏览的文件清单。
type Detail struct {
	Summary
	// Files 是按路径排序的文件列表，主文件排在首位。
	Files []string `json:"files"`
}

// Library 用已配置的数据根派生个人库，串行完成同库内的发布、编辑和删除。
type Library struct {
	// dataDir 是已由本机服务初始化的 .yqm-bot 或测试目录。
	dataDir string
	// mu 保护库内的读写次序，读者看不到事务中间状态。
	mu sync.RWMutex
}

// New 建立本机库，首次发布时创建技能目录。没有长期打开的文件资源。
//
//	library := skills.New(dataDir)
//	list, err := library.List(ctx)
func New(dataDir string) *Library {
	return &Library{dataDir: dataDir}
}

// Preview 校验完整文件夹并返回只读摘要，不接触磁盘。
func (l *Library) Preview(ctx context.Context, pack Package, source Source) (Detail, error) {
	if err := ctx.Err(); err != nil {
		return Detail{}, err
	}
	if !validID(pack.ID) || (source != SourceAgent && source != SourceImported) ||
		len(pack.Files) == 0 || len(pack.Files) > MaxFiles {
		return Detail{}, ErrInput
	}
	var main []byte
	var total int
	names := make(map[string]bool, len(pack.Files))
	files := make([]string, 0, len(pack.Files))
	for _, file := range pack.Files {
		total += len(file.Data)
		key := strings.ToLower(file.Path)
		if total > MaxBytes || !validPath(file.Path) || names[key] {
			return Detail{}, fmt.Errorf("%w：目录文件重复、路径不受支持或大小超限", ErrInput)
		}
		names[key] = true
		files = append(files, file.Path)
		if file.Path == MainFile {
			main = file.Data
		}
	}
	for key := range names {
		for dir := path.Dir(key); dir != "."; dir = path.Dir(dir) {
			if names[dir] {
				return Detail{}, fmt.Errorf("%w：文件与目录重名", ErrInput)
			}
		}
	}
	meta, err := markdown(pack.ID, main)
	if err != nil {
		return Detail{}, err
	}
	meta.Source = source
	sortFiles(files)
	return Detail{Summary: meta, Files: files}, nil
}

// List 返回可读取的个人技能，空目录以空列表返回。
func (l *Library) List(ctx context.Context) ([]Summary, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	result := make([]Summary, 0)
	root, err := l.open(false)
	if errors.Is(err, fs.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entries, err := dir.ReadDir(64)
		for _, entry := range entries {
			if !entry.IsDir() || !validID(entry.Name()) {
				continue
			}
			item, readErr := summary(root, entry.Name())
			switch {
			case readErr == nil:
				result = append(result, item)
			case errors.Is(readErr, ErrInput), errors.Is(readErr, fs.ErrNotExist):
				// 外部创建中或不完整的目录不阻断已校验 Skill 的读取。
			default:
				return nil, readErr
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	slices.SortFunc(result, func(a, b Summary) int {
		if a.UpdatedAt > b.UpdatedAt {
			return -1
		}
		if a.UpdatedAt < b.UpdatedAt {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	return result, nil
}

// Detail 读取一个技能的可浏览文件清单，不向工作台注入或执行其内容。
func (l *Library) Detail(ctx context.Context, id string) (Detail, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	root, err := l.lookup(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	defer root.Close()
	meta, err := summary(root, id)
	if err != nil {
		return Detail{}, missing(err)
	}
	files := make([]string, 0)
	visited := 0
	err = fs.WalkDir(root.FS(), id, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		visited++
		if visited > MaxFiles*4 {
			return fmt.Errorf("%w：文件数超出上限", ErrInput)
		}
		relative := strings.TrimPrefix(name, id+"/")
		if entry.Type().IsRegular() && validPath(relative) {
			files = append(files, relative)
		}
		return nil
	})
	if err != nil {
		return Detail{}, err
	}
	sortFiles(files)
	return Detail{Summary: meta, Files: files}, nil
}

// ReadFile 读取已校验的相对文件，限制大小并拒绝符号链接及特殊文件。
func (l *Library) ReadFile(ctx context.Context, id, file string) ([]byte, error) {
	if !validPath(file) {
		return nil, ErrInput
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	root, err := l.lookup(ctx, id)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	data, _, err := readRegular(root, id+"/"+file, MaxBytes)
	return data, missing(err)
}

// Publish 原子发布校验后的目录。同名时不替换既有 Skill。
func (l *Library) Publish(ctx context.Context, pack Package, source Source) (Detail, error) {
	detail, err := l.Preview(ctx, pack, source)
	if err != nil {
		return Detail{}, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	root, err := l.open(true)
	if err != nil {
		return Detail{}, err
	}
	defer root.Close()
	if _, err := root.Lstat(pack.ID); err == nil {
		return Detail{}, ErrDuplicate
	} else if !errors.Is(err, fs.ErrNotExist) {
		return Detail{}, err
	}
	stage, err := os.MkdirTemp(root.Name(), ".stage-")
	if err != nil {
		return Detail{}, err
	}
	tmp := filepath.Base(stage)
	defer root.RemoveAll(tmp)
	for _, file := range pack.Files {
		if err := ctx.Err(); err != nil {
			return Detail{}, err
		}
		target := tmp + "/" + file.Path
		if err := root.MkdirAll(path.Dir(target), 0700); err != nil {
			return Detail{}, err
		}
		if err := root.WriteFile(target, file.Data, 0600); err != nil {
			return Detail{}, err
		}
	}
	if err := root.WriteFile(tmp+"/"+sourceFile, []byte(source), 0600); err != nil {
		return Detail{}, err
	}
	if err := ctx.Err(); err != nil {
		return Detail{}, err
	}
	meta, err := summary(root, tmp)
	if err != nil {
		return Detail{}, err
	}
	if err := root.Rename(tmp, pack.ID); err != nil {
		return Detail{}, err
	}
	detail.Revision, detail.UpdatedAt = meta.Revision, meta.UpdatedAt
	return detail, nil
}

// Edit 替换主说明文件，校验修订号及 Markdown 后原子发布。
func (l *Library) Edit(ctx context.Context, id, revision, text string) error {
	if !validID(id) || revision == "" {
		return ErrInput
	}
	if _, err := markdown(id, []byte(text)); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	root, err := l.lookup(ctx, id)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := checkRevision(root, id, revision); err != nil {
		return err
	}
	stage, err := os.CreateTemp(root.Name(), ".edit-")
	if err != nil {
		return err
	}
	tmp := filepath.Base(stage.Name())
	defer root.Remove(tmp)
	_, writeErr := stage.WriteString(text)
	if err := errors.Join(writeErr, stage.Close()); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return root.Rename(tmp, id+"/"+MainFile)
}

// Delete 先从可见库移除已确认目录，再清理附带文件。
func (l *Library) Delete(ctx context.Context, id, revision string) error {
	if revision == "" {
		return ErrInput
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	root, err := l.lookup(ctx, id)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := checkRevision(root, id, revision); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(root.Name(), ".delete-")
	if err != nil {
		return err
	}
	tmp := filepath.Base(stage)
	defer root.RemoveAll(tmp)
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := root.Rename(id, tmp+"/skill"); err != nil {
		return err
	}
	return root.RemoveAll(tmp)
}

// lookup 验证上下文和目录标识，并把缺少库的情况映射为资源不存在。
func (l *Library) lookup(ctx context.Context, id string) (*os.Root, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validID(id) {
		return nil, ErrInput
	}
	root, err := l.open(false)
	return root, missing(err)
}

// open 把读写限定到已配置数据目录中的普通 Skill 库。
func (l *Library) open(create bool) (*os.Root, error) {
	data, err := os.OpenRoot(l.dataDir)
	if err != nil {
		return nil, err
	}
	defer data.Close()
	const name = "skill"
	if create {
		if err := data.Mkdir(name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	info, err := data.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w：本机 Skill 库必须是常规目录", ErrInput)
	}
	return data.OpenRoot(name)
}

// summary 从主文件获取可见名、来源和并发修订令牌。
func summary(root *os.Root, id string) (Summary, error) {
	data, info, err := readRegular(root, id+"/"+MainFile, maxMarkdown)
	if err != nil {
		return Summary{}, err
	}
	value, err := markdown(id, data)
	if err != nil {
		return Summary{}, err
	}
	value.Source = SourceImported
	if raw, _, err := readRegular(root, id+"/"+sourceFile, 32); err == nil && Source(raw) == SourceAgent {
		value.Source = SourceAgent
	}
	sum := sha256.Sum256(data)
	value.UpdatedAt = info.ModTime().UnixMilli()
	value.Revision = fmt.Sprintf("%d-%s", info.ModTime().UnixNano(), hex.EncodeToString(sum[:]))
	return value, nil
}

// checkRevision 防止旧详情覆盖用户刚保存的新内容。
func checkRevision(root *os.Root, id, revision string) error {
	value, err := summary(root, id)
	if err != nil {
		return missing(err)
	}
	if value.Revision != revision {
		return ErrStale
	}
	return nil
}

// readRegular 逐级核验类型并读取有界内容。os.Root 额外限制文件解析边界。
func readRegular(root *os.Root, file string, limit int64) ([]byte, fs.FileInfo, error) {
	for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
		info, err := root.Lstat(dir)
		if err != nil {
			return nil, nil, err
		}
		if !info.IsDir() {
			return nil, nil, ErrInput
		}
	}
	info, err := root.Lstat(file)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, nil, ErrInput
	}
	handle, err := root.Open(file)
	if err != nil {
		return nil, nil, err
	}
	defer handle.Close()
	data, err := io.ReadAll(io.LimitReader(handle, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = ErrInput
	}
	return data, info, err
}

// markdown 支持标准 YAML 元数据及设计稿展示的普通 Markdown 标题。
func markdown(id string, raw []byte) (Summary, error) {
	value := Summary{ID: id, Name: id}
	if len(raw) == 0 || len(raw) > maxMarkdown || !utf8.Valid(raw) || bytes.ContainsRune(raw, 0) {
		return value, fmt.Errorf("%w：请提供有效的 UTF-8 SKILL.md", ErrInput)
	}
	text := strings.TrimSpace(strings.ReplaceAll(strings.TrimPrefix(string(raw), "\ufeff"), "\r\n", "\n"))
	lines := strings.Split(text, "\n")
	if lines[0] == "---" {
		end := slices.Index(lines[1:], "---") + 1
		var header struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		}
		if end < 2 || end > 100 || yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &header) != nil ||
			strings.TrimSpace(header.Name) == "" || strings.TrimSpace(header.Description) == "" {
			return value, fmt.Errorf("%w：SKILL.md 元数据须包含 name 和 description", ErrInput)
		}
		value.Name, value.Description = strings.TrimSpace(header.Name), strings.TrimSpace(header.Description)
		lines = lines[end+1:]
	}
	if strings.TrimSpace(strings.Join(lines, "\n")) == "" {
		return value, fmt.Errorf("%w：SKILL.md 缺少正文", ErrInput)
	}
	var title string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if title == "" && strings.HasPrefix(line, "# ") {
			title = strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
		if value.Description == "" && line != "" && !strings.HasPrefix(line, "#") {
			value.Description = line
		}
		if title != "" && value.Description != "" {
			break
		}
	}
	if title != "" {
		value.Name = title
	}
	value.Name = truncate(value.Name, 120)
	value.Description = truncate(value.Description, 500)
	return value, nil
}

// truncate 限制列表展示字段的字符数量。
func truncate(value string, limit int) string {
	count := 0
	for offset := range value {
		if count == limit {
			return value[:offset]
		}
		count++
	}
	return value
}

// validID 只接受可移植且无歧义的 Skill 目录标识。
func validID(id string) bool { return len(id) <= 64 && slug.MatchString(id) && !reserved(id) }

// validPath 拒绝路径穿越、隐藏的内部元数据和 Windows 特殊文件名。
func validPath(p string) bool {
	if p == "." || !fs.ValidPath(p) || len(p) > maxPathBytes || strings.ContainsAny(p, `\:*?"<>|`) ||
		strings.ContainsFunc(p, unicode.IsControl) {
		return false
	}
	for _, segment := range strings.Split(p, "/") {
		if strings.EqualFold(segment, sourceFile) || strings.HasSuffix(segment, ".") ||
			strings.HasSuffix(segment, " ") || reserved(segment) {
			return false
		}
	}
	return true
}

// reserved 匹配 Windows 设备名称，即使目标主机当前是 macOS 或 Linux。
func reserved(name string) bool {
	base, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch base {
	case "CON", "NUL", "PRN", "AUX", "CONIN$", "CONOUT$":
		return true
	}
	letters := []rune(base)
	return len(letters) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) &&
		strings.ContainsRune("123456789¹²³", letters[3])
}

// sortFiles 使主文件优先，附带文件按相对路径显示。
func sortFiles(files []string) {
	slices.Sort(files)
	if i := slices.Index(files, MainFile); i > 0 {
		copy(files[1:i+1], files[:i])
		files[0] = MainFile
	}
}

// missing 将磁盘不存在统一映射为 API 资源不存在。
func missing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return ErrMissing
	}
	return err
}
