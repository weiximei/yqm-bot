package center

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
)

// Mode 是持久化的规则，禁止优先于所有正向选择。
type Mode string

const (
	// Available 可手动选择。
	Available Mode = "available"
	// Recommend 只提示，不自动执行。
	Recommend Mode = "recommend"
	// Default 为可移除的预选项。
	Default Mode = "default"
	// Deny 禁止手动及自动选择。
	Deny Mode = "deny"
)

// Rule 指向固定身份，禁止通过目录名重定向。
type Rule struct {
	// SkillID 是稳定身份。
	SkillID string `json:"skillId"`
	// Mode 决定可选、推荐、默认或禁止。
	Mode Mode `json:"mode"`
	// VersionID 为空时跟随发布，非空固定版本。
	VersionID string `json:"versionId,omitempty"`
}

// Policy 以业务域核验后的范围键为单位替换。
type Policy struct {
	// Scope 取自目标返回的有效范围。
	Scope string `json:"scope"`
	// Revision 首次保存为空。
	Revision string `json:"revision"`
	// Rules 同一身份最多一条。
	Rules []Rule `json:"rules"`
}

// scopes 从低到高返回适用范围。群成员不继承私聊规则。
func scopes(t contract.Target) []string {
	keys := []string{"user"}
	if t.Workspace != "" {
		keys = append(keys, "workspace:"+t.Workspace)
	}
	if t.Member != "" {
		keys = append(keys, "group:"+t.Owner, "group:"+t.Owner+":"+t.Member)
	} else if !t.Agent {
		keys = append(keys, "bot:"+t.Owner)
	}
	if t.Conversation != "" {
		keys = append(keys, "conversation:"+t.Owner+":"+t.Conversation)
	}
	return keys
}

// Bindings 为本机设置管理提供作用域与影响范围。
func (s *Service) Bindings(ctx context.Context) ([]Policy, error) { return s.repo.bindings(ctx) }

// Bind 按真实目标重新计算可配置范围并整组校验。
func (s *Service) Bind(ctx context.Context, t contract.Target, p Policy) error {
	if p.Scope != "user" {
		actual, err := s.ResolveTarget(ctx, t)
		if err != nil || !slices.Contains(scopes(actual), p.Scope) {
			return skills.ErrInput
		}
	}
	seen := map[string]bool{}
	for _, r := range p.Rules {
		if seen[r.SkillID] || r.SkillID == "" {
			return skills.ErrInput
		}
		seen[r.SkillID] = true
		switch r.Mode {
		case Available, Recommend, Default, Deny:
		default:
			return skills.ErrInput
		}
		if _, err := s.repo.find(ctx, r.SkillID, ""); err != nil {
			return err
		}
		if r.VersionID != "" {
			if _, _, err := s.repo.load(ctx, r.SkillID, r.VersionID); err != nil {
				return err
			}
		}
	}
	return s.repo.save(ctx, p)
}

// Choice 是配置规则与当前可用性合并后的菜单条目。
type Choice struct {
	// PackageID 为系统包稳定名，个人来源不提供。
	PackageID string `json:"packageId,omitempty"`
	// PackageVersion 为内置版本展示值。
	PackageVersion string `json:"packageVersion,omitempty"`
	// PackageDigest 绑定本轮真实系统资源。
	PackageDigest string `json:"packageDigest,omitempty"`
	contract.Ref
	// Slug 供旧快捷词精确匹配。
	Slug string `json:"slug"`
	// Name 为主说明标题。
	Name string `json:"name"`
	// Description 为公开摘要，不含附带文件。
	Description string `json:"description"`
	// Mode 为本轮有效规则。
	Mode Mode `json:"mode"`
	// Scope 说明匹配来源。
	Scope string `json:"scope"`
	// Reason 非空时禁止执行。
	Reason string `json:"reason"`
	// Requires 展示资源要求，不能自动赋权。
	Requires Dependencies `json:"requires"`
}

// Catalog 只包含可公开的引用和预览，不返回文件正文。
type Catalog struct {
	// Items 是平台目录。
	Items []Choice `json:"items"`
	// Scopes 可在设置里使用的真实作用域。
	Scopes []string `json:"scopes"`
	// Preview 随目标、规则及可选版本变化失效。
	Preview string `json:"previewId"`
	// Defaults 同级多个时必须明确选择。
	Defaults []contract.Ref `json:"defaults"`
	// Target 是核验后的执行位置。
	Target contract.Target `json:"target"`
}

// effective 在同一处计算展示、受理和执行时的策略。
func effective(id string, keys []string, policies []Policy) (Rule, int) {
	rule := Rule{SkillID: id, Mode: Available}
	rank := 0
	for i, key := range keys {
		for _, p := range policies {
			if p.Scope == key {
				for _, r := range p.Rules {
					if r.SkillID == id {
						if r.Mode == Deny {
							return r, i
						}
						rule, rank = r, i
					}
				}
			}
		}
	}
	return rule, rank
}

