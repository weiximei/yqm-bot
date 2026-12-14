package aiprofile

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/toolrelease"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"github.com/google/uuid"
)

// CatalogEntry 是工具目录的公开投影，命令及参数只留在 Go。
type CatalogEntry struct {
	// ID 是工具目录身份，可与同品牌命名连接同时存在。
	ID ai.CatalogID `json:"id"`
	// Name 是工具的显示名称。
	Name string `json:"name"`
	// Description 是目录的简短说明。
	Description string `json:"description"`
	// Provider 是已有工作台的连接品牌。
	Provider ai.Provider `json:"provider"`
	// Guide 是固定的发行方或 ACP 适配器指南。
	Guide string `json:"guide"`
	// Package 是确认页需显示的指定 npm 软件包，原生工具为空。
	Package string `json:"package"`
	// Installed 表示本机已有程序，不代表账号已登录或已添加。
	Installed bool `json:"installed"`
	// CanAdd 表示 Go 能构造该工具的 ACP 启动配置。
	CanAdd bool `json:"canAdd"`
	// Version 仅在本机包元数据确认时返回。
	Version string `json:"version"`
	// BuiltIn 表示受既有固定品牌设置管理，命名连接时为假。
	BuiltIn bool `json:"builtIn"`
	// ProfileID 是已添加的命名连接身份，空值表示没有关联连接。
	ProfileID string `json:"profileId"`
	// LoginHint 仅在该连接仍匹配已知目录入口时提供终端授权说明。
	LoginHint string `json:"loginHint,omitempty"`
}

// Catalog 组合工具注册表与本机已保存的命名连接。不执行搜索到的程序。
//
//	entries, err := profiles.Catalog(ctx, map[ai.Provider]bool{})
func (s *Service) Catalog(ctx context.Context, configured map[ai.Provider]bool) ([]CatalogEntry, error) {
	settings, err := s.Load(ctx)
	if err != nil {
		return nil, err
	}
	tools := ai.CatalogTools()
	entries := make([]CatalogEntry, 0, len(tools))
	for _, tool := range tools {
		program := s.releases.CatalogProgram(tool)
		entry := CatalogEntry{ID: tool.ID, Name: tool.Name, Description: tool.Description, Provider: tool.Provider,
			Package: toolrelease.CatalogPackageLabel(tool), Guide: tool.Guide, Installed: program.Installed, Version: program.Version}
		entry.BuiltIn = tool.Provider != ai.ProviderExternal && configured[tool.Provider]
		entry.CanAdd = tool.Provider == ai.ProviderExternal && program.Command != ""
		if profile := findCatalogProfile(settings, tool, program); profile != nil {
			entry.ProfileID = profile.ID
			if canCatalogLogin(tool, program, *profile) {
				entry.LoginHint = tool.LoginHint
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// canCatalogLogin 约束目录授权入口，只匹配启用且未改变的 CLI 程序和参数。
func canCatalogLogin(tool ai.CatalogTool, program ai.CatalogProgram, profile Profile) bool {
	return tool.LoginHint != "" && profile.Enabled && profile.Provider == ai.ProviderExternal &&
		profile.Mode == ai.ModeACP && program.Command != "" && profile.Command == program.Command &&
		slices.Equal(profile.Args, program.Args)
}

// catalogProfileID 为每个目录工具提供固定的命名连接身份，重试和并发不会新增副本。
func catalogProfileID(tool ai.CatalogTool) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("urn:yqm-bot:agent-catalog:"+tool.ID)).String()
}

// UsageCatalogID 返回受理时的外部目录工具身份。手工连接和内置品牌留空。
//
//	catalog := aiprofile.UsageCatalogID(provider, connectionID)
func UsageCatalogID(provider ai.Provider, connectionID string) ai.CatalogID {
	if provider != ai.ProviderExternal || connectionID == "" {
		return ""
	}
	for _, tool := range ai.CatalogTools() {
		if tool.Provider == provider && catalogProfileID(tool) == connectionID {
			return tool.ID
		}
	}
	return ""
}

// findCatalogProfile 查找目录添加项，也识别相同启动配置的旧手动连接。
func findCatalogProfile(settings Settings, tool ai.CatalogTool, program ai.CatalogProgram) *Profile {
	id := catalogProfileID(tool)
	for _, existing := range settings.Profiles {
		if existing.ID == id || (tool.Provider == ai.ProviderExternal && program.Command != "" &&
			existing.Provider == tool.Provider && existing.Mode == ai.ModeACP && existing.Command == program.Command &&
			slices.Equal(existing.Args, program.Args)) {
			return &existing
		}
	}
	return nil
}

// AddCatalog 将已发现的 ACP 程序加入共用命名连接。更新只调整目录生成连接的程序入口。
//
//	id, err := profiles.AddCatalog(ctx, tool, false)
func (s *Service) AddCatalog(ctx context.Context, tool ai.CatalogTool, update bool) (string, error) {
	program := s.releases.CatalogProgram(tool)
	if tool.Provider != ai.ProviderExternal || program.Command == "" {
		return "", bad("未找到可用的 CLI 适配器，请按工具指南完成本机配置")
	}
	id := catalogProfileID(tool)
	for range 3 {
		settings, err := s.Load(ctx)
		if err != nil {
			return "", err
		}
		if existing := findCatalogProfile(settings, tool, program); existing != nil {
			if !update || existing.ID != id {
				return existing.ID, nil
			}
			for i := range settings.Profiles {
				if settings.Profiles[i].ID == id {
					settings.Profiles[i].Command, settings.Profiles[i].Args = program.Command, program.Args
				}
			}
		} else {
			settings.Profiles = append(settings.Profiles, Profile{ID: id, Name: catalogProfileName(settings, tool.Name),
				Provider: tool.Provider, Mode: ai.ModeACP, Command: program.Command, Args: program.Args, Enabled: true})
		}
		_, err = s.Save(ctx, settings)
		if !errors.Is(err, conversation.ErrSettingsConflict) {
			return id, err
		}
	}
	return "", conversation.ErrSettingsConflict
}

// CatalogDraft 构造一份可编辑的目录连接。外部 CLI 优先使用已发现的本机入口；
// 没有可用入口时保留参数模板，由用户选择程序。此方法不写入数据。
//
//	draft := profiles.CatalogDraft(tool)
func (s *Service) CatalogDraft(tool ai.CatalogTool) Profile {
	name := tool.Name
	if tool.Provider == ai.ProviderClaude {
		name = "Claude"
	}
	draft := Profile{Name: name, Provider: tool.Provider, Mode: ai.ModeACP, Enabled: true}
	if tool.Provider == ai.ProviderExternal {
		draft.Args = tool.Args
		if s.releases != nil {
			program := s.releases.CatalogProgram(tool)
			if program.Command != "" {
				draft.Command, draft.Args = program.Command, program.Args
			}
		}
	}
	return draft
}

// reservedProfileNames 返回品牌行和目录工具使用的名称，以及 Claude 的默认命名前缀。
func reservedProfileNames() []string {
	names := []string{"Claude", "Google Antigravity", "外部 Agent"}
	for _, tool := range ai.CatalogTools() {
		names = append(names, tool.Name)
	}
	return names
}

// catalogProfileName 为新连接选择最小可用编号，留出品牌原名。
func catalogProfileName(settings Settings, name string) string {
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s %d", name, i)
		if !slices.ContainsFunc(settings.Profiles, func(p Profile) bool {
			return strings.EqualFold(strings.TrimSpace(p.Name), candidate)
		}) {
			return candidate
		}
	}
}
