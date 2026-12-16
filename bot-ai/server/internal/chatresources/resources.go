// Package chatresources 将设置中的资源解析为当前聊天可使用的快照。
package chatresources

import (
	"context"
	"errors"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/gateway"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation/visualization"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/center"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
)

const (
	// SkillPrefix 区分工作台 Skill 与 CLI 原生引用。
	SkillPrefix = contract.Prefix
	// MCPPrefix 区分工作台 MCP 引用与 CLI 原生命令。
	MCPPrefix = "$mcp:"
)

// ErrSelection 表示当前聊天选择的设置资源已不可用。
var ErrSelection = errors.New("聊天资源不可用，请检查设置或重新选择")

// Service 使用同一份设置库为目录和真实发送提供资源。
type Service struct {
	// Memory 只为明确授权的文字会话提供记忆。
	Memory *memory.Service
	// Center 共享本机平台包快照和交付登记。
	Center *center.Service
	// mcp 按已保存的设置范围解析服务器。
	mcp *mcpservers.Service
	// skills 管理本机个人 Skill 文件库。
	skills *skills.Library
	// visualizations 保存前台原生回复可恢复的 HTML 快照。
	visualizations *visualization.Store
}

// New 将既有设置服务和产物归档绑定到聊天，避免建立副本或重复持有凭据。
//
//	resources := chatresources.New(mcpService, library, visualization.New(dataDir))
func New(mcp *mcpservers.Service, library *skills.Library, visualizations *visualization.Store) *Service {
	return &Service{mcp: mcp, skills: library, visualizations: visualizations}
}

// AddSuggestions 将当前范围内的设置资源加入公开目录，浏览器只收到名称和引用。
func (s *Service) AddSuggestions(ctx context.Context, catalog ai.SkillCatalog, target contract.Target) (ai.SkillCatalog, error) {
	if s == nil {
		return catalog, nil
	}
	if s.Center != nil {
		view, err := s.Center.ForScope(ctx, target)
		if err != nil {
			return catalog, err
		}
		for _, item := range view.Items {
			if item.Reason != "" {
				continue
			}
			catalog.Skills = append(catalog.Skills, ai.SkillSuggestion{Name: item.Slug, DisplayName: item.Name, Description: item.Description, Insert: "$" + string(item.Origin) + ":" + item.Slug, Origin: ai.ChatResourceOrigin(item.Origin)})
		}
	} else {
		items, err := s.skills.List(ctx)
		if err != nil {
			return catalog, err
		}
		for _, item := range items {
			catalog.Skills = append(catalog.Skills, ai.SkillSuggestion{Name: item.ID, DisplayName: item.Name, Description: item.Description, Insert: SkillPrefix + item.ID, Origin: ai.ChatOriginPlatform})
		}
	}
	servers, err := s.mcp.Catalog(ctx, target)
	if err != nil {
		return catalog, err
	}
	for _, server := range servers {
		if server.Reason != "" {
			continue
		}
		catalog.MCP = append(catalog.MCP, ai.ChatMCPSuggestion{
			Name: server.Name, Insert: MCPPrefix + policy.Alias(server.Server), Origin: ai.ChatOriginPlatform,
		})
	}
	return catalog, nil
}

// Prepare 应用已启用的 MCP，平台技能只使用业务入口核验的引用。
// 只修改本轮传给 CLI 的临时副本，历史保留用户原有草稿。
func (s *Service) Prepare(ctx context.Context, run *ai.NativeRun, messages []ai.Text, scope Scope, nativeTools bool, attempt *center.Attempt, dispatched bool) ([]ai.Text, error) {
	if s == nil {
		return messages, nil
	}
	if !nativeTools && scope.Enabled() {
		return nil, ErrSelection
	}
	if nativeTools {
		var ref contract.Ref
		if attempt != nil && attempt.Ref.Origin == contract.Builtin {
			ref = attempt.Ref
		}
		servers, err := s.mcp.PrepareWithSkill(ctx, scope.Target, scope.Turn, scope.Selection, ref)
		if err != nil {
			return nil, ErrSelection
		}
		run.MCP = servers
		if len(servers) > 0 {
			run.Resume = ""
			run.Scope = ai.NativeScope(run.Scope, scope.Turn, "managed")
			run.ReplayContext = true
		}
		if !scope.Enabled() || (!dispatched && scope.Target.Member == "") {
			run.Visualizations = s.visualizations
		}
	}
	if len(messages) == 0 || messages[len(messages)-1].Role != ai.RoleUser {
		return messages, nil
	}
	current := messages[len(messages)-1].Body
	fields := strings.Fields(current)
	if len(fields) == 0 {
		return messages, nil
	}
	name := fields[0]
	request := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(current), name))
	var prompt string
	switch {
	case attempt != nil:
		servers := Keys(scope.Selection)[scope.Target.Member]
		id, bundle, err := s.Center.Prepare(ctx, attempt, nativeTools, servers)
		if err != nil {
			return nil, ErrSelection
		}
		if nativeTools {
			run.SkillFiles = bundle
		}
		if name != SkillPrefix+id && name != "$"+id {
			request = current
		}
		prompt = fmt.Sprintf("请使用我选择的 Skill %q（来源：%s）。\n\n<skill>\n%s\n</skill>\n\n我的任务：\n%s", id, attempt.Ref.Origin, bundle.Instructions(), request)
	case dispatched:
		return messages, nil
	case scope.Shortcut && strings.HasPrefix(name, MCPPrefix):
		name = strings.TrimPrefix(name, MCPPrefix)
		index := slices.IndexFunc(run.MCP, func(item ai.ChatMCP) bool { return item.Name == name })
		if index < 0 {
			return nil, ErrSelection
		}
		run.RequiredMCP = name
		prompt = fmt.Sprintf("请使用我选择的 MCP %q（来源：平台，服务器标识：%s）。\n\n我的任务：\n%s", run.MCP[index].DisplayName, name, request)
	default:
		return messages, nil
	}
	next := slices.Clone(messages)
	next[len(next)-1].Body = prompt
	return next, nil
}