// CatalogFor 使用真实目标计算预选，同级冲突不猜测。
func (s *Service) CatalogFor(ctx context.Context, t contract.Target) (Catalog, error) {
	actual, err := s.ResolveTarget(ctx, t)
	if err != nil {
		return Catalog{}, skills.ErrMissing
	}
	return s.ForScope(ctx, actual)
}

// ForScope 对已核验身份构造可重复比较的预览。
func (s *Service) ForScope(ctx context.Context, t contract.Target) (Catalog, error) {
	list, err := s.List(ctx)
	if err != nil {
		return Catalog{}, err
	}
	policies, err := s.repo.bindings(ctx)
	if err != nil {
		return Catalog{}, err
	}
	c := Catalog{Target: t, Scopes: scopes(t), Items: []Choice{}, Defaults: []contract.Ref{}}
	corrected, err := s.repo.corrected(ctx)
	if err != nil {
		return Catalog{}, err
	}
	highest := -1
	for _, v := range list {
		if v.Invalid {
			continue
		}
		rule, rank := effective(v.SkillID, c.Scopes, policies)
		x := Choice{Ref: contract.Ref{Origin: v.Origin, SkillID: v.SkillID, VersionID: v.VersionID, MemberID: t.Member}, Slug: v.Slug, Name: v.Name, Description: v.Description, Mode: rule.Mode, Scope: c.Scopes[rank]}
		if rule.VersionID != "" {
			old, _, err := s.repo.load(ctx, v.SkillID, rule.VersionID)
			if err != nil {
				return Catalog{}, err
			}
			v.Version = old
			x.VersionID = old.VersionID
		}
		x.PackageID, x.PackageVersion, x.PackageDigest = v.PackageID, v.PackageVersion, v.PackageDigest
		x.Requires = v.Requires
		switch {
		case v.PackageID != "" && !s.installed(v.SkillID, v.PackageID):
			x.Reason = "系统包不可用"
		case !v.Enabled || rule.Mode == Deny:
			x.Reason = "当前范围已停用"
		case v.Check() != nil:
			x.Reason = "缺少运行时或模板"
		case v.Requires.MCP != "" && (s.HasMCP == nil || !s.HasMCP(ctx, t, v.Requires.Key())):
			x.Reason = "目标连接缺少所需 MCP"
		case v.Pending != nil && rule.VersionID == "":
			x.Reason = "工作副本待确认"
		}
		if corrected[x.VersionID] && (x.Mode == Default || x.Mode == Recommend) {
			x.Mode = Available
		}
		if x.Mode == Default && x.Reason == "" && rank >= highest {
			if rank > highest {
				c.Defaults = nil
				highest = rank
			}
			c.Defaults = append(c.Defaults, x.Ref)
		}
		c.Items = append(c.Items, x)
	}
	c.Preview = fmt.Sprintf("%x", sha256.Sum256([]byte(encode(c))))
	return c, nil
}

// AvailableFor 重验冻结的技能版本和当前范围，拒绝已禁用、改绑或依赖失效的请求。
func (s *Service) AvailableFor(ctx context.Context, t contract.Target, ref contract.Ref) bool {
	// 执行期只读取原系统引用，避免在每次调用或确认时遍历并导入个人目录。
	if ref.Origin != contract.Builtin || ref.MemberID != t.Member || !s.installed(ref.SkillID, "") {
		return false
	}
	item, err := s.repo.find(ctx, ref.SkillID, "")
	if err != nil || !item.Enabled {
		return false
	}
	rules, err := s.repo.bindings(ctx)
	if err != nil {
		return false
	}
	rule, _ := effective(ref.SkillID, scopes(t), rules)
	if rule.Mode == Deny {
		return false
	}
	v := item.Version
	if rule.VersionID != "" && rule.VersionID != v.VersionID {
		v, _, err = s.repo.load(ctx, ref.SkillID, rule.VersionID)
		if err != nil {
			return false
		}
	}
	return v.VersionID == ref.VersionID && v.PackageID == item.PackageID && v.Check() == nil &&
		(v.Requires.MCP == "" || s.HasMCP != nil && s.HasMCP(ctx, t, v.Requires.Key()))
}

