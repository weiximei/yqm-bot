package migrations

import (
	"context"
	"database/sql"
)

// learningPlanV40 记录每个授权范围的独立策略及调度水位。
type learningPlanV40 struct {
	// LastDay 最近完成的本地日结窗口，空表示尚未执行。
	LastDay string `gorm:"not null;default:''"`
	// Audit 下次周复核时间，毫秒，零表示首次执行。
	Audit int64 `gorm:"not null;default:0"`
	// Common 包含范围主键、用户修订和毫秒时间。
	Common localFieldsV11 `gorm:"embedded"`
	// Payload 保存规则、模型授权和每日预算，不含密钥。
	Payload string `gorm:"not null"`
	// Due 下次检查时间，毫秒，零为暂停。
	Due int64 `gorm:"not null;index"`
}

// TableName 固定策略表名。
func (learningPlanV40) TableName() string { return "learning_plans" }

// learningSourceV40 记录原始请求在各范围的资格，一条原始请求只计一次。
type learningSourceV40 struct {
	// Day 原任务本地日期，尚未整理时为空。
	Day string `gorm:"not null;default:''"`
	// Week 原任务ISO周，尚未整理时为空。
	Week string `gorm:"not null;default:''"`
	// Common 包含来源去重键、采集和处理时间。
	Common localFieldsV11 `gorm:"embedded"`
	// Scope 受理时的成员或项目身份。
	Scope string `gorm:"not null;index:learning_pending,priority:1"`
	// Origin 原会话轮次引用，无正文。
	Origin string `gorm:"not null;index"`
	// Fingerprint 绑定受理时的原文，避免事后替换。
	Fingerprint string `gorm:"not null"`
	// Automatic 受理时是否已授权增量学习。
	Automatic bool `gorm:"type:integer;not null"`
	// Processed 已处理或已排除，不允许回填重放。
	Processed bool `gorm:"type:integer;not null;index:learning_pending,priority:2"`
	// ReviewID 指向归纳条目，跳过或清除时为空。
	ReviewID string `gorm:"not null;index"`
}

// TableName 固定证据表名。
func (learningSourceV40) TableName() string { return "learning_sources" }

// learningJobV40 持久化每个批次的状态、租约和外发预留。
type learningJobV40 struct {
	// Common 包含任务号、状态、策略修订和创建时间。
	Common localFieldsV11 `gorm:"embedded"`
	// Scope 作业所属的唯一范围。
	Scope string `gorm:"not null;index"`
	// Payload 保存回填窗口、进度和实际用量。
	Payload string `gorm:"not null"`
	// Lease 领取令牌，未领取时为空。
	Lease string `gorm:"not null;default:''"`
	// Due 到期时间或租约截止，毫秒。
	Due int64 `gorm:"not null;index"`
	// Day 预留所在的本地日期，未调用为空。
	Day string `gorm:"not null;default:'';index"`
	// Bytes 模型输入预留字节数，未调用为零。
	Bytes int `gorm:"not null;default:0"`
}

// TableName 固定作业表名。
func (learningJobV40) TableName() string { return "learning_jobs" }

// learningReviewV40 分离候选与生效记忆，驳回后仅留去重标识。
type learningReviewV40 struct {
	// Common 包含主题指纹、审核状态及乐观锁。
	Common localFieldsV11 `gorm:"embedded"`
	// Scope 复盘范围，不跨项目合并。
	Scope string `gorm:"not null;index"`
	// Payload 保存提炼结论、证据和流程建议。
	Payload string `gorm:"not null"`
	// MemoryID 确认后绑定的记忆，遗忘时同步撤销。
	MemoryID string `gorm:"not null;default:'';index"`
}

// TableName 固定复盘表名。
func (learningReviewV40) TableName() string { return "learning_reviews" }

// maintenanceV40 保存独立于学习开关的安全清理和备份水位。
type maintenanceV40 struct {
	// Common 策略版本和最近更新时间。
	Common localFieldsV11 `gorm:"embedded"`
	// Payload 仅保留授权、最近结果和日期，不记录用户内容。
	Payload string `gorm:"not null"`
}

// TableName 固定本机维护策略表。
func (maintenanceV40) TableName() string { return "storage_maintenance" }

// migrateLearningV40 不读取旧聊天，历史临时状态无法补证。
func migrateLearningV40(ctx context.Context, tx *sql.Tx) error {
	for _, m := range []any{&learningPlanV40{}, &learningSourceV40{}, &learningJobV40{}, &learningReviewV40{}, &maintenanceV40{}} {
		if err := migrateModel(ctx, tx, m); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version=40")
	return err
}
