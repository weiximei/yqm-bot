package skills

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// maxChatEntries 覆盖每个合法文件的最深目录链，另计 Skill 根目录和来源元数据。
const maxChatEntries = MaxFiles*((maxPathBytes+1)/2) + 2

// workspaceChatDirectory 归集工作目录内的平台 Skill 临时副本。
const workspaceChatDirectory = ".yqm-bot"

// workspaceGitIgnore 是暂存目录内的 Git 忽略文件，规则也忽略文件自身。
const workspaceGitIgnore = ".gitignore"

// workspaceGitIgnoreRules 追加在已有规则之后，覆盖暂存目录的全部未跟踪内容。
const workspaceGitIgnoreRules = "\n# yqm-bot local workspace files\n*\n"

// workspaceGitIgnoreMu 避免并行聊天重复写入同一条忽略规则。
var workspaceGitIgnoreMu sync.Mutex

// ChatBundle 是用户选中 Skill 的完整快照，不包含平台私有元数据。
type ChatBundle struct {
	// files 保持相对路径、内容和本轮所需的运行权限。
	files []chatFile
	// directories 保留相对目录，包括未存放文件的目录。
	directories []string
	// main 是已经核验的主说明，供本轮提示使用。
	main string
}

// chatFile 保存本轮要交给工具的一份普通文件。
type chatFile struct {
	File
	// executable 记录存量执行权限或脚本的 shebang。
	executable bool
	// mode 是原始执行位，和 shebang 推导的运行权限分开计算摘要。
	mode uint32
}

// Instructions 返回 SKILL.md 正文。
func (b *ChatBundle) Instructions() string { return b.main }

// HasAssets 表示主说明之外还有模板、资料或脚本。
func (b *ChatBundle) HasAssets() bool { return len(b.files) > 1 }

// ChatSkill 在同一次有界读取中获取完整 Skill，读取过程中避免和平台编辑交错。
//
//	bundle, err := library.ChatSkill(ctx, "weekly-report")
func (l *Library) ChatSkill(ctx context.Context, id string) (*ChatBundle, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	root, err := l.lookup(ctx, id)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(id)
	if err != nil {
		return nil, missing(err)
	}
	if !info.IsDir() {
		return nil, ErrInput
	}
	bundle := &ChatBundle{}
	remaining, visited := int64(MaxBytes), 0
	seen := make(map[string]bool)
	err = fs.WalkDir(root.FS(), id, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		visited++
		if visited > maxChatEntries {
			return ErrInput
		}
		if name == id || name == id+"/"+sourceFile {
			return nil
		}
		relative := strings.TrimPrefix(name, id+"/")
		if !validPath(relative) {
			return ErrInput
		}
		key := strings.ToLower(relative)
		if seen[key] {
			return ErrInput
		}
		seen[key] = true
		if entry.IsDir() {
			bundle.directories = append(bundle.directories, relative)
			return nil
		}
		if !entry.Type().IsRegular() || len(bundle.files) == MaxFiles {
			return ErrInput
		}
		limit := remaining
		if relative == MainFile {
			limit = min(limit, maxMarkdown)
		}
		data, info, err := readRegular(root, name, limit)
		if err != nil {
			return err
		}
		remaining -= int64(len(data))
		bundle.files = append(bundle.files, chatFile{
			File: File{Path: relative, Data: data},
			mode: uint32(info.Mode().Perm() & 0111), executable: info.Mode().Perm()&0100 != 0 || bytes.HasPrefix(data, []byte("#!")),
		})
		if relative == MainFile {
			if _, err := markdown(id, data); err != nil {
				return err
			}
			bundle.main = string(data)
		}
		return nil
	})
	if err != nil {
		return nil, missing(err)
	}
	if bundle.main == "" {
		return nil, ErrInput
	}
	return bundle, nil
}

