package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// HistoryFieldsV4 固定会话和消息表的公共列。时间单位为 Unix 毫秒。
type HistoryFieldsV4 struct {
	// ID 是稳定记录主键。会话沿用 Desktop ID，消息由会话与原消息身份派生。
	ID string `gorm:"type:text;primaryKey;not null"`
	// Revision 保留乐观锁版本，导入的只读历史默认为 NULL。
	Revision *string
	// CreateBy 是已知创建者 ID，来源未赋值时为 NULL。
	CreateBy *string
	// CreateTime 是创建时间，来源无时刻时使用可确认的归属时间。
	CreateTime int64 `gorm:"not null"`
	// UpdateBy 是已知修改者 ID，来源未赋值时为 NULL。
	UpdateBy *string
	// UpdateTime 是最后活动或更新时刻，来源无更新时沿用创建时间。
	UpdateTime int64 `gorm:"not null"`
	// DelFlag 为 '0' 时可见（默认），为 '1' 时已软删除。
	DelFlag string `gorm:"type:text;not null;default:'0';check:del_flag IN ('0','1')"`
	// Status 保留启停标记，默认 '0'，'1' 表示启用。
	Status string `gorm:"type:text;not null;default:'0';check:status IN ('0','1')"`
	// TenantID 是本地租户 ID，默认 '000000'。
	TenantID string `gorm:"type:text;not null;default:'000000'"`
	// OrderNum 是通用排序字段，默认 0。历史顺序由专用字段保存。
	OrderNum int64 `gorm:"not null;default:0"`
	// Remark 是可选备注，原记录未提供时为 NULL。
	Remark *string
}

// botConversationV4 保存稳定会话及与已导入 Bot 的归属。
type botConversationV4 struct {
	HistoryFieldsV4
	// BotID 是已经接续的独立助手或群聊 ID。
	BotID string `gorm:"type:text;not null;uniqueIndex:bot_conversation_owner_ordinal,priority:1"`
	// Ordinal 是 Desktop 会话顺序，从 0 开始。
	Ordinal int64 `gorm:"not null;check:conversation_ordinal,ordinal>=0;uniqueIndex:bot_conversation_owner_ordinal,priority:2"`
	// ConfigurationVersion 是旧会话关联的原配置版本，仅作历史引用。
	ConfigurationVersion int64 `gorm:"not null"`
	// Active 表示 Desktop 最后打开的会话，API 用作默认选择。
	Active bool `gorm:"type:integer;not null;default:0"`
	// MessageCount 是去重后实际导入的消息数量，空会话默认 0。
	MessageCount int64 `gorm:"not null;default:0"`
}

// TableName 固定 Bot 会话表名。
func (botConversationV4) TableName() string { return "bot_conversations" }

// botMessageV4 保存导入后可分页读取的正文与发言人快照。
type botMessageV4 struct {
	HistoryFieldsV4
	// ConversationID 是消息所属会话，外键保护归属。
	ConversationID string `gorm:"type:text;not null;uniqueIndex:bot_message_sequence,priority:1"`
	// Conversation 声明消息到会话的数据库外键。
	Conversation botConversationV4 `gorm:"foreignKey:ConversationID;references:ID;constraint:OnDelete:RESTRICT"`
	// Sequence 是去重后固定的展示顺序，从 1 开始，也是前页游标。
	Sequence int64 `gorm:"not null;check:message_sequence,sequence>0;uniqueIndex:bot_message_sequence,priority:2"`
	// Role 是用户、助手或工具正文。
	Role string `gorm:"type:text;not null;check:message_role,role IN ('user','assistant','tool')"`
	// Speaker 是历史发言人显示名，未知为空串。
	Speaker string `gorm:"type:text;not null;default:''"`
	// SpeakerAvatar 是回复时使用的角色头像身份，源库未提供时为空串。
	SpeakerAvatar string `gorm:"type:text;not null;default:''"`
	// Body 是原始文本，显示时保持换行及空格。
	Body string `gorm:"type:text;not null"`
	// SentAt 是已知的消息 Unix 毫秒时刻，旧正文时间未知时为 NULL。
	SentAt *int64
}

// TableName 固定会话消息表名。
func (botMessageV4) TableName() string { return "bot_messages" }

// migrateBotHistory 使用 GORM 建立会话及消息，再在同一事务升级版本。
func migrateBotHistory(ctx context.Context, tx *sql.Tx) error {
	for _, model := range []any{&botConversationV4{}, &botMessageV4{}} {
		if err := migrateModel(ctx, tx, model); err != nil {
			return fmt.Errorf("迁移 Bot 历史表: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "PRAGMA user_version = 4"); err != nil {
		return fmt.Errorf("记录历史表版本: %w", err)
	}
	return nil
}
