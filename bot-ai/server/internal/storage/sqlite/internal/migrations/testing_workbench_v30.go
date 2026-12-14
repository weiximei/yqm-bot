package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// testingDocumentV30 保存 AI 测试域的具名版本快照和运行报告。
type testingDocumentV30 struct {
	// Common 是本机统一的 11 个 SQLite 公共字段。
	Common localFieldsV11 `gorm:"embedded"`
	// Kind 区分配置、资产、任务、窗口关联和运行。
	Kind string `gorm:"type:text;not null;index:testing_document_kind"`
	// Body 是所属类型的 JSON，业务版本由领域服务校验。
	Body string `gorm:"type:text;not null"`
}

// TableName 固定 AI 测试域的持久表名。
func (testingDocumentV30) TableName() string { return "testing_documents" }

// migrateTestingWorkbenchV30 在既有数据旁创建独立测试域的存储。
func migrateTestingWorkbenchV30(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &testingDocumentV30{}); err != nil {
		return fmt.Errorf("迁移 AI 测试工作台: %w", err)
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 30")
	return err
}
