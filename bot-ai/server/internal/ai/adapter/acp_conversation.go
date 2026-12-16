package adapter

import (
	"context"
	"fmt"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/gateway"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"github.com/coder/acp-go-sdk"
)

// WithACPStateDirectory 将 ACP 的隔离目录绑定到本机数据根。其他策略与空连接原样返回。
// 对话服务通过 NativeRun.Scope 隔离目录，单轮临时调用在完成时删除目录。
//
//	model := adapter.WithACPStateDirectory(adapter.CodexACPFromEnvironment(), dataDir)
func WithACPStateDirectory(model ai.Model, dataDir string) ai.Model {
	if local, ok := model.(*acpModel); ok && dataDir != "" && local != nil {
		next := *local
		next.nativeRoot = filepath.Join(dataDir, "data", "native-sessions", "acp")
		return &next
	}
	return model
}

// acpConversationSetup 保存服务确认的聊天身份以及独立的 Bot 指令。
type acpConversationSetup struct {
	// persistent 表示允许使用同一工作台会话下的 CLI 历史。
	persistent bool
	// resume 是同一工作区及连接配置下上一条成功回复确认的身份。
	resume acp.SessionId
	// instructions 是服务端提供的 Bot 指令，普通 Agent 对话留空。
	instructions string
	// mcp 是本轮按设置范围确认的服务器。
	mcp []ai.ChatMCP
	// requiredMCP 是用户明确选中的平台服务器，缺省时不强制指定传输。
	requiredMCP string
	// skillDirectory 是用户选择的平台 Skill 目录。
	skillDirectory string
	// skillFiles 是用户明确选择的平台文件快照。
	skillFiles ai.ChatSkillFiles
	// visualizationDirectory 是本轮可视化 HTML 可写目录，也是客户端支持渲染的声明。
	visualizationDirectory string
}

// conversationSetup 只为前台的单人原生聊天启用持久会话。重放群聊上下文时建立独立会话。
func (m *acpModel) conversationSetup(messages []ai.Text, run ai.NativeRun) acpConversationSetup {
	setup := acpConversationSetup{
		persistent: m.agentTools && run.Control != nil && run.Scope != "" && !run.ReplayContext,
		mcp:        run.MCP, requiredMCP: run.RequiredMCP, skillFiles: run.SkillFiles,
	}
	if m.agentTools && run.Control != nil && len(messages) > 0 && messages[0].Role == ai.RoleSystem {
		setup.instructions = messages[0].Body
	}
	if setup.persistent && ai.ValidNativeID(run.Resume) {
		setup.resume = acp.SessionId(run.Resume)
	}
	return setup
}

// supportsConversationResume 判断适配器是否允许客户端恢复之前确认的 ACP 会话。
func supportsConversationResume(capabilities acp.AgentCapabilities) bool {
	return capabilities.LoadSession || capabilities.SessionCapabilities.Resume != nil
}

// conversationMCP 按适配器声明选择回环 HTTP 或同程序 stdio 桥。受管配置只传短期许可。
func conversationMCP(setup acpConversationSetup, capabilities acp.McpCapabilities) ([]acp.McpServer, error) {
	servers := make([]acp.McpServer, 0, len(setup.mcp))
	for _, server := range setup.mcp {
		keys := slices.Sorted(maps.Keys(server.Credentials))
		if server.URL == "" {
			env := make([]acp.EnvVariable, 0, len(keys))
			for _, name := range keys {
				env = append(env, acp.EnvVariable{Name: name, Value: server.Credentials[name]})
			}
			servers = append(servers, acp.McpServer{Stdio: &acp.McpServerStdio{Name: server.Name, Command: server.Command, Args: server.Args, Env: env}})
		} else if capabilities.Http {
			headers := make([]acp.HttpHeader, 0, len(keys))
			for _, name := range keys {
				headers = append(headers, acp.HttpHeader{Name: name, Value: server.Credentials[name]})
			}
			servers = append(servers, acp.McpServer{Http: &acp.McpServerHttpInline{Type: "http", Name: server.Name, Url: server.URL, Headers: headers}})
		} else if server.Managed {
			program, err := os.Executable()
			if err != nil {
				return nil, ai.ErrChatMCPUnsupported
			}
			servers = append(servers, acp.McpServer{Stdio: &acp.McpServerStdio{Name: server.Name, Command: program, Args: []string{gateway.BridgeFlag}, Env: []acp.EnvVariable{{Name: "YQM_MCP_URL", Value: server.URL}, {Name: "YQM_MCP_TOKEN", Value: server.Credentials["Authorization"]}}}})
		} else if server.Name == setup.requiredMCP {
			return nil, ai.ErrChatMCPUnsupported
		}
	}
	return servers, nil
}

