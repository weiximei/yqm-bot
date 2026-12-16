// Package migrations 定义本地服务的 SQLite schema 和版本迁移顺序。
package migrations

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
)

const (
	// ApplicationID 是 Go Server 库的固定标识 YQMS。
	ApplicationID = 0x59514D53
	// Version 是当前可读写的 SQLite schema 版本。
	Version = 42
)

// initialSchema 仅应用于未初始化的空库，与版本 1 一起提交。
//
//go:embed 000001_initialize.sql
var initialSchema string

// Apply 在同一个 SQLite 事务中检查应用身份并按顺序提交迁移。
//
//	err := migrations.Apply(ctx, db)
func Apply(ctx context.Context, db *sql.DB) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("打开数据库事务: %w", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, rollbackErr)
		}
	}()
	var id, version int
	if err := tx.QueryRowContext(ctx, "PRAGMA application_id").Scan(&id); err != nil {
		return fmt.Errorf("读取数据库标识: %w", err)
	}
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("读取数据库版本: %w", err)
	}
	switch {
	case id == ApplicationID && version >= 1 && version <= Version:
		// 已知版本沿用后续迁移。
	case id == 0 && version == 0:
		var objects int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*'").Scan(&objects); err != nil {
			return fmt.Errorf("检查空数据库: %w", err)
		}
		if objects != 0 {
			return errors.New("未标识的数据库已有内容")
		}
		if _, err := tx.ExecContext(ctx, initialSchema); err != nil {
			return fmt.Errorf("执行初始迁移: %w", err)
		}
	default:
		return fmt.Errorf("不受支持的数据库标识或版本（标识 %#x，版本 %d）", id, version)
	}
	if version < 2 {
		if err := migrateBotSchema(ctx, tx); err != nil {
			return err
		}
	}
	if version < 3 {
		if err := migrateDataImports(ctx, tx); err != nil {
			return err
		}
	}
	if version < 4 {
		if err := migrateBotHistory(ctx, tx); err != nil {
			return err
		}
	}
	if version < 5 {
		if err := migrateChatTurns(ctx, tx); err != nil {
			return err
		}
	}
	if version < 6 {
		if err := migrateChatResponder(ctx, tx); err != nil {
			return err
		}
	}
	if version < 7 {
		if err := migrateChatReplies(ctx, tx); err != nil {
			return err
		}
	}
	if version < 8 {
		if err := migrateChatRetry(ctx, tx); err != nil {
			return err
		}
	}
	if version < 9 {
		if err := migrateConversationSettings(ctx, tx); err != nil {
			return err
		}
	}
	if version < 10 {
		if err := migrateWorkbenchSettings(ctx, tx); err != nil {
			return err
		}
	}
	if version < 11 {
		if err := migrateAgentV11(ctx, tx); err != nil {
			return err
		}
	}
	if version < 12 {
		if err := migrateAIProfilesV12(ctx, tx); err != nil {
			return err
		}
	}
	if version < 13 {
		if err := migrateNativeRunsV13(ctx, tx); err != nil {
			return err
		}
	}
	if version < 14 {
		if err := migrateBotResultsV14(ctx, tx); err != nil {
			return err
		}
	}
	if version < 15 {
		if err := migrateBotQuotesV15(ctx, tx); err != nil {
			return err
		}
	}
	if version < 16 {
		if err := migrateBotContextV16(ctx, tx); err != nil {
			return err
		}
	}
	if version < 17 {
		if err := migrateBotGroupV17(ctx, tx); err != nil {
			return err
		}
	}
	if version < 18 {
		if err := migrateBotParallelV18(ctx, tx); err != nil {
			return err
		}
	}
	if version < 19 {
		if err := migrateBotExecutionV19(ctx, tx); err != nil {
			return err
		}
	}
	if version < 20 {
		if err := migrateBotImagesV20(ctx, tx); err != nil {
			return err
		}
	}
	if version < 21 {
		if err := migrateAgentLifecycleV21(ctx, tx); err != nil {
			return err
		}
	}
	if version < 22 {
		if err := migrateAgentAttachmentsV22(ctx, tx); err != nil {
			return err
		}
	}
	if version < 23 {
		if err := migrateBotReplyTimingV23(ctx, tx); err != nil {
			return err
		}
	}
	if version < 24 {
		if err := migrateAgentExecutionV24(ctx, tx); err != nil {
			return err
		}
	}
	if version < 25 {
		if err := migrateAgentTurnIssueV25(ctx, tx); err != nil {
			return err
		}
	}
	if version < 26 {
		if err := migrateBotNativeToolsV26(ctx, tx); err != nil {
			return err
		}
	}
	if version < 27 {
		if err := migrateUsageReportV27(ctx, tx); err != nil {
			return err
		}
	}
	if version < 28 {
		if err := migrateAgentSessionKindV28(ctx, tx); err != nil {
			return err
		}
	}
	if version < 29 {
		if err := migrateAgentTerminalResumeV29(ctx, tx); err != nil {
			return err
		}
	}
	if version < 30 {
		if err := migrateTestingWorkbenchV30(ctx, tx); err != nil {
			return err
		}
	}
	if version < 31 {
		if err := migrateBotWorktreeV31(ctx, tx); err != nil {
			return err
		}
	}
	if version < 32 {
		if err := migrateReviewCommentsV32(ctx, tx); err != nil {
			return err
		}
	}
	if version < 33 {
		if err := migrateMCPServersV33(ctx, tx); err != nil {
			return err
		}
	}
	if version < 34 {
		if err := migrateMainBotV34(ctx, tx); err != nil {
			return err
		}
	}
	if version < 35 {
		if err := migrateMainBotNameV35(ctx, tx); err != nil {
			return err
		}
	}
	if version < 36 {
		if err := migrateWorkflowV36(ctx, tx); err != nil {
			return err
		}
	}
	if version < 37 {
		if err := migrateFeedbackV37(ctx, tx); err != nil {
			return err
		}
	}
	if version < 38 {
		if err := migrateSkillsV38(ctx, tx); err != nil {
			return err
		}
	}
	if version < 39 {
		if err := migrateMemoryV39(ctx, tx); err != nil {
			return err
		}
	}
	if version < 40 {
		if err := migrateLearningV40(ctx, tx); err != nil {
			return err
		}
	}
	if version < 41 {
		if err := migrateMCPAudit(ctx, tx); err != nil {
			return err
		}
	}
	if version < 42 {
		if err := migrateGrowth(ctx, tx); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("提交 SQLite 初始化: %w", err)
	}
	return nil
}
