package migrations

import (
	"context"
	"database/sql"
	"fmt"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// botSchemaV2 是版本 2 的持久化表定义。后续改字段时增加新的模型版本。
type botSchemaV2 struct {
	// ID 是稳定的 Bot 或群聊 ID。
	ID string `gorm:"type:text;primaryKey;not null;index:bots_visible_order,priority:3,where:del_flag = '0'"`
	// Revision 是十进制字符串配置版本。
	Revision string `gorm:"type:text;not null;default:'1'"`
	// CreateBy 是创建者 ID，未知为空。
	CreateBy *string
	// CreateTime 是首次创建时间，Unix 毫秒。
	CreateTime int64 `gorm:"not null"`
	// UpdateBy 是最后修改者 ID，未知为空。
	UpdateBy *string
	// UpdateTime 是最后修改时间，Unix 毫秒。
	UpdateTime int64 `gorm:"not null"`
	// DelFlag 为 '0' 时可见，为 '1' 时已软删除。
	DelFlag string `gorm:"type:text;not null;default:'0';check:bot_del_flag,del_flag IN ('0','1')"`
	// Status 表示启停，当前保留默认 '0'。
	Status string `gorm:"type:text;not null;default:'0';check:bot_status,status IN ('0','1')"`
	// TenantID 是本地租户身份，默认 '000000'。
	TenantID string `gorm:"type:text;not null;default:'000000'"`
	// OrderNum 是手动排序位置，本期保留 0。
	OrderNum int64 `gorm:"not null;default:0"`
	// Remark 是备注，未填写时为空。
	Remark *string
	// Kind 是独立助手或群聊，创建后稳定。
	Kind string `gorm:"type:text;not null;check:bot_kind,kind IN ('assistant','group');index:bots_visible_order,sort:desc,priority:1,where:del_flag = '0'"`
	// Name 是显示名称。
	Name string `gorm:"type:text;not null"`
	// NameKey 是 Unicode 规范化后的名称，用于可见记录唯一性。
	NameKey string `gorm:"type:text;not null;uniqueIndex:bots_visible_name,where:del_flag = '0'"`
	// Purpose 是可选的用途摘要。
	Purpose string `gorm:"type:text;not null;default:''"`
	// Instructions 是可选的指令正文。
	Instructions string `gorm:"type:text;not null;default:''"`
	// Avatar 是头像素材 ID。
	Avatar string `gorm:"type:text;not null"`
	// Provider 是工具类型，保存的值不包含凭据。
	Provider string `gorm:"type:text;not null"`
	// Directory 是用户输入的路径文本，空串表示默认目录。
	Directory string `gorm:"type:text;not null;default:''"`
	// Members 是有序成员身份的 JSON 数组，由 Go 事务验证成员引用。
	Members string `gorm:"type:text;not null;default:'[]';check:bot_members,json_valid(members) AND json_type(members) = 'array'"`
	// Unread 是未读标记，与执行状态分离。
	Unread bool `gorm:"type:integer;not null;default:0;check:bot_unread,unread IN (0,1)"`
	// Selected 表示当前选中项，可见记录中最多一项。
	Selected bool `gorm:"type:integer;not null;default:0;check:bot_selected,selected IN (0,1);uniqueIndex:bots_visible_selected,where:del_flag = '0' AND selected = 1"`
	// Activity 是列表排序使用的最近活动时间，Unix 毫秒。
	Activity int64 `gorm:"not null;index:bots_visible_order,sort:desc,priority:2,where:del_flag = '0'"`
}

// TableName 固定 SQL 仓库与 GORM 共同使用的表名。
func (botSchemaV2) TableName() string { return "bots" }

// migrateBotSchema 复用当前纯 Go SQLite 事务，通过 GORM 自动建表并创建约束。
func migrateBotSchema(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &botSchemaV2{}); err != nil {
		return fmt.Errorf("迁移 Bot 表: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 2"); err != nil {
		return fmt.Errorf("记录 Bot 库版本: %w", err)
	}
	return nil
}

// migrateModel 在既有 SQLite 事务内应用版本冻结的 GORM 模型。
func migrateModel(ctx context.Context, tx *sql.Tx, model any) error {
	orm, err := gorm.Open(sqlite.New(sqlite.Config{Conn: tx}), &gorm.Config{
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
		Logger:                 logger.Discard,
	})
	if err != nil {
		return fmt.Errorf("装配 SQLite 迁移器: %w", err)
	}
	return orm.WithContext(ctx).Set("gorm:table_options", "STRICT").AutoMigrate(model)
}
