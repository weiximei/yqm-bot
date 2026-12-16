package migrations

import (
	"context"
	"database/sql"
	"strings"
)

// memoryEntryV39 保存一条用户独立保存的记忆，公共 revision 为当前版本。
type memoryEntryV39 struct {
	// Common 复用本地十一列和毫秒时间戳。
	Common localFieldsV11 `gorm:"embedded"`
	// Scope 绑定本机资料内的授权范围。
	Scope string `gorm:"not null;index"`
	// Title 保存规则键，范围内唯一。
	Title string `gorm:"not null"`
	// Statement 保存完整陈述。
	Statement string `gorm:"not null"`
	// Pinned 标明是否优先提供。
	Pinned bool `gorm:"type:integer;not null"`
	// Paused 暂停后仍可在中心纠正。
	Paused bool `gorm:"type:integer;not null"`
	// Origin 关联用户选择的原始消息，空值表示手填。
	Origin string `gorm:"not null"`
}

// TableName 固定一条用户独立保存的记忆的表名。
func (memoryEntryV39) TableName() string { return "memories" }

// memoryVersionV39 保存每次编辑的完整快照，遗忘时一并删除。
type memoryVersionV39 struct {
	// Common 复用本地十一列和毫秒时间戳。
	Common localFieldsV11 `gorm:"embedded"`
	// MemoryID 指向当前条目。
	MemoryID string `gorm:"not null;index"`
	// Payload 保存带动作和时间的版本。
	Payload string `gorm:"not null"`
}

// TableName 固定每次编辑的完整快照的表名。
func (memoryVersionV39) TableName() string { return "memory_versions" }

// memoryPolicyV39 保存单机资料读取策略，公共 revision 防止旧写入。
type memoryPolicyV39 struct {
	// Common 复用本地十一列和毫秒时间戳。
	Common localFieldsV11 `gorm:"embedded"`
	// Payload 记录总开关、临时模式和获准连接。
	Payload string `gorm:"not null"`
}

// TableName 固定单机资料读取策略的表名。
func (memoryPolicyV39) TableName() string { return "memory_policies" }

// memoryReceiptV39 保存请求去重与遗忘后的不含原文凭据。
type memoryReceiptV39 struct {
	// Common 复用本地十一列和毫秒时间戳。
	Common localFieldsV11 `gorm:"embedded"`
	// Digest 保存请求内容摘要。
	Digest string `gorm:"not null"`
	// Target 保存结果引用。
	Target string `gorm:"not null;index"`
	// Version 保存已提交版本。
	Version int `gorm:"not null"`
}

// TableName 固定请求去重与遗忘后的不含原文凭据的表名。
func (memoryReceiptV39) TableName() string { return "memory_receipts" }

// memoryUsageV39 保存本轮选入和实际提供记录，不保存正文。
type memoryUsageV39 struct {
	// Common 复用本地十一列和毫秒时间戳。
	Common localFieldsV11 `gorm:"embedded"`
	// MemoryID 关联当前记忆。
	MemoryID string `gorm:"not null;index"`
	// Turn 是业务轮次或回复标识。
	Turn string `gorm:"not null;index"`
	// Version 是发送版本。
	Version int `gorm:"not null"`
	// Reason 是可读的命中原因。
	Reason string `gorm:"not null"`
	// Connection 是连接公开身份。
	Connection string `gorm:"not null"`
	// Sent 仅在适配器成功后标识已发送。
	Sent bool `gorm:"type:integer;not null"`
}

// TableName 固定本轮选入和实际提供记录的表名。
func (memoryUsageV39) TableName() string { return "memory_usage" }

// migrateMemoryV39 不回填既有聊天。可重建索引不可用时仍允许按范围检索。
func migrateMemoryV39(ctx context.Context, tx *sql.Tx) error {
	for _, m := range []any{&memoryEntryV39{}, &memoryVersionV39{}, &memoryPolicyV39{}, &memoryReceiptV39{}, &memoryUsageV39{}} {
		if err := migrateModel(ctx, tx, m); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "CREATE UNIQUE INDEX IF NOT EXISTS memory_key ON memories(scope,title COLLATE NOCASE)"); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `CREATE VIRTUAL TABLE IF NOT EXISTS memory_search USING fts5(identity UNINDEXED,words, tokenize='unicode61')`)
	if err != nil && !strings.Contains(err.Error(), "no such module: fts5") {
		return err
	}
	_, err = tx.ExecContext(ctx, "PRAGMA user_version=39")
	return err
}
