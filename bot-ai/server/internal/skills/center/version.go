// Package center 管理本机已发布的技能、范围规则和调用记录。由启动入口装配一次，复用原数据库与个人库。
//
// svc, err := center.New(ctx, db, library)
// if err != nil { return err }
// items, err := svc.List(ctx)
package center

import (
	"context"
	"database/sql"
	"errors"
	"os/exec"
	"regexp"
	"sync"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
)

// Service 序列化发布，读取快照不占用写锁。
type Service struct {
	// builtin 保存本次启动验证过的只读包，开始接收请求后不再改变。
	builtin []Item
	// repo 是本机数据边界。
	repo repository
	// library 复用原文件校验与读写锁。
	library *skills.Library
	// mu 避免并发首次发现和发布交错。
	mu sync.Mutex
	// slots 每个本机服务并行准备上限为二。
	slots chan struct{}
	// HasMCP 只查询已授权的资源，不启动外部服务器。
	HasMCP func(context.Context, contract.Target, string) bool
	// ValidMCP 在发布时核实配置 UUID 和工具名，旧不可变版本仍按原标识读取。
	ValidMCP func(context.Context, string, string) bool
	// ResolveTarget 由宿主在开放路由前安装，不允许传入绝对路径。
	ResolveTarget func(context.Context, contract.Target) (contract.Target, error)
}

// New 在请求进入前恢复未结算记录，不启动常驻协程。
func New(ctx context.Context, db *sql.DB, l *skills.Library) (*Service, error) {
	s := &Service{repo: repository{db}, library: l, slots: make(chan struct{}, 2)}
	return s, s.repo.recover(ctx)
}

// Dependencies 是维护者声明的必需资源，不包含安装命令。
type Dependencies struct {
	// Runtime 为 PATH 中的解释器名，空串不要求。
	Runtime string `json:"runtime"`
	// MCP 为配置 UUID，旧版本兼容稳定平台别名。
	MCP string `json:"mcp"`
	// Tool 为指定服务器上的必需工具原名，空表示任一授权工具。
	Tool string `json:"tool,omitempty"`
	// File 为必需模板的包内路径。
	File string `json:"file"`
}

// Version 是只读发布清单。
type Version struct {
	// PackageID 仅内置版本使用，个人副本不继承。
	PackageID string `json:"packageId,omitempty"`
	// PackageVersion 是清单版本，与不可变快照身份分离。
	PackageVersion string `json:"packageVersion,omitempty"`
	// PackageDigest 绑定包内全部文件及工具契约。
	PackageDigest string `json:"packageDigest,omitempty"`
	// VersionID 是不可变引用。
	VersionID string `json:"versionId"`
	// Digest 是完整包指纹。
	Digest string `json:"bundleDigest"`
	// Files 包含空目录和执行属性。
	Files []skills.Entry `json:"files"`
	// Requires 是本版依赖。
	Requires Dependencies `json:"requires"`
}

// Item 是工作副本和已发布版本的比较结果。
type Item struct {
	// Origin 区分工作目录与系统资源。
	Origin contract.Origin `json:"origin"`
	// Instructions 只对内置说明公开，个人文件仍走原读取接口。
	Instructions string `json:"instructions,omitempty"`
	Version
	// SkillID 删除重建后变化。
	SkillID string `json:"skillId"`
	// Name 是用户可识别的库标题。
	Name string `json:"name"`
	// Description 是目录公开摘要。
	Description string `json:"description"`
	// Slug 是旧快捷输入中的别名。
	Slug string `json:"slug"`
	// Enabled 停用后阻断所有新交付。
	Enabled bool `json:"enabled"`
	// Pending 非空表示工作副本有未确认修改。
	Pending *Version `json:"pending,omitempty"`
	// Retained 是回滚后保留的工作副本，允许继续使用已回滚的发布。
	Retained *Version `json:"retained,omitempty"`
	// Invalid 文件校验失败时仅允许修复。
	Invalid bool `json:"invalid,omitempty"`
	// working 是最近一次确认工作目录的摘要。
	working string
}

// Action 只允许明确发布、回滚和切换状态。
type Action string

const (
	// Publish 确认当前工作副本。
	Publish Action = "publish"
	// Rollback 复制历史快照形成新版本。
	Rollback Action = "rollback"
	// Enable 恢复可用。
	Enable Action = "enable"
	// Disable 禁止后续调用。
	Disable Action = "disable"
)

// Release 绑定用户看到的版本和工作摘要。
type Release struct {
	// Action 为明确操作。
	Action Action `json:"action"`
	// Expected 是操作前指针。
	Expected string `json:"expected"`
	// Digest 为展示的工作副本摘要。
	Digest string `json:"digest"`
	// Previous 仅用于回滚。
	Previous string `json:"previous"`
	// Requires 仅发布时采用。
	Requires Dependencies `json:"requires"`
}

// scan 在事务外读取完整包，仅首次发现自动建立基线。
func (s *Service) scan(ctx context.Context, slug string) (Item, error) {
	b, err := s.library.ChatSkill(ctx, slug)
	if err != nil {
		return Item{Slug: slug, Invalid: true, Version: Version{Files: []skills.Entry{}}}, err
	}
	files, digest, raw := b.Snapshot()
	v, err := s.repo.find(ctx, "", slug)
	if errors.Is(err, skills.ErrMissing) {
		v = Item{Slug: slug, working: digest, Version: Version{Files: files, Digest: digest}}
		if err = s.repo.publish(ctx, v, raw); err != nil {
			return Item{}, err
		}
		return s.repo.find(ctx, "", slug)
	}
	if err == nil && v.working != digest {
		v.Pending = &Version{Digest: digest, Files: files, Requires: v.Requires}
	} else if err == nil && v.Digest != digest {
		v.Retained = &Version{Digest: digest, Files: files, Requires: v.Requires}
	}
	return v, err
}

