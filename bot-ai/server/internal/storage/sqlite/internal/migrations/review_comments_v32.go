package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// reviewCommentV32 保存可在工作区清理后继续读取的批注快照。
type reviewCommentV32 struct {
	// Common 提供标识、修订、创建更新时刻和逻辑删除字段。
	Common localFieldsV11 `gorm:"embedded"`
	// WorkspaceID 是源工作区标识。
	WorkspaceID string `gorm:"not null;index:review_comment_pair,priority:1"`
	// TargetID 是目标检出的标识。
	TargetID string `gorm:"not null;index:review_comment_pair,priority:2"`
	// Body 保存经过核验的版本、定位、片段、正文和解决状态。
	Body string `gorm:"type:text;not null"`
}

// TableName 固定逐行批注的存储表名。
func (reviewCommentV32) TableName() string { return "worktree_review_comments" }

// reviewBatchV32 持久化用户预览的内容和不可变接收人。
type reviewBatchV32 struct {
	// Common 的 ID 同时是发送到原对话的稳定轮次标识。
	Common localFieldsV11 `gorm:"embedded"`
	// WorkspaceID 是批注所在的源任务。
	WorkspaceID string `gorm:"not null;index:review_batch_pair,priority:1"`
	// TargetID 是比较时的目标检出。
	TargetID string `gorm:"not null;index:review_batch_pair,priority:2"`
	// Kind 表明收件入口。
	Kind string `gorm:"type:text;not null"`
	// OwnerID 是用于查询受理回执的真实对话身份。
	OwnerID string `gorm:"type:text;not null"`
	// Body 保存原批注修订、文本和接收身份。
	Body string `gorm:"type:text;not null"`
}

// TableName 固定交接批次的存储表名。
func (reviewBatchV32) TableName() string { return "worktree_review_batches" }

// migrateReviewCommentsV32 添加批注和批次表，原工作区及聊天数据保持兼容。
func migrateReviewCommentsV32(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&reviewCommentV32{}, &reviewBatchV32{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移 worktree 批注: %w", err)
		}
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 32")
	return err
}
