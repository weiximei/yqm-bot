package mcpservers

import (
	"context"
	"encoding/json"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"slices"
	"strings"
)

// SavePolicy 只接受当前成功清单中的声明摘要，普通 v1 编辑不能改写这里的授权。
func (s *Service) SavePolicy(ctx context.Context, id string, revision int64, rules policy.Rules) (Server, error) {
	var out Server
	err := s.Gate.Change(id, func() error {
		item, err := s.repo.get(ctx, id)
		if err != nil {
			return err
		}
		if item.Revision != revision {
			return ErrConflict
		}
		for name, r := range rules {
			if item.Transport == Builtin && r.ReadOnly && (item.Check == nil || slices.Contains(item.Check.Approval, name)) {
				return ErrInput
			}
			if item.Check == nil || item.Check.State != Available || r.Digest == "" || item.Check.Digests[name] != r.Digest || len(r.Bots) > 200 || len(r.ExcludedGroups) > 200 {
				return ErrInput
			}
			if len(r.Groups) > 200 || item.Transport != Builtin && len(r.Groups) > 0 {
				return ErrInput
			}
			for n, g := range r.Groups {
				if g == "" || len(g) > 128 || slices.Contains(r.Groups[:n], g) {
					return ErrInput
				}
			}
			for n, g := range r.ExcludedGroups {
				if g == "" || len(g) > 128 || slices.Contains(r.ExcludedGroups[:n], g) {
					return ErrInput
				}
			}
			for n, b := range r.Bots {
				if b == "" || len(b) > 128 || slices.Contains(r.Bots[:n], b) {
					return ErrInput
				}
			}
		}
		item.Rules = rules
		item.Revision++
		raw, err := json.Marshal(struct {
			Config
			Rules policy.Rules `json:"rules,omitempty"`
		}{item.Config, rules})
		if err != nil {
			return err
		}
		item.config = string(raw)
		out, err = s.public(item)
		if err != nil {
			return err
		}
		return s.repo.replace(ctx, item, false)
	})
	return out, err
}

// candidate 仅依赖公开字段，未检查和未知主体均不提供工具。
func candidate(item Server, t contract.Target) policy.Entry {
	e := policy.Entry{Item: policy.Item{Binding: policy.Binding(t), Member: t.Member, Server: item.ID, Revision: item.Revision, Tools: []string{}}, Name: item.Name, Digests: map[string]string{}}
	if item.Transport == Builtin && item.Check != nil {
		e.PackageID, e.PackageVersion, e.PackageDigest = item.Check.PackageID, item.Check.PackageVersion, item.Check.PackageDigest
	}
	switch {
	case !item.Enabled:
		e.Reason = policy.Disabled
	case t.Workspace == policy.Unregistered || t.Connection == "" || slices.Contains(item.Scope.DisabledConnections, t.Connection) || item.Scope.FutureWorkspaces == slices.Contains(item.Scope.WorkspaceIDs, t.Workspace):
		e.Reason = policy.Scope
	case item.Check != nil && item.Check.State == NeedsAuth:
		e.Reason = policy.Auth
	case item.Check == nil || item.Check.State != Available || item.Check.Digests == nil || item.Transport == Stdio && item.Check.Program == "":
		e.Reason = policy.Check
	default:
		for _, k := range item.Check.Tools {
			r := item.Rules[k]
			if item.Transport == Builtin && t.Member != "" && !slices.Contains(r.Groups, t.Owner) {
				continue
			}
			if r.Digest != "" && r.Digest == item.Check.Digests[k] && r.Allows(t) {
				e.Tools = append(e.Tools, k)
				e.Digests[k] = r.Digest
			}
		}
		if len(e.Tools) == 0 {
			e.Reason = policy.Scope
		}
	}
	return e
}

// Catalog 只在业务端已解析身份后查询，不解密。
func (s *Service) Catalog(ctx context.Context, t contract.Target) ([]policy.Entry, error) {
	rows, err := s.repo.list(ctx)
	if err != nil {
		return nil, err
	}
	out := []policy.Entry{}
	for _, r := range rows {
		if r.Transport == Builtin {
			if _, ok := s.providers[r.ID]; !ok {
				continue
			}
		}
		out = append(out, candidate(r.Server, t))
	}
	return out, nil
}

