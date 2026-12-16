package mcpservers

import (
	"context"
	"encoding/json"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/builtin"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"slices"
	"time"
)

// Install 仅在启动期登记内置提供者，声明变更撤销对应授权，不覆盖用户范围。
// 由 builtin.Register(ctx, packs, servers, center) 调用。
func (s *Service) Install(ctx context.Context, p builtin.Package, digest string) error {
	item, err := s.repo.get(ctx, p.ServerID)
	fresh := errors.Is(err, ErrMissing)
	if fresh {
		item = row{Server: Server{ID: p.ServerID, Enabled: true, Revision: 1, Config: Config{Name: p.Name, Transport: Builtin, Scope: Scope{FutureWorkspaces: true, DisabledConnections: []string{}, WorkspaceIDs: []string{}}}}}
	} else if err != nil {
		return err
	} else if item.Transport != Builtin {
		return ErrConflict
	}
	c := Check{State: Available, Time: time.Now().UnixMilli(), PackageID: p.ID, PackageVersion: p.Version, PackageDigest: digest, Digests: map[string]string{}, Descriptions: map[string]string{}}
	for k, t := range p.Tools {
		c.Tools = append(c.Tools, k)
		c.Digests[k] = policy.Digest(t)
		c.Descriptions[k] = t.Declaration.Description
		if !t.ReadOnly {
			c.Approval = append(c.Approval, k)
		}
	}
	slices.Sort(c.Tools)
	slices.Sort(c.Approval)
	for k, r := range item.Rules {
		if c.Digests[k] != r.Digest {
			delete(item.Rules, k)
		}
	}
	if fresh || item.Check == nil || item.Check.PackageDigest != digest {
		if item.Check != nil && (item.Check.PackageID != p.ID || item.Check.PackageVersion == p.Version) {
			return ErrConflict
		}
		item.Name = p.Name
		if err = s.encode(&item, nil); err != nil {
			return err
		}
		if err = s.repo.install(ctx, item, c, fresh); err != nil {
			return err
		}
	}
	s.providers[item.ID] = p
	return nil
}

// Authorized 供确认卡重读原会话与策略，过期选择不得提交写入。
func (s *Service) Authorized(ctx context.Context, scope builtin.Scope) bool {
	_, err := s.verified(ctx, scope.Target, scope.Selection)
	_, installed := s.providers[scope.Selection.Server]
	return installed && err == nil && s.skillAllowed(ctx, scope)
}

// invokeLocal 只传递受控结果，底层路径、凭据和原始异常不进入模型。
func invokeLocal(ctx context.Context, t builtin.Tool, scope builtin.Scope, input json.RawMessage) (*mcp.CallToolResult, error) {
	if len(input) > 600<<10 || scope.CallID == "" {
		return nil, ErrInput
	}
	value, err := t.Handle(ctx, scope, input)
	data, encodeErr := json.Marshal(value)
	if encodeErr != nil || len(data) > 128<<10 {
		return nil, ErrInput
	}
	if err != nil {
		var failure *builtin.Failure
		if !errors.As(err, &failure) {
			failure = &builtin.Failure{Code: http.StatusInternalServerError, Next: "请在工作台核对操作结果"}
		}
		data, encodeErr = json.Marshal(map[string]any{"error": failure})
		if encodeErr != nil {
			return nil, ErrInput
		}
	}
	var result map[string]any
	if json.Unmarshal(data, &result) != nil {
		return nil, ErrInput
	}
	if err == nil {
		raw, e := json.Marshal(t.Declaration.OutputSchema)
		var schema jsonschema.Schema
		if e != nil || json.Unmarshal(raw, &schema) != nil {
			return nil, ErrInput
		}
		resolved, e := schema.Resolve(nil)
		if e != nil || resolved.Validate(result) != nil {
			return nil, ErrInput
		}
	}
	return &mcp.CallToolResult{IsError: err != nil, Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}, StructuredContent: result}, nil
}

// skillAllowed 只在伴随系统技能时要求原选择仍然有效，单独授权工具不依赖技能。
func (s *Service) skillAllowed(ctx context.Context, scope builtin.Scope) bool {
	return scope.Skill.SkillID == "" || s.SkillAvailable != nil && s.SkillAvailable(ctx, scope.Target, scope.Skill)
}

// Withdraw 仅用于启动阶段，组合包未完整装配时不发布其工具，保留授权和历史。
func (s *Service) Withdraw(id string) { delete(s.providers, id) }
