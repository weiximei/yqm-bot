// Package chatresources 将设置中的资源解析为当前聊天可使用的快照。
package chatresources

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation/visualization"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
)

const (
	// SkillPrefix 区分工作台 Skill 与 CLI 原生引用。
	SkillPrefix = "$platform:"
	// MCPPrefix 区分工作台 MCP 引用与 CLI 原生命令。
	MCPPrefix = "$mcp:"
)

// ErrSelection 表示当前聊天选择的设置资源已不可用。
var ErrSelection = errors.New("聊天资源不可用，请检查设置或重新选择")

// Service 使用同一份设置库为目录和真实发送提供资源。
type Service struct {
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
func (s *Service) AddSuggestions(ctx context.Context, catalog ai.SkillCatalog, connection, workspace string) (ai.SkillCatalog, error) {
	if s == nil {
		return catalog, nil
	}
	items, err := s.skills.List(ctx)
	if err != nil {
		return catalog, err
	}
	for _, item := range items {
		catalog.Skills = append(catalog.Skills, ai.SkillSuggestion{
			Name: item.ID, DisplayName: item.Name, Description: item.Description,
			Insert: SkillPrefix + item.ID, Origin: ai.ChatOriginPlatform,
		})
	}
	servers, err := s.mcp.ChatServers(ctx, connection, workspace)
	if err != nil {
		return catalog, err
	}
	for _, server := range servers {
		catalog.MCP = append(catalog.MCP, ai.ChatMCPSuggestion{
			Name: server.DisplayName, Insert: MCPPrefix + server.Name, Origin: ai.ChatOriginPlatform,
		})
	}
	return catalog, nil
}

// Prepare 应用已启用的 MCP，并从本轮首个词解析用户选中的平台 Skill 或 MCP。
// 只修改本轮传给 CLI 的临时副本，历史保留用户原有草稿。
func (s *Service) Prepare(ctx context.Context, run *ai.NativeRun, messages []ai.Text, connection, workspace string, nativeTools bool) ([]ai.Text, error) {
	if s == nil {
		return messages, nil
	}
	if nativeTools {
		servers, err := s.mcp.ChatServers(ctx, connection, workspace)
		if err != nil {
			return nil, ErrSelection
		}
		run.MCP = servers
		run.Visualizations = s.visualizations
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
	case strings.HasPrefix(name, SkillPrefix):
		id := strings.TrimPrefix(name, SkillPrefix)
		bundle, err := s.skills.ChatSkill(ctx, id)
		if err != nil {
			return nil, ErrSelection
		}
		if nativeTools {
			run.SkillFiles = bundle
		} else if bundle.HasAssets() {
			return nil, ai.ErrChatSkillFiles
		}
		prompt = fmt.Sprintf("请使用我选择的 Skill %q（来源：平台）。\n\n<skill>\n%s\n</skill>\n\n我的任务：\n%s", id, bundle.Instructions(), request)
	case strings.HasPrefix(name, MCPPrefix):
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
