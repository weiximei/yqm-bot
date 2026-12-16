package migrations

import (
	"context"
	"database/sql"
)

// skillIndexV38 以独立身份管理可编辑目录与已发布指针。
type skillIndexV38 struct {
	// Common 复用本机十一列，status 表示允许调用。
	Common localFieldsV11 `gorm:"embedded"`
	// Slug 是兼容别名，删除时释放为 NULL。
	Slug *string `gorm:"uniqueIndex"`
	// Current 是已验证的版本主键。
	Current string `gorm:"not null"`
	// Working 是上次确认的工作副本摘要，回滚不改变工作副本。
	Working string `gorm:"not null"`
}

// TableName 固定目录表名。
func (skillIndexV38) TableName() string { return "skill_index" }

// skillVersionV38 与发布指针同事务保存不可变快照，避免跨文件系统提交。
type skillVersionV38 struct {
	// Common 复用十一列，order_num 是从一开始的发布序号。
	Common localFieldsV11 `gorm:"embedded"`
	// SkillID 是目录稳定身份。
	SkillID string `gorm:"not null;index"`
	// Digest 是包清单 SHA256。
	Digest string `gorm:"not null"`
	// Metadata 记录依赖和文件清单，不含原文。
	Metadata string `gorm:"not null"`
	// Bundle 是本机有界文件包，仅供执行时读取。
	Bundle []byte `gorm:"not null"`
}

// TableName 固定快照表名。
func (skillVersionV38) TableName() string { return "skill_versions" }

// skillPolicyV38 保存单一作用域的原子规则集。
type skillPolicyV38 struct {
	// Common 复用十一列，id 是规范作用域，revision 是并发令牌。
	Common localFieldsV11 `gorm:"embedded"`
	// Rules 是已验证的绑定数组，空数组解除范围内全部规则。
	Rules string `gorm:"not null"`
}

// TableName 固定策略表名。
func (skillPolicyV38) TableName() string { return "skill_policies" }

// skillUseV38 保留每次尝试的实际交付结果，和业务任务状态独立。
type skillUseV38 struct {
	// Common 复用十一列，id 按轮次与接收者唯一。
	Common localFieldsV11 `gorm:"embedded"`
	// Turn 是业务步骤或原生轮次 ID。
	Turn string `gorm:"not null;index"`
	// SkillID 关联当时身份，删除后不重新解析别名。
	SkillID string `gorm:"not null;index"`
	// Target 是受理时经过核验的目标摘要。
	Target string `gorm:"not null"`
	// Reference 是公开版本与成员引用。
	Reference string `gorm:"not null"`
	// Phase 是独立交付状态，未知时禁止自动重发。
	Phase string `gorm:"not null"`
	// Feedback 是用户评价，空串代表未评价。
	Feedback string `gorm:"not null"`
}

// TableName 固定调用表名。
func (skillUseV38) TableName() string { return "skill_invocations" }

// migrateSkillsV38 仅建表，文件扫描推迟到目录访问。
func migrateSkillsV38(ctx context.Context, tx *sql.Tx) error {
	for _, m := range []any{&skillIndexV38{}, &skillVersionV38{}, &skillPolicyV38{}, &skillUseV38{}} {
		if err := migrateModel(ctx, tx, m); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version=38")
	return err
}
