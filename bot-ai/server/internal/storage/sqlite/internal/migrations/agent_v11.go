package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// localFieldsV11 是本期新增持久表共用的本机公共字段。
type localFieldsV11 struct {
	// ID 是稳定记录身份。
	ID string `gorm:"type:text;primaryKey;not null"`
	// Revision 是以十进制文本保存的修订，初始为 1。
	Revision string `gorm:"type:text;not null;default:'1'"`
	// CreateBy 是创建者身份，无本机账号时为空。
	CreateBy *string
	// CreateTime 是创建 Unix 毫秒。
	CreateTime int64 `gorm:"not null"`
	// UpdateBy 是修改者身份，无本机账号时为空。
	UpdateBy *string
	// UpdateTime 是最后修改 Unix 毫秒。
	UpdateTime int64 `gorm:"not null"`
	// DelFlag 为 0 表示可见，预留逻辑删除。
	DelFlag string `gorm:"type:text;not null;default:'0'"`
	// Status 是预留启停状态，默认 0。
	Status string `gorm:"type:text;not null;default:'0'"`
	// TenantID 是本机租户，默认 000000。
	TenantID string `gorm:"type:text;not null;default:'000000'"`
	// OrderNum 是预留的排序序号，默认 0。
	OrderNum int64 `gorm:"not null;default:0"`
	// Remark 保存可选备注，无值时为空。
	Remark *string
}

// agentSessionV11 保存 Agent 标签与可编辑草稿，与 Bot 独立。
type agentSessionV11 struct {
	// Common 是标准本机 SQLite 字段。
	Common localFieldsV11 `gorm:"embedded"`
	// WorkspaceID 指向已登记项目，空串为独立临时对话。
	WorkspaceID string `gorm:"type:text;not null;index:agent_workspace"`
	// Provider 是此标签使用的模型策略品牌。
	Provider string `gorm:"type:text;not null"`
	// Title 是用户可见标题，初始为新对话。
	Title string `gorm:"type:text;not null"`
	// Draft 是最后一次明确保存的草稿。
	Draft string `gorm:"type:text;not null;default:''"`
}

// TableName 固定 Agent 会话表名。
func (agentSessionV11) TableName() string { return "agent_sessions" }

// agentTurnV11 保存用户任务、实际回复和本机执行终态。
type agentTurnV11 struct {
	// Common 是标准本机 SQLite 字段。
	Common localFieldsV11 `gorm:"embedded"`
	// SessionID 关联独立 Agent 标签。
	SessionID string `gorm:"type:text;not null;index:agent_turn_lookup,priority:1"`
	// Request 是已受理的用户输入。
	Request string `gorm:"type:text;not null"`
	// Reply 是已接收的正文，尚未产生正文时为空串。
	Reply string `gorm:"type:text;not null;default:''"`
	// State 使用运行、完成、失败或中断的稳定状态。
	State string `gorm:"type:text;not null"`
	// Deadline 是运行租约截止时间，Unix 毫秒。
	Deadline int64 `gorm:"not null"`
	// Provider 是发起请求时使用的连接品牌。
	Provider string `gorm:"type:text;not null"`
	// Model 是受理时解析的模型，空串使用工具默认。
	Model string `gorm:"type:text;not null"`
	// Directory 是受理时解析的目录，空串为隔离默认。
	Directory string `gorm:"type:text;not null"`
	// InputTokens 是工具报告的输入量，NULL 表示未上报。
	InputTokens *int64
	// OutputTokens 是工具报告的输出量，NULL 表示未上报。
	OutputTokens *int64
	// CachedTokens 是工具报告的缓存读取量，NULL 表示未上报。
	CachedTokens *int64
}

// TableName 固定 Agent 轮次表名。
func (agentTurnV11) TableName() string { return "agent_turns" }

// personalProfileV11 保存离线个人资料，不存第三方认证数据。
type personalProfileV11 struct {
	// Common 是标准本机 SQLite 字段。
	Common localFieldsV11 `gorm:"embedded"`
	// DisplayName 是本机资料中的可选显示名。
	DisplayName string `gorm:"type:text;not null"`
}

// TableName 固定本机个人资料表名。
func (personalProfileV11) TableName() string { return "personal_profiles" }

// botReplyUsageV11 为已有独立回复保存快照和真实用量。
type botReplyUsageV11 struct {
	// Provider 是本轮实际使用的品牌，旧轮次仅支持 Codex。
	Provider string `gorm:"type:text;not null;default:'codex'"`
	// Model 是成员模型快照，未设置或旧轮次为空。
	Model string `gorm:"type:text;not null;default:''"`
	// InputTokens 是工具报告的输入量，NULL 表示缺失。
	InputTokens *int64
	// OutputTokens 是工具报告的输出量，NULL 表示缺失。
	OutputTokens *int64
	// CachedTokens 是工具报告的缓存量，NULL 表示缺失。
	CachedTokens *int64
}

// TableName 固定原有 Bot 独立回复表。
func (botReplyUsageV11) TableName() string { return "bot_chat_replies" }

// botTurnProtocolV11 为旧版只允许 cli 或 http 的轮次记录补充真实传输协议。
type botTurnProtocolV11 struct {
	// Protocol 记录 ACP 或 HTTP，空串表示迁移前的旧轮次。
	Protocol string `gorm:"type:text;not null;default:''"`
}

// TableName 固定原有 Bot 轮次表。
func (botTurnProtocolV11) TableName() string { return "bot_chat_turns" }

// migrateAgentV11 在事务中追加新工作台、本机资料和回复用量。
func migrateAgentV11(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&agentSessionV11{}, &agentTurnV11{}, &personalProfileV11{}, &botReplyUsageV11{}, &botTurnProtocolV11{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移 Agent 与用量: %w", err)
		}
	}
	// 旧 Codex CLI 偏好在切换到 ACP 后仍使用同一用户选择。
	if _, err := tx.ExecContext(ctx, "UPDATE workbench_settings SET id='acp' WHERE id='cli' AND kind='ai' AND NOT EXISTS(SELECT 1 FROM workbench_settings WHERE id='acp')"); err != nil {
		return fmt.Errorf("迁移 Codex CLI 偏好到 ACP: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 11"); err != nil {
		return fmt.Errorf("记录 Agent 数据版本: %w", err)
	}
	return nil
}
