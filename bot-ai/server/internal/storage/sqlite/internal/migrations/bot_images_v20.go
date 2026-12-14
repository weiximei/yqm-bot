package migrations

import (
	"context"
	"database/sql"
	"fmt"
)

// botImageV20 保存已上传的受控图片，提交成功后绑定到公开用户消息。
type botImageV20 struct {
	// ID 为上传幂等身份，时间使用 Unix 毫秒。
	HistoryFieldsV4
	// BotID 限制一份图片的归属。
	BotID string `gorm:"type:text;not null;index:bot_image_owner"`
	// MessageID 受理消息后写入，待发送图片为空。
	MessageID *string `gorm:"type:text;index:bot_image_message"`
	// Position 保存用户本次提交的图片顺序，第一张为 0。
	Position int `gorm:"type:integer;not null;default:0"`
	// Name 是展示和下载使用的基础文件名。
	Name string `gorm:"type:text;not null"`
	// MediaType 是从文件头确认的格式。
	MediaType string `gorm:"type:text;not null"`
	// Bytes 保存按上传上限校验的原始图片。
	Bytes []byte `gorm:"type:blob;not null"`
}

// TableName 固定本机图片附属表。
func (botImageV20) TableName() string { return "bot_images" }

// migrateBotImagesV20 增加独立图片存储，历史文本文件继续按原正文读回。
func migrateBotImagesV20(ctx context.Context, tx *sql.Tx) error {
	if err := migrateModel(ctx, tx, &botImageV20{}); err != nil {
		return fmt.Errorf("迁移 Bot 图片附件: %w", err)
	}
	_, err := tx.ExecContext(ctx, "PRAGMA user_version = 20")
	return err
}
