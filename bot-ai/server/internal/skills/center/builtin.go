package center

import (
	"context"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/builtin"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
)

// qualified 的内部别名含冒号，无法与合法个人目录名碰撞。
func qualified(o contract.Origin, slug string) string {
	if o == contract.Builtin {
		return "builtin:" + slug
	}
	return slug
}

// installed 仅承认当前二进制注册的系统身份，降级遗留的数据库记录不能单独激活。
func (s *Service) installed(id, pkg string) bool {
	for _, v := range s.builtin {
		if v.SkillID == id && (pkg == "" || v.PackageID == pkg) {
			return true
		}
	}
	return false
}

// Install 在启动期登记只读快照，保留停用状态和固定版本，拒绝同版异文。
// 例如 err := svc.Install(ctx, id, version, digest, pack, deps)。
func (s *Service) Install(ctx context.Context, id, version, digest string, pack skills.Package, deps Dependencies) error {
	meta, err := s.library.Preview(ctx, pack, skills.SourceImported)
	if err != nil {
		return err
	}
	b := skills.SystemBundle(pack)
	files, hash, raw := b.Snapshot()
	slug := qualified(contract.Builtin, pack.ID)
	v := Item{SkillID: id, Slug: slug, working: hash, Version: Version{Files: files, Digest: hash, Requires: deps, PackageID: pack.ID, PackageVersion: version, PackageDigest: digest}}
	if err = v.Check(); err != nil {
		return err
	}
	prior, err := s.repo.find(ctx, id, "")
	if err == nil {
		if prior.Slug != slug || prior.PackageID != pack.ID {
			return skills.ErrStale
		}
		v.VersionID = prior.VersionID
		history, e := s.repo.versions(ctx, id)
		if e != nil {
			return e
		}
		for _, old := range history {
			if old.PackageVersion == version && old.PackageDigest != digest {
				return skills.ErrStale
			}
		}
	} else if !errors.Is(err, skills.ErrMissing) {
		return err
	}
	if prior.PackageDigest != digest {
		if err = s.repo.publish(ctx, v, raw); err != nil {
			return err
		}
	}
	v, err = s.repo.find(ctx, id, "")
	if err != nil {
		return err
	}
	v.Slug, v.Name, v.Description, v.Origin, v.Instructions = pack.ID, meta.Name, meta.Description, contract.Builtin, b.Instructions()
	for i, current := range s.builtin {
		if current.SkillID == id {
			s.builtin[i] = v
			return nil
		}
	}
	s.builtin = append(s.builtin, v)
	return nil
}

// Copy 将当前系统快照复制到新个人目录，旧修订和同名冲突均拒绝覆盖。
// 例如 item, err := svc.Copy(ctx, id, versionID, "my-testing")。
func (s *Service) Copy(ctx context.Context, id, version, slug string) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := s.repo.find(ctx, id, "")
	if err != nil || !s.installed(id, v.PackageID) || v.VersionID != version {
		return Item{}, skills.ErrStale
	}
	_, raw, err := s.repo.load(ctx, id, version)
	if err != nil {
		return Item{}, err
	}
	b, err := skills.Restore(raw, v.Digest)
	if err != nil {
		return Item{}, err
	}
	meta, err := s.library.Publish(ctx, b.PersonalCopy(slug), skills.SourceImported)
	if err != nil {
		return Item{}, err
	}
	out, err := s.scan(ctx, slug)
	out.Name, out.Description, out.Origin = meta.Name, meta.Description, contract.Platform
	return out, err
}

// InstallPackage 将系统清单中的逻辑依赖翻译成服务 UUID，不做名称匹配。
func (s *Service) InstallPackage(ctx context.Context, p builtin.Package, digest string) error {
	var d Dependencies
	if p.Requires != "" {
		d = Dependencies{MCP: p.ServerID, Tool: p.Requires}
	}
	return s.Install(ctx, p.SkillID, p.Version, digest, skills.Package{ID: p.ID, Files: p.Files}, d)
}