// Scope 是受理后交给执行者的不可扩张范围。
type Scope struct {
	// Next 是同轮后续接收人，仅用于明确分享窗口的去向。
	Next []string
	// Shared 在用户批准且正文交付成功时标记，经业务域结算后才允许下游读取。
	Shared func()
	// Dispatched 仅由内部任务派发设置，决定需要确认的分享范围。
	Dispatched bool
	// Selection 已按成员冻结的工具集合。
	Selection *policy.Selection
	// Target 实际回复身份与连接。
	Target contract.Target
	// Turn 指向原始轮次。
	Turn string
	// Shortcut 仅标记原始用户首词，派发和附件不解析。
	Shortcut bool
}

// Enabled 仅对被选中的成员生效。
func (v Scope) Enabled() bool {
	return v.Selection != nil && slices.ContainsFunc(v.Selection.Items, func(i policy.Item) bool { return i.Member == v.Target.Member })
}

// Keys 给依赖检查提供 UUID 和兼容的旧平台引用。
func Keys(sel *policy.Selection) map[string][]string {
	keys := map[string][]string{}
	if sel != nil {
		for _, i := range sel.Items {
			keys[i.Member] = append(keys[i.Member], i.Server, policy.Alias(i.Server))
			for _, k := range i.Tools {
				keys[i.Member] = append(keys[i.Member], i.Server+"\x00"+k)
			}
		}
	}
	return keys
}

// Select 在用户输入边界冻结工具清单，并检查每位成员的 Skill 必需项。
func (s *Service) Select(ctx context.Context, t contract.Target, members []string, text string, sel *policy.Selection, skill *contract.Selection) (*policy.Selection, error) {
	if s == nil || s.mcp == nil {
		if sel != nil || strings.HasPrefix(strings.TrimSpace(text), MCPPrefix) {
			return nil, ErrSelection
		}
		return nil, nil
	}
	out, err := s.mcp.Select(ctx, t, members, text, sel)
	if err != nil {
		return nil, err
	}
	if skill != nil && s.Center != nil {
		err = s.Center.CheckTools(ctx, skill, Keys(out))
	}
	return out, err
}

// Stream 在原生执行返回时立即撤销许可。托管的跨主体输出先进入私有缓冲，
// 仅用户确认的正文可交给业务域写入历史、执行轨迹或事件。
func (s *Service) Stream(ctx context.Context, model ai.NativeModel, messages []ai.Text, run ai.NativeRun, scope Scope, isolate bool, receive func(string) error, release context.CancelFunc) (string, error) {
	if !isolate {
		id, err := model.StreamNative(ctx, messages, run, receive)
		release()
		if scope.Enabled() {
			id = ""
			if err == nil && scope.Shortcut && !hasResult(run.MCP) {
				err = receive("\n\n未取得数据：所选工具没有成功回执，请核对 MCP 使用记录。")
			}
		}
		return id, err
	}
	var private strings.Builder
	_, err := model.StreamNative(ctx, messages, run, func(text string) error {
		if private.Len()+len(text) > 256<<10 {
			return ai.ErrUpstream
		}
		private.WriteString(text)
		return nil
	})
	release()
	if err != nil {
		return "", err
	}
	audience := "目标会话和主 Bot 任务总结"
	if scope.Target.Member != "" {
		audience = "群公共历史（全体成员）"
		if len(scope.Next) > 0 {
			audience += "，并传给本轮后续成员 " + strings.Join(scope.Next, "、")
		}
		if scope.Dispatched {
			audience += "和主 Bot 任务总结"
		}
	}
	if !hasResult(run.MCP) {
		return "", receive("未取得数据：没有成功的 MCP 调用回执。")
	}
	approved, err := s.mcp.Gate.Ask(ctx, gateway.Question{Record: gateway.Record{Target: scope.Target, Turn: scope.Turn}, Share: true, Relay: len(scope.Next) > 0, Audience: audience, Text: private.String()})
	if err != nil || strings.TrimSpace(approved) == "" {
		return "", ErrSelection
	}
	if err := receive(approved); err != nil {
		return "", err
	}
	if scope.Shared != nil {
		scope.Shared()
	}
	return "", nil
}

// hasResult 只认可代理确认并持久化的上游成功。
func hasResult(servers []ai.ChatMCP) bool {
	return slices.ContainsFunc(servers, func(s ai.ChatMCP) bool { return s.Succeeded != nil && s.Succeeded() })
}
