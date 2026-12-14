package conversation

// AgentSessionKind 标识 Agent 会话创建入口，既有对话使用聊天入口。
type AgentSessionKind string

const (
	// AgentSessionChat 支持通过工作台编辑草稿及发送 ACP 消息。
	AgentSessionChat AgentSessionKind = "chat"
	// AgentSessionTerminal 保存原生终端提交的公开会话，可在历史里只读回看。
	AgentSessionTerminal AgentSessionKind = "terminal"
)