// FreezeShortcut 为尚未选择助手的主对话锁定唯一有效的已发布版本。
// 此时没有接收者权限，派发前仍须用原文、选定目标和返回值调用 Resolve。
//
//	selection, err := service.FreezeShortcut(ctx, "weekly")
func (s *Service) FreezeShortcut(ctx context.Context, alias string) (*contract.Selection, error) {
	items, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	var selected *contract.Selection
	for _, item := range items {
		if qualified(item.Origin, item.Slug) != alias {
			continue
		}
		if selected != nil || !item.Enabled || item.Invalid || item.Pending != nil || item.VersionID == "" {
			return nil, skills.ErrStale
		}
		ref := contract.Ref{Origin: item.Origin, SkillID: item.SkillID, VersionID: item.VersionID}
		selected = &contract.Selection{Mode: contract.Explicit, Items: []contract.Ref{ref}}
	}
	if selected == nil {
		return nil, skills.ErrStale
	}
	return selected, nil
}

// Resolve 只在用户输入边界识别快捷词。清空、继承和显式引用严格互斥。
func (s *Service) Resolve(ctx context.Context, t contract.Target, text string, in *contract.Selection) (*contract.Selection, error) {
	if in != nil && (len(in.Targets) != 0 || len(in.MemberPreviews) > 0) {
		return nil, skills.ErrInput
	}
	alias, _ := contract.Shortcut(text)
	if alias == "" && contract.Qualified(strings.TrimSpace(text)) {
		return nil, skills.ErrInput
	}
	if in == nil && alias == "" {
		return nil, nil
	}
	if in != nil && in.Mode == contract.None {
		if len(in.Items) > 0 || alias != "" {
			return nil, skills.ErrInput
		}
		return nil, nil
	}
	// 原生首词需要原样送达。明确选择与另一条指令并存时要求用户先去掉冲突。
	if raw := strings.TrimSpace(text); alias == "" && in != nil && raw != "" && !strings.HasPrefix(raw, "$mcp:") && strings.ContainsRune("$/@", rune(raw[0])) {
		if in.Mode == contract.Inherit && len(in.Items) == 0 {
			return nil, nil
		}
		return nil, skills.ErrInput
	}
	c, err := s.CatalogFor(ctx, t)
	if err != nil {
		return nil, err
	}
	var want contract.Ref
	if in != nil {
		if in.Preview != "" && in.Preview != c.Preview {
			return nil, skills.ErrStale
		}
		switch in.Mode {
		case contract.Explicit:
			if len(in.Items) != 1 {
				return nil, skills.ErrInput
			}
			want = in.Items[0]
		case contract.Inherit:
			if in.Preview == "" || len(in.Items) > 0 || alias == "" && len(c.Defaults) > 1 {
				return nil, skills.ErrStale
			}
			if len(c.Defaults) == 0 && alias == "" {
				return nil, nil
			}
			if len(c.Defaults) == 1 && alias == "" {
				want = c.Defaults[0]
			}
		default:
			return nil, skills.ErrInput
		}
	}
	for _, x := range c.Items {
		if alias != "" && alias != qualified(x.Origin, x.Slug) {
			continue
		}
		if (in != nil && in.Mode == contract.Explicit || want.SkillID != "") && x.Ref != want {
			continue
		}
		if x.Reason != "" {
			return nil, skills.ErrInput
		}
		return &contract.Selection{Mode: contract.Explicit, Items: []contract.Ref{x.Ref}, Targets: []contract.Target{c.Target}}, nil
	}
	return nil, skills.ErrStale
}

// ResolveGroup 先逐项验证固定受众，再返回整批分配。没有选中的成员绝不自动继承其他人的默认项。
func (s *Service) ResolveGroup(ctx context.Context, t contract.Target, members []string, text string, in *contract.Selection) (*contract.Selection, error) {
	if in == nil || len(in.Items) == 0 {
		if len(members) != 1 {
			return nil, skills.ErrInput
		}
		t.Member = members[0]
		return s.Resolve(ctx, t, text, in)
	}
	if len(in.Targets) > 0 || len(in.Items) > len(members) || in.Mode != contract.Explicit {
		return nil, skills.ErrInput
	}
	result := &contract.Selection{Mode: contract.Explicit}
	seen := map[string]bool{}
	for _, ref := range in.Items {
		if !slices.Contains(members, ref.MemberID) || seen[ref.MemberID] {
			return nil, skills.ErrInput
		}
		seen[ref.MemberID] = true
		t.Member = ref.MemberID
		preview := in.Preview
		if len(in.Items) > 1 || len(in.MemberPreviews) > 0 {
			preview = in.MemberPreviews[t.Member]
			if preview == "" {
				return nil, skills.ErrStale
			}
		}
		single, err := s.Resolve(ctx, t, text, &contract.Selection{Mode: contract.Explicit, Preview: preview, Items: []contract.Ref{ref}})
		if err != nil {
			return nil, err
		}
		result.Items = append(result.Items, single.Items...)
		result.Targets = append(result.Targets, single.Targets...)
	}
	return result, nil
}