// Preview 由服务器重读所有实际接收者，不接受浏览器声明的连接和目录。
func (s *Service) Preview(ctx context.Context, target contract.Target, members []string) (policy.Preview, error) {
	var out policy.Preview
	out.Entries = []policy.Entry{}
	if s.Target == nil || target.Owner == "" || len(members) > 32 || target.Agent && len(members) > 0 {
		return out, ErrInput
	}
	if len(members) == 0 {
		members = []string{target.Member}
	} else if target.Member != "" || slices.Contains(members, "") {
		return out, ErrInput
	}
	ids := []string{}
	for n, id := range members {
		if slices.Contains(members[:n], id) {
			return out, ErrInput
		}
		t, err := s.Target(ctx, contract.Target{Owner: target.Owner, Conversation: target.Conversation, Agent: target.Agent, Member: id})
		if err != nil {
			return out, ErrInput
		}
		entries, err := s.Catalog(ctx, t)
		if err != nil {
			return out, err
		}
		p := policy.Resolve(t, entries)
		ids = append(ids, p.PreviewID)
		out.Entries = append(out.Entries, entries...)
	}
	out.PreviewID = policy.Digest(ids)
	return out, nil
}

// Select 将继承和用户首词冻结为明确子集；未指定的群成员没有平台工具。
func (s *Service) Select(ctx context.Context, t contract.Target, members []string, text string, in *policy.Selection) (*policy.Selection, error) {
	fields := strings.Fields(text)
	var alias string
	if len(fields) > 0 && strings.HasPrefix(fields[0], "$mcp:") {
		alias = strings.TrimPrefix(fields[0], "$mcp:")
		if alias == "" || len(members) > 1 {
			return nil, ErrInput
		}
	}
	if in != nil && in.Mode == contract.None {
		if len(in.Items) > 0 || alias != "" || in.PreviewID != "" {
			return nil, ErrInput
		}
		return nil, nil
	}
	if in == nil && alias == "" && len(members) > 0 {
		return nil, nil
	}
	if in == nil && alias == "" {
		rows, err := s.repo.list(ctx)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(rows, func(r row) bool { return r.Enabled && len(r.Rules) > 0 }) {
			return nil, nil
		}
	}
	p, err := s.Preview(ctx, t, members)
	if err != nil {
		return nil, err
	}
	out := &policy.Selection{Mode: contract.Explicit, PreviewID: p.PreviewID}
	if in != nil {
		if in.PreviewID != p.PreviewID {
			return nil, ErrConflict
		}
		switch in.Mode {
		case contract.Explicit:
			if len(in.Items) == 0 || len(in.Items) > len(p.Entries) {
				return nil, ErrInput
			}
			for _, item := range in.Items {
				if item.Binding != "" || alias != "" && policy.Alias(item.Server) != alias {
					return nil, ErrInput
				}
				if slices.ContainsFunc(out.Items, func(i policy.Item) bool { return i.Member == item.Member && i.Server == item.Server }) {
					return nil, ErrInput
				}
				n := slices.IndexFunc(p.Entries, func(e policy.Entry) bool { return e.Contains(item) })
				if n < 0 {
					return nil, ErrInput
				}
				item.Binding = p.Entries[n].Binding
				out.Items = append(out.Items, item)
			}
			return out, nil
		case contract.Inherit:
			if len(in.Items) != 0 {
				return nil, ErrInput
			}
		default:
			return nil, ErrInput
		}
	}
	for _, e := range p.Entries {
		if e.Reason == "" && (alias == "" || alias == policy.Alias(e.Server)) {
			out.Items = append(out.Items, e.Item)
		}
	}
	if len(out.Items) == 0 {
		if alias != "" {
			return nil, ErrInput
		}
		return nil, nil
	}
	return out, nil
}

// ValidDependency 只校验声明存在性，发布不能使依赖自动获得使用权限。
func (s *Service) ValidDependency(ctx context.Context, id, tool string) bool {
	r, err := s.repo.get(ctx, id)
	if err != nil {
		return false
	}
	if r.Transport == Builtin {
		if _, ok := s.providers[r.ID]; !ok {
			return false
		}
	}
	return tool == "" || r.Check != nil && r.Check.State == Available && r.Check.Digests[tool] != ""
}
