package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// agentAttachmentV22 保存用户明确发送或交接的原图及文本文件。
type agentAttachmentV22 struct {
	// HistoryFieldsV4 为稳定标识、毫秒时间和逻辑删除等公共列。
	HistoryFieldsV4
	// SessionID 是源或目标 Agent 会话 UUID。
	SessionID string `gorm:"type:text;not null;index:agent_attachment_session"`
	// TurnID 指向已受理轮次，NULL 由交接草稿持有。
	TurnID *string `gorm:"type:text;index:agent_attachment_turn"`
	// Position 从 0 开始，保持用户选择顺序。
	Position int `gorm:"type:integer;not null"`
	// Name 是净化后的原文件名。
	Name string `gorm:"type:text;not null"`
	// MediaType 是从已验证内容得到的 MIME 类型。
	MediaType string `gorm:"type:text;not null"`
	// Bytes 保存有界的原始附件。
	Bytes []byte `gorm:"type:blob;not null"`
}

// TableName 固定 Agent 附件表。
func (agentAttachmentV22) TableName() string { return "agent_attachments" }

// migrateAgentAttachmentsV22 增加独立附件，旧会话及纯文本继续使用原列。
func migrateAgentAttachmentsV22(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &agentAttachmentV22{}); err != nil {
		return fmt.Errorf("迁移 Agent 附件: %w", err)
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 22")
	return err
}
