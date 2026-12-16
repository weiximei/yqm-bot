package mcpservers

import (
	"context"
	"encoding/json"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/builtin"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/gateway"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sync/atomic"
	"time"
)

// verified 再次从业务服务取得真实范围，禁止排队、改派或审批期间更换身份。
func (s *Service) verified(ctx context.Context, t contract.Target, i policy.Item) (row, error) {
	if s.Target == nil || i.Binding != policy.Binding(t) {
		return row{}, ErrConflict
	}
	current, err := s.Target(ctx, contract.Target{Agent: t.Agent, Owner: t.Owner, Conversation: t.Conversation, Member: t.Member})
	if err != nil || current != t {
		return row{}, ErrConflict
	}
	r, err := s.repo.get(ctx, i.Server)
	if err != nil || !candidate(r.Server, t).Contains(i) {
		return row{}, ErrConflict
	}
	if r.Transport == Stdio {
		path, e := resolveProgram(r.Command)
		if e != nil || path != r.Check.Program {
			return row{}, ErrConflict
		}
		r.Command = path
	}
	return r, nil
}

// live 在独立连接重读声明，不让检查会话跨调用复用，也不从错误消息泄露认证信息。
func (s *Service) live(ctx context.Context, r row, i policy.Item, use func(*mcp.ClientSession, []*mcp.Tool) error) error {
	if r.Transport == Builtin {
		p, ok := s.providers[r.ID]
		if !ok || r.Check == nil || policy.Digest(p) != r.Check.PackageDigest {
			return ErrConflict
		}
		var list []*mcp.Tool
		for _, k := range i.Tools {
			tool, ok := p.Tools[k]
			if !ok || policy.Digest(tool) != r.Rules[k].Digest {
				return ErrConflict
			}
			list = append(list, tool.Declaration)
		}
		return use(nil, list)
	}
	secrets, err := s.open(r)
	if err != nil {
		return err
	}
	return connect(ctx, r.Config, secrets, new(atomic.Bool), func(session *mcp.ClientSession) error {
		var c Check
		tools, err := declarations(ctx, session, &c)
		if err != nil {
			return err
		}
		list := []*mcp.Tool{}
		for _, k := range i.Tools {
			if tools[k] == nil || c.Digests[k] != r.Rules[k].Digest {
				return ErrConflict
			}
			list = append(list, tools[k])
		}
		return use(session, list)
	})
}

// handler 只向重新核验过的目标转发一次，登记失败不产生上游工具调用。
func (s *Service) handler(t contract.Target, i policy.Item, turn string, ref contract.Ref) gateway.Handle {
	return func(ctx context.Context, name string, args map[string]any, commit func() error) (any, bool, error) {
		r, err := s.verified(ctx, t, i)
		if err != nil {
			return nil, false, err
		}
		var result *mcp.CallToolResult
		err = s.live(ctx, r, i, func(session *mcp.ClientSession, tools []*mcp.Tool) error {
			for _, tool := range tools {
				if tool.Name != name {
					continue
				}
				raw, e := json.Marshal(tool.InputSchema)
				var schema jsonschema.Schema
				if e != nil || json.Unmarshal(raw, &schema) != nil {
					return ErrInput
				}
				resolved, e := schema.Resolve(nil)
				if e != nil || resolved.Validate(args) != nil {
					return ErrInput
				}
				if _, e = s.verified(ctx, t, i); e != nil {
					return e
				}
				scope := builtin.Scope{Target: t, Selection: i, Turn: turn, Skill: ref}
				if r.Transport == Builtin && !s.skillAllowed(ctx, scope) {
					return ErrConflict
				}
				if e = commit(); e != nil {
					return e
				}
				if r.Transport == Builtin {
					input, err := json.Marshal(args)
					if err != nil {
						return ErrInput
					}
					scope.CallID = gateway.CallID(ctx)
					result, e = invokeLocal(ctx, s.providers[r.ID].Tools[name], scope, input)
					return e
				}
				result, e = session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
				return e
			}
			return ErrInput
		})
		return result, result != nil && result.IsError, err
	}
}

// Prepare 创建本轮专用代理。调用方必须在轮次结束时取消 ctx。
// 例如 servers, err := service.Prepare(ctx, target, turnID, selection)。
func (s *Service) Prepare(ctx context.Context, t contract.Target, turn string, sel *policy.Selection) ([]ai.ChatMCP, error) {
	return s.PrepareWithSkill(ctx, t, turn, sel, contract.Ref{})
}

// PrepareWithSkill 把已选系统技能与代理绑定，使审批和提案确认可再次检查停用状态。
// 调用方须在轮次结束后取消 ctx，普通独立工具传空引用。
func (s *Service) PrepareWithSkill(ctx context.Context, t contract.Target, turn string, sel *policy.Selection, ref contract.Ref) ([]ai.ChatMCP, error) {
	if sel == nil {
		return nil, nil
	}
	attempt := gateway.NewAttempt()
	var out []ai.ChatMCP
	for _, i := range sel.Items {
		if i.Member != t.Member {
			continue
		}
		r, err := s.verified(ctx, t, i)
		if err != nil {
			return nil, err
		}
		check, stop := context.WithTimeout(ctx, 12*time.Second)
		var list []*mcp.Tool
		err = s.live(check, r, i, func(_ *mcp.ClientSession, tools []*mcp.Tool) error { list = tools; return nil })
		stop()
		if err != nil {
			return nil, err
		}
		server, err := s.Gate.Open(ctx, attempt, gateway.Record{Item: i, Target: t, Turn: turn, Name: r.Name}, list, r.Rules, s.handler(t, i, turn, ref))
		if err != nil {
			return nil, err
		}
		if _, err = s.verified(ctx, t, i); err != nil {
			return nil, err
		}
		out = append(out, server)
	}
	return out, nil
}
