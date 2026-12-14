package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// dataImportSchemaV3 记录已经提交的一次性数据接续及对应备份。
type dataImportSchemaV3 struct {
	// ID 是代码登记的固定导入步骤标识，同一步只提交一次。
	ID string `gorm:"type:text;primaryKey;not null"`
	// Revision 为可选乐观锁，导入记录不可编辑，保持 NULL。
	Revision *string
	// CreateBy 是创建者，后台启动步骤无已知操作者，保持 NULL。
	CreateBy *string
	// CreateTime 是提交前记录的完成时间，Unix 毫秒。
	CreateTime int64 `gorm:"not null"`
	// UpdateBy 是最后修改者，导入标记不可编辑，保持 NULL。
	UpdateBy *string
	// UpdateTime 是记录写入时间，Unix 毫秒，与创建时间一致。
	UpdateTime int64 `gorm:"not null"`
	// DelFlag 是软删除标记，默认 '0' 为保留，'1' 为已删除。
	DelFlag string `gorm:"type:text;not null;default:'0';check:data_import_del_flag,del_flag IN ('0','1')"`
	// Status 是启停标记，占位默认 '0'，'1' 为启用。
	Status string `gorm:"type:text;not null;default:'0';check:data_import_status,status IN ('0','1')"`
	// TenantID 是本地租户 ID，默认 '000000'。
	TenantID string `gorm:"type:text;not null;default:'000000'"`
	// OrderNum 是排序值，标记不排序，默认 0。
	OrderNum int64 `gorm:"not null;default:0"`
	// Remark 是可选备注，未提供时为 NULL。
	Remark *string
	// SourceVersion 是备份源库的 SQLite user_version。
	SourceVersion int `gorm:"not null"`
	// ImportedCount 是事务中新建的可见与软删除记录总数。
	ImportedCount int `gorm:"not null;check:data_import_count,imported_count > 0"`
	// Backup 是从数据根目录起算的相对备份文件位置。
	Backup string `gorm:"type:text;not null"`
}

// TableName 固定导入标记表名。
func (dataImportSchemaV3) TableName() string { return "data_imports" }

// migrateDataImports 建立导入标记表，再记录 Server schema 版本 3。
func migrateDataImports(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &dataImportSchemaV3{}); err != nil {
		return fmt.Errorf("迁移导入标记表: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 3"); err != nil {
		return fmt.Errorf("记录导入标记库版本: %w", err)
	}
	return nil
}