// Stage 在工作目录的 .yqm-bot 下创建 Git 忽略的私有副本。工作目录为空时使用系统临时目录。
// 清理仅删除本轮副本，保留工作目录中的 .yqm-bot 及已有内容。
// 复制保留子目录和可执行脚本，不运行文件或改动 Skill 库。
//
//	directory, cleanup, err := bundle.Stage(ctx, workspace)
func (b *ChatBundle) Stage(ctx context.Context, workspace string) (string, func(), error) {
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	root, err := openChatStageRoot(workspace)
	if err != nil {
		return "", nil, err
	}
	name := ".yqm-skill-" + uuid.NewString()
	if err := root.Mkdir(name, 0700); err != nil {
		_ = root.Close()
		return "", nil, err
	}
	identity, err := root.Lstat(name)
	if err != nil || !identity.IsDir() {
		_ = root.Close()
		return "", nil, ErrInput
	}
	// cleanup 只清理本轮创建的目录。短暂占用时有界重试，身份变化时保留现场。
	cleanup := sync.OnceFunc(func() {
		defer root.Close()
		for attempt := range 3 {
			if attempt > 0 {
				time.Sleep(time.Duration(attempt) * 25 * time.Millisecond)
			}
			actual, statErr := root.Lstat(name)
			if errors.Is(statErr, fs.ErrNotExist) {
				return
			}
			if statErr == nil && !os.SameFile(identity, actual) {
				log.Printf("Skill 副本身份变化，已跳过清理 %s", name)
				return
			}
			if statErr == nil && root.RemoveAll(name) == nil {
				return
			}
		}
		log.Printf("Skill 副本清理失败 %s", name)
	})
	for _, directory := range b.directories {
		if err := ctx.Err(); err != nil {
			cleanup()
			return "", nil, err
		}
		if err := root.MkdirAll(path.Join(name, directory), 0700); err != nil {
			cleanup()
			return "", nil, err
		}
	}
	for _, file := range b.files {
		if err := ctx.Err(); err != nil {
			cleanup()
			return "", nil, err
		}
		target := path.Join(name, file.Path)
		if err := root.MkdirAll(path.Dir(target), 0700); err != nil {
			cleanup()
			return "", nil, err
		}
		mode := fs.FileMode(0600)
		if file.executable {
			mode = 0700
		}
		if err := root.WriteFile(target, file.Data, mode); err != nil {
			cleanup()
			return "", nil, fmt.Errorf("复制 Skill 文件: %w", err)
		}
	}
	return filepath.Join(root.Name(), name), cleanup, nil
}

// openChatStageRoot 打开暂存根，复用工作目录中的实际 .yqm-bot 并核对其身份。
func openChatStageRoot(workspace string) (*os.Root, error) {
	if workspace == "" {
		temp, err := filepath.Abs(os.TempDir())
		if err != nil {
			return nil, err
		}
		return os.OpenRoot(temp)
	}
	name, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	project, err := os.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	defer project.Close()
	if err := project.Mkdir(workspaceChatDirectory, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	expected, err := project.Lstat(workspaceChatDirectory)
	if err != nil {
		return nil, err
	}
	if !expected.IsDir() {
		return nil, ErrInput
	}
	root, err := project.OpenRoot(workspaceChatDirectory)
	if err != nil {
		return nil, err
	}
	if actual, err := root.Stat("."); err != nil || !os.SameFile(expected, actual) {
		_ = root.Close()
		return nil, ErrInput
	}
	if err := ensureWorkspaceGitIgnore(root); err != nil {
		_ = root.Close()
		return nil, err
	}
	return root, nil
}

// ensureWorkspaceGitIgnore 在复制附件前安装目录内的规则，保留用户已有规则。
func ensureWorkspaceGitIgnore(root *os.Root) (err error) {
	workspaceGitIgnoreMu.Lock()
	defer workspaceGitIgnoreMu.Unlock()

	flags := os.O_RDWR | os.O_APPEND
	expected, err := root.Lstat(workspaceGitIgnore)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		flags |= os.O_CREATE | os.O_EXCL
	case err != nil:
		return err
	case !expected.Mode().IsRegular():
		return ErrInput
	}
	file, err := root.OpenFile(workspaceGitIgnore, flags, 0600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	actual, err := file.Stat()
	if err != nil {
		return err
	}
	if expected != nil && !os.SameFile(expected, actual) {
		return ErrInput
	}
	var suffix [len(workspaceGitIgnoreRules)]byte
	if offset := actual.Size() - int64(len(suffix)); offset >= 0 {
		if _, err := file.ReadAt(suffix[:], offset); err != nil {
			return err
		}
		if string(suffix[:]) == workspaceGitIgnoreRules {
			return nil
		}
	}
	_, err = file.WriteString(workspaceGitIgnoreRules)
	return err
}
