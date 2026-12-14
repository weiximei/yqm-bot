// Package skillcatalog 读取 CLI 配置目录中的可手动调用 Skill 元数据。
package skillcatalog

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"gopkg.in/yaml.v3"
)

// Directory 是适配器确定的一层 CLI Skill 查找路径。
type Directory struct {
	// Path 是已登记工作区或 CLI 配置里的目录。
	Path string
	// Namespace 是 CLI 插件前缀，普通用户与工作区技能留空。
	Namespace string
	// Origin 记录该目录属于当前项目还是 CLI 配置。
	Origin ai.ChatResourceOrigin
}

// skillHeader 只解码首部所需字段，忽略 Skill 正文和附带资源。
type skillHeader struct {
	// Name 是允许使用的前置名称，空值沿用目录名。
	Name string `yaml:"name"`
	// Description 是候选摘要，空值表示未声明。
	Description string `yaml:"description"`
	// UserInvocable 为 false 时不提供直接调用的入口，未配置时为 true。
	UserInvocable bool `yaml:"user-invocable"`
}

// Read 按目录优先级读取一层 Skill，空目录跳过，取消立即结束。
//
//	items := skillcatalog.Read(ctx, []skillcatalog.Directory{{Path: skillFolder}}, true)
func Read(ctx context.Context, dirs []Directory, directoryName bool) []ai.SkillSuggestion {
	var items []ai.SkillSuggestion
	for _, dir := range dirs {
		if ctx.Err() != nil {
			break
		}
		parent, err := os.OpenRoot(dir.Path)
		if err != nil {
			continue
		}
		listing, err := parent.Open(".")
		if err != nil {
			_ = parent.Close()
			continue
		}
		// 按批读取，既保留大目录里的正常候选，也支持取消和退出清理。
		for ctx.Err() == nil {
			entries, readErr := listing.ReadDir(64)
			for _, entry := range entries {
				if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
					continue
				}
				if item, ok := readSkill(dir, entry.Name(), directoryName); ok {
					items = append(items, item)
				}
			}
			if readErr != nil {
				break
			}
		}
		_ = listing.Close()
		_ = parent.Close()
	}
	return items
}

// readSkill 真实读取目标目录的 SKILL.md，允许 CLI 的目录级符号链接。
func readSkill(dir Directory, folder string, directoryName bool) (ai.SkillSuggestion, bool) {
	var item ai.SkillSuggestion
	root, err := os.OpenRoot(filepath.Join(dir.Path, folder))
	if err != nil {
		return item, false
	}
	defer root.Close()
	info, err := root.Stat("SKILL.md")
	if err != nil || !info.Mode().IsRegular() {
		return item, false
	}
	file, err := root.Open("SKILL.md")
	if err != nil {
		return item, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 32<<10))
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return item, false
	}
	header := skillHeader{UserInvocable: true}
	data = bytes.ReplaceAll(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), []byte("\r\n"), []byte("\n"))
	if front, ok := bytes.CutPrefix(data, []byte("---\n")); ok {
		front, _, closed := bytes.Cut(front, []byte("\n---"))
		if !closed || yaml.Unmarshal(front, &header) != nil || !header.UserInvocable {
			return item, false
		}
	}
	name := strings.TrimSpace(header.Name)
	if directoryName || name == "" {
		name = folder
	}
	return ai.SkillSuggestion{Name: dir.Namespace + name, Description: header.Description, Origin: dir.Origin}, true
}
