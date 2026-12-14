package terminal

import "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"

// AgentTerminal 是可重新连接的工作台原生终端，不含命令、凭据或终端输出。
type AgentTerminal struct {
	// ID 是当前真实 PTY 会话。
	ID string `json:"id"`
	// ArchiveID 是有结构化归档时的 Agent 会话身份。
	ArchiveID string `json:"archiveId,omitempty"`
	// Connection 是命名连接 UUID 或固定品牌。
	Connection string `json:"connection"`
	// Provider 是该终端启动时的工具品牌。
	Provider ai.Provider `json:"provider"`
	// WorkspaceID 是已登记项目 ID，临时终端为空。
	WorkspaceID string `json:"workspaceId"`
}

// ActiveAgentTerminals 返回仍可读的工作台 PTY，设置和登录专用终端不在目录中。
//
//	active := terminals.ActiveAgentTerminals()
func (terminals *Service) ActiveAgentTerminals() []AgentTerminal {
	terminals.mu.Lock()
	defer terminals.mu.Unlock()
	active := make([]AgentTerminal, 0, nativeTerminalActiveLimit)
	for _, job := range terminals.jobs {
		if job.agent == nil {
			continue
		}
		job.mu.Lock()
		if job.state == TerminalRunning || job.state == TerminalStarting {
			active = append(active, *job.agent)
		}
		job.mu.Unlock()
	}
	return active
}