// List 分项报告不可用的工作副本，不因一次坏包中断其余目录。
func (s *Service) List(ctx context.Context) ([]Item, error) {
	list, err := s.library.List(ctx)
	if err != nil {
		return nil, err
	}
	items := []Item{}
	for _, m := range list {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.mu.Lock()
		v, err := s.scan(ctx, m.ID)
		s.mu.Unlock()
		if err != nil && !v.Invalid {
			return nil, err
		}
		v.Origin = contract.Platform
		v.Name, v.Description = m.Name, m.Description
		items = append(items, v)
	}
	for _, system := range s.builtin {
		v, e := s.repo.find(ctx, system.SkillID, "")
		if e != nil {
			return nil, e
		}
		system.Enabled = v.Enabled
		items = append(items, system)
	}
	return items, ctx.Err()
}

// Versions 查询不可变版本清单，不暴露快照正文。
func (s *Service) Versions(ctx context.Context, id string) ([]Version, error) {
	return s.repo.versions(ctx, id)
}

// dependencyName 拒绝路径、命令行和环境变量。
var dependencyName = regexp.MustCompile("^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,79}$")

// Check 按需核对运行时与文件，MCP 留到实际连接校验。
func (v Version) Check() error {
	d := v.Requires
	if d.Runtime != "" {
		if !dependencyName.MatchString(d.Runtime) {
			return skills.ErrInput
		}
		if _, err := exec.LookPath(d.Runtime); err != nil {
			return skills.ErrMissing
		}
	}
	if d.MCP != "" && !dependencyName.MatchString(d.MCP) || d.Tool != "" && (d.MCP == "" || len(d.Tool) > 256) {
		return skills.ErrInput
	}
	if d.File != "" {
		for _, f := range v.Files {
			if !f.Directory && f.Path == d.File {
				return nil
			}
		}
		return skills.ErrMissing
	}
	return nil
}

// Release 在锁内复查预览摘要，回滚只移动发布版本，不覆盖用户工作目录。
func (s *Service) Release(ctx context.Context, id string, a Release) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := s.repo.find(ctx, id, "")
	if err != nil {
		return err
	}
	if v.VersionID != a.Expected {
		return skills.ErrStale
	}
	if v.PackageID != "" && a.Action != Enable && a.Action != Disable {
		return skills.ErrInput
	}
	switch a.Action {
	case Enable, Disable:
		v.Enabled = a.Action == Enable
		return s.repo.change(ctx, v, false)
	case Publish:
		if a.Requires.MCP != "" && (s.ValidMCP == nil || !s.ValidMCP(ctx, a.Requires.MCP, a.Requires.Tool)) {
			return skills.ErrInput
		}
		b, err := s.library.ChatSkill(ctx, v.Slug)
		if err != nil {
			return err
		}
		files, digest, raw := b.Snapshot()
		if digest != a.Digest {
			return skills.ErrStale
		}
		v.Files, v.Digest, v.working, v.Requires = files, digest, digest, a.Requires
		if err := v.Check(); err != nil {
			return err
		}
		return s.repo.publish(ctx, v, raw)
	case Rollback:
		old, raw, err := s.repo.load(ctx, id, a.Previous)
		if err != nil {
			return err
		}
		if _, err = skills.Restore(raw, old.Digest); err != nil {
			return err
		}
		old.VersionID = v.VersionID
		v.Version = old
		return s.repo.publish(ctx, v, raw)
	default:
		return skills.ErrInput
	}
}

// Delete 在原目录移除前撤销身份，失败时保留停用状态供重新核对。
func (s *Service) Delete(ctx context.Context, slug, revision string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.library.Detail(ctx, slug)
	if err != nil {
		return err
	}
	if d.Revision != revision {
		return skills.ErrStale
	}
	v, err := s.repo.find(ctx, "", slug)
	if err == nil {
		v.Enabled = false
		if err = s.repo.change(ctx, v, false); err != nil {
			return err
		}
	} else if !errors.Is(err, skills.ErrMissing) {
		return err
	}
	if err = s.library.Delete(ctx, slug, revision); err != nil {
		return err
	}
	if v.SkillID != "" {
		return s.repo.change(context.WithoutCancel(ctx), v, true)
	}
	return nil
}

// Edit 兼容旧编辑入口，先锁定原版，拒绝把未确认的模板修改一并发布。
func (s *Service) Edit(ctx context.Context, slug, revision, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := s.scan(ctx, slug)
	if err != nil {
		return err
	}
	if v.Pending != nil || v.working != v.Digest {
		return skills.ErrStale
	}
	if err = s.library.Edit(ctx, slug, revision, text); err != nil {
		return err
	}
	b, err := s.library.ChatSkill(ctx, slug)
	if err != nil {
		return err
	}
	files, digest, raw := b.Snapshot()
	if len(files) != len(v.Files) {
		return skills.ErrStale
	}
	for i, f := range files {
		if f.Path != skills.MainFile && v.Files[i] != f {
			return skills.ErrStale
		}
	}
	v.Files, v.working, v.Digest = files, digest, digest
	return s.repo.publish(ctx, v, raw)
}