// setupConversation 优先使用没有历史回放的续接接口。只声明 load 的连接使用 load，
// 其重放正文在绑定本轮回调前被忽略。续接失败不重发当前消息。
func (m *acpModel) setupConversation(ctx context.Context, connection *acp.ClientSideConnection,
	capabilities acp.AgentCapabilities, dir string, setup acpConversationSetup) (acp.NewSessionResponse, bool, bool, error) {
	servers, err := conversationMCP(setup, capabilities.McpCapabilities)
	if err != nil {
		return acp.NewSessionResponse{}, false, false, err
	}
	var directories []string
	if setup.skillDirectory != "" {
		directories = append(directories, setup.skillDirectory)
	}
	if setup.visualizationDirectory != "" {
		directories = append(directories, setup.visualizationDirectory)
	}
	var systemPrompt *acp.SystemPrompt
	if capabilities.SessionCapabilities.SystemPrompt != nil && strings.TrimSpace(setup.instructions) != "" {
		systemPrompt = &acp.SystemPrompt{Mode: acp.SystemPromptModeAppend, Content: []acp.ContentBlock{acp.TextBlock(setup.instructions)}}
	}
	meta := m.sessionMetadata(setup.persistent && supportsConversationResume(capabilities))
	if setup.resume != "" && supportsConversationResume(capabilities) {
		session := acp.NewSessionResponse{SessionId: setup.resume}
		var err error
		if capabilities.SessionCapabilities.Resume != nil {
			var resumed acp.ResumeSessionResponse
			resumed, err = connection.ResumeSession(ctx, acp.ResumeSessionRequest{
				SessionId: setup.resume, Cwd: dir, McpServers: servers, AdditionalDirectories: directories, Meta: meta, SystemPrompt: systemPrompt,
			})
			session.Modes, session.ConfigOptions = resumed.Modes, resumed.ConfigOptions
		} else {
			var loaded acp.LoadSessionResponse
			loaded, err = connection.LoadSession(ctx, acp.LoadSessionRequest{
				SessionId: setup.resume, Cwd: dir, McpServers: servers, AdditionalDirectories: directories, Meta: meta, SystemPrompt: systemPrompt,
			})
			session.Modes, session.ConfigOptions = loaded.Modes, loaded.ConfigOptions
		}
		if err != nil {
			if ctx.Err() != nil {
				return acp.NewSessionResponse{}, false, false, ctx.Err()
			}
			return acp.NewSessionResponse{}, false, false, fmt.Errorf("%w: %w", ai.ErrNativeResume, acpReplyError(err))
		}
		return session, true, systemPrompt != nil, nil
	}
	session, err := connection.NewSession(ctx, acp.NewSessionRequest{
		Cwd: dir, McpServers: servers, AdditionalDirectories: directories, Meta: meta, SystemPrompt: systemPrompt,
	})
	if err != nil || session.SessionId == "" {
		return acp.NewSessionResponse{}, false, false, acpReplyError(err)
	}
	for _, server := range setup.mcp {
		if server.Managed && server.Offered != nil {
			if err := server.Offered(); err != nil {
				return acp.NewSessionResponse{}, false, false, err
			}
		}
	}
	return session, false, systemPrompt != nil, nil
}

// isCLIInvocationName 判断 CLI 名称能否作为单个调用标识，保留厂商原有字符和长度。
func isCLIInvocationName(name string) bool {
	return name != "" && !strings.ContainsFunc(name, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	})
}

// isCodexSkillCommand 判断 Codex 公布的名称能否作为原样发送的单个 $ 引用。
func isCodexSkillCommand(name string) bool {
	return strings.HasPrefix(name, "$") && isCLIInvocationName(name[1:])
}

// currentACPCommand 判断用户输入是否以斜杠命令或 Codex 原生 Skill 起始。
func currentACPCommand(messages []ai.Text, codexSkills bool) bool {
	if len(messages) == 0 {
		return false
	}
	current := messages[len(messages)-1]
	if current.Role != ai.RoleUser || current.Body == "" {
		return false
	}
	switch current.Body[0] {
	case '/':
		return isCLIInvocationName(strings.Fields(current.Body)[0][1:])
	case '$':
		return codexSkills && isCodexSkillCommand(strings.Fields(current.Body)[0])
	default:
		return false
	}
}

// conversationPrompt 对已续接会话只提交新消息。显式命令和 Codex Skill 作为原样用户输入，
// 其余新会话继续携带应用历史。已有独立 Bot 指令时从这份历史中去掉重复指令。
func conversationPrompt(messages []ai.Text, resumed, systemPrompt, commands, codexSkills bool) string {
	if len(messages) == 0 {
		return formatPrompt(messages)
	}
	current := messages[len(messages)-1]
	if current.Role == ai.RoleUser {
		if resumed || (commands && currentACPCommand(messages, codexSkills)) {
			return current.Body
		}
	}
	if systemPrompt && messages[0].Role == ai.RoleSystem {
		messages = messages[1:]
	}
	return formatPrompt(messages)
}
