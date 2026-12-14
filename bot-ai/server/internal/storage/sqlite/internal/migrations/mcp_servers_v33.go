package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// mcpServerV33 保存公共设置中的 MCP 配置、加密凭据与最近检查记录。
type mcpServerV33 struct {
	// Common 保存标准本机字段。Status 为 1 表示已启用。
	Common localFieldsV11 `gorm:"embedded"`
	// NameKey 是小写规范名称，用于禁止重复导入。
	NameKey string `gorm:"type:text;not null;uniqueIndex"`
	// Config 保存普通连接设置和使用范围的 JSON。
	Config string `gorm:"type:text;not null"`
	// Secret 保存绑定记录 ID 的认证密文。NULL 表示没有凭据。
	Secret []byte `gorm:"type:blob"`
	// CheckJSON 保存最近一次协议检查的 JSON。NULL 表示尚未检查。
	CheckJSON *string `gorm:"column:check_json;type:text"`
}

// TableName 固定 MCP 设置表名。
func (mcpServerV33) TableName() string { return "mcp_servers" }

// migrateMCPServersV33 在现有事务中添加设置表，不生成默认服务器或凭据。
func migrateMCPServersV33(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &mcpServerV33{}); err != nil {
		return fmt.Errorf("迁移 MCP 设置: %w", err)
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 33")
	return err
}
