package migrations

import (
	"context"
	"database/sql"
)

// mcpAuditV41 为每次交付和调用保存独立的脱敏记录，配置删除不影响历史。
type mcpAuditV41 struct {
	// Common 复用本地十一列，主键为随机调用 ID，时间单位为毫秒。
	Common localFieldsV11 `gorm:"embedded"`
	// Turn 指向受理轮次或任务步骤。
	Turn string `gorm:"not null;index"`
	// Server 是原配置 UUID。
	Server string `gorm:"not null;index"`
	// Phase 保存交付或调用阶段，重启时结算未决项。
	Phase string `gorm:"not null"`
	// Payload 只保存目标、版本、工具及尝试身份，不含实参和结果。
	Payload string `gorm:"not null"`
}

// TableName 固定调用记录的物理表名。
func (mcpAuditV41) TableName() string { return "mcp_audit" }

// migrateMCPAudit 沿用原配置及密钥，仅新增审计表。
func migrateMCPAudit(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &mcpAuditV41{}); err != nil {
		return err
	}
	// 配置删除不抹去调用历史，所属会话、轮次或用户删除时随之清理。
	for _, stmt := range []string{
		`CREATE TRIGGER IF NOT EXISTS mcp_remove_agent AFTER UPDATE OF del_flag ON agent_sessions WHEN NEW.del_flag='1' BEGIN
 DELETE FROM mcp_audit WHERE json_extract(payload,'$.target.agent')=1 AND json_extract(payload,'$.target.ownerId')=NEW.id; END`,
		`CREATE TRIGGER IF NOT EXISTS mcp_remove_bot AFTER UPDATE OF del_flag ON bots WHEN NEW.del_flag='1' BEGIN
 DELETE FROM mcp_audit WHERE coalesce(json_extract(payload,'$.target.agent'),0)=0 AND json_extract(payload,'$.target.ownerId')=NEW.id; END`,
		`CREATE TRIGGER IF NOT EXISTS mcp_remove_thread AFTER UPDATE OF del_flag ON bot_conversations WHEN NEW.del_flag='1' BEGIN
 DELETE FROM mcp_audit WHERE coalesce(json_extract(payload,'$.target.agent'),0)=0 AND json_extract(payload,'$.target.conversationId')=NEW.id; END`,
		`CREATE TRIGGER IF NOT EXISTS mcp_delete_agent_turn AFTER DELETE ON agent_turns BEGIN
 DELETE FROM mcp_audit WHERE turn=OLD.id AND json_extract(payload,'$.target.agent')=1; END`,
		`CREATE TRIGGER IF NOT EXISTS mcp_delete_bot_turn AFTER DELETE ON bot_chat_turns BEGIN
 DELETE FROM mcp_audit WHERE turn=OLD.id AND coalesce(json_extract(payload,'$.target.agent'),0)=0; END`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version=41")
	return err
}
