package center

import (
	"context"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"slices"
)

// Key 返回本地预检键，名称和服务身份分开匹配。
func (d Dependencies) Key() string {
	if d.Tool != "" {
		return d.MCP + "\x00" + d.Tool
	}
	return d.MCP
}

// Requirements 从已发布版本提取有界的工具依赖。这里只读声明，执行权限仍由各领域核验。
func (s *Service) Requirements(ctx context.Context, sel *contract.Selection) ([]policy.Requirement, error) {
	if sel == nil {
		return nil, nil
	}
	if len(sel.Items) > 32 {
		return nil, skills.ErrMissing
	}
	var out []policy.Requirement
	for _, ref := range sel.Items {
		if (ref.Origin != contract.Platform && ref.Origin != contract.Builtin) || (ref.Origin == contract.Builtin) != s.installed(ref.SkillID, "") {
			return nil, skills.ErrMissing
		}
		d, err := s.repo.requiredTools(ctx, ref)
		if err != nil {
			return nil, err
		}
		if d.MCP != "" {
			out = append(out, policy.Requirement{Member: ref.MemberID, Server: d.MCP, Tool: d.Tool})
		}
	}
	return out, nil
}

// CheckTools 在受理前联合检查 Skill 版本和本轮工具，不能凭依赖自动授权。
func (s *Service) CheckTools(ctx context.Context, sel *contract.Selection, keys map[string][]string) error {
	reqs, err := s.Requirements(ctx, sel)
	if err != nil {
		return err
	}
	for _, req := range reqs {
		d := Dependencies{MCP: req.Server, Tool: req.Tool}
		if !slices.Contains(keys[req.Member], d.Key()) {
			return skills.ErrMissing
		}
	}
	return nil
}

// DependenciesFor 列出删除或收窄授权将影响的已发布版本。
func (s *Service) DependenciesFor(ctx context.Context, id string) ([]string, error) {
	return s.repo.dependencies(ctx, id, policy.Alias(id))
}
