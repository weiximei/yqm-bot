package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// nativeRunV13 是既有回复记录新增的可验证原生会话地址。
type nativeRunV13 struct {
	// NativeID 是工具确认持久化的会话标识，空串无可续接地址。
	NativeID string `gorm:"column:native_id;not null;default:''"`
	// NativeScope 是确认地址时的工作台范围和配置身份摘要，空串代表旧记录。
	NativeScope string `gorm:"column:native_scope;not null;default:''"`
	// NativeInputs JSON 数组保存本轮已确认的用户追加，旧记录为空数组。
	NativeInputs string `gorm:"column:native_inputs;not null;default:'[]'"`
}

// nativeBotReplyV13 将原生地址绑定到群聊中的单个回复者。
type nativeBotReplyV13 struct {
	Native nativeRunV13 `gorm:"embedded"`
}

// TableName 沿用已有的 Bot 回复表。
func (nativeBotReplyV13) TableName() string { return "bot_chat_replies" }

// nativeAgentTurnV13 将原生地址绑定到独立 Agent 轮次。
type nativeAgentTurnV13 struct {
	Native nativeRunV13 `gorm:"embedded"`
}

// TableName 沿用已有的 Agent 轮次表。
func (nativeAgentTurnV13) TableName() string { return "agent_turns" }

// migrateNativeRunsV13 保存原生续接字段并保留旧轮次的空地址。
func migrateNativeRunsV13(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&nativeBotReplyV13{}, &nativeAgentTurnV13{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移原生会话地址: %w", err)
		}
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 13")
	return err
}
