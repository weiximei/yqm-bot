package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// workbenchSettingsV10 保存本机 AI 默认值和已登记的工作空间，均由 Go 校验。
type workbenchSettingsV10 struct {
	// ID 是 AI 连接方式或工作空间 UUID，由 Kind 区分。
	ID string `gorm:"type:text;primaryKey;not null"`
	// Revision 是十进制设置修订，初次保存为 1。
	Revision string `gorm:"type:text;not null;default:'1'"`
	// CreateBy 是创建者身份，本机无账号时为空。
	CreateBy *string
	// CreateTime 是创建记录的 Unix 毫秒。
	CreateTime int64 `gorm:"not null"`
	// UpdateBy 是修改者身份，本机无账号时为空。
	UpdateBy *string
	// UpdateTime 是修改记录的 Unix 毫秒。
	UpdateTime int64 `gorm:"not null"`
	// DelFlag 保留软删除能力，0 表示可见。
	DelFlag string `gorm:"type:text;not null;default:'0'"`
	// Status 是保留的启停字段，本期使用默认 0。
	Status string `gorm:"type:text;not null;default:'0'"`
	// TenantID 是本地租户，默认 000000。
	TenantID string `gorm:"type:text;not null;default:'000000'"`
	// OrderNum 是保留的显示排序，默认 0。
	OrderNum int64 `gorm:"not null;default:0"`
	// Remark 未填写时为空。
	Remark *string
	// Kind 区分 ai 和 workspace 两种设置。
	Kind string `gorm:"type:text;not null;check:workbench_settings_kind,kind IN ('ai','workspace')"`
	// Value 是不含凭据的 JSON 设置值。
	Value string `gorm:"type:text;not null;check:workbench_settings_value,json_valid(value) AND json_type(value)='object'"`
}

// TableName 固定工作台设置表名。
func (workbenchSettingsV10) TableName() string { return "workbench_settings" }

// turnWorkbenchSettingsV10 保存受理时使用的全局连接偏好修订。
type turnWorkbenchSettingsV10 struct {
	// AISettingsRevision 为旧轮次及默认连接保留 0，以区分后来编辑。
	AISettingsRevision int64 `gorm:"column:ai_settings_revision;not null;default:0"`
}

// TableName 定位原有对话轮次表。
func (turnWorkbenchSettingsV10) TableName() string { return "bot_chat_turns" }

// migrateWorkbenchSettings 原子创建公共设置表并扩展轮次快照。
func migrateWorkbenchSettings(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&workbenchSettingsV10{}, &turnWorkbenchSettingsV10{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移工作台设置: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 10"); err != nil {
		return fmt.Errorf("记录工作台设置版本: %w", err)
	}
	return nil
}
