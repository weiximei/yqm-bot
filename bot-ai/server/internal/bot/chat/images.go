package chat

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
)

const (
	// MaxBotImageBytes 限制单张上传图片的原始大小。
	MaxBotImageBytes = 2 << 20
	// botMessageImages 限制一轮最多附带三张图片。
	botMessageImages = 3
)

// StageImage 为指定 Bot 保存待发送图片。同一身份和同一内容允许重试。
func (chat *ChatService) StageImage(ctx context.Context, botID, id, name string, data []byte) (bot.ChatImage, error) {
	item, err := inspectImage(id, name, data)
	if err != nil {
		return bot.ChatImage{}, err
	}
	err = chat.repository.write(ctx, func(tx chatTransaction) error {
		if _, err := loadChatProfile(ctx, tx.sql, botID); err != nil {
			return err
		}
		now := time.Now()
		if _, err := tx.sql.ExecContext(ctx, `DELETE FROM bot_images WHERE bot_id=? AND message_id IS NULL AND create_time<?`,
			botID, now.Add(-24*time.Hour).UnixMilli()); err != nil {
			return err
		}
		var exists, matching bool
		if err := tx.sql.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM bot_images WHERE id=?),EXISTS(
			SELECT 1 FROM bot_images WHERE id=? AND bot_id=? AND name=? AND media_type=? AND bytes=? AND del_flag='0')`,
			id, id, botID, item.Name, item.MediaType, data).Scan(&exists, &matching); err != nil {
			return err
		}
		if matching {
			return nil
		}
		var waiting int
		if err := tx.sql.QueryRowContext(ctx, `SELECT count(*) FROM bot_images WHERE bot_id=? AND message_id IS NULL`, botID).Scan(&waiting); err != nil {
			return err
		}
		if exists || waiting >= 24 {
			return fmt.Errorf("%w: 待发送图片已达上限，或上传标识已被使用", bot.ErrInput)
		}
		_, err := tx.sql.ExecContext(ctx, `INSERT INTO bot_images(id,bot_id,name,media_type,bytes,create_time,update_time) VALUES(?,?,?,?,?,?,?)`,
			id, botID, item.Name, item.MediaType, data, now.UnixMilli(), now.UnixMilli())
		return err
	})
	return item, err
}

// inspectImage 校验格式、体量及实际图片头，下载名只保留可见的基础名称。
func inspectImage(id, name string, data []byte) (bot.ChatImage, error) {
	kind := http.DetectContentType(data)
	if !conversation.ValidID(id) || len(data) == 0 || len(data) > MaxBotImageBytes ||
		(kind != "image/png" && kind != "image/jpeg" && kind != "image/gif") {
		return bot.ChatImage{}, fmt.Errorf("%w: 请选择不超过 2 MB 的 PNG、JPEG 或 GIF 图片", bot.ErrInput)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 12_000_000 {
		return bot.ChatImage{}, fmt.Errorf("%w: 图片损坏或尺寸过大", bot.ErrInput)
	}
	name = strings.TrimSpace(strings.Map(func(ch rune) rune {
		if unicode.IsControl(ch) || unicode.Is(unicode.Cf, ch) {
			return -1
		}
		return ch
	}, path.Base(strings.ReplaceAll(name, "\\", "/"))))
	if name == "" || name == "." || name == "/" {
		name = "图片"
	}
	chars := []rune(name)
	return bot.ChatImage{ID: id, Name: string(chars[:min(120, len(chars))]), MediaType: kind, Size: len(data)}, nil
}

// DiscardImage 删除尚未绑定的图片；已随消息发送的附件继续属于历史。
func (chat *ChatService) DiscardImage(ctx context.Context, botID, id string) error {
	_, err := chat.repository.db.ExecContext(ctx, `DELETE FROM bot_images WHERE id=? AND bot_id=? AND message_id IS NULL`, id, botID)
	return err
}

// ReadImage 只返回当前可见 Bot 下已经随历史消息发送的原图。
func (chat *ChatService) ReadImage(ctx context.Context, botID, id string) (bot.ChatImage, []byte, error) {
	item := bot.ChatImage{ID: id}
	var data []byte
	err := chat.repository.db.QueryRowContext(ctx, `SELECT a.name,a.media_type,a.bytes FROM bot_images a
		JOIN bot_messages m ON m.id=a.message_id AND m.del_flag='0'
		JOIN bot_conversations c ON c.id=m.conversation_id AND c.bot_id=a.bot_id AND c.del_flag='0'
		JOIN bots b ON b.id=a.bot_id AND b.del_flag='0'
		WHERE a.id=? AND a.bot_id=? AND a.del_flag='0'`, id, botID).Scan(&item.Name, &item.MediaType, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return bot.ChatImage{}, nil, bot.ErrMissing
	}
	item.Size = len(data)
	return item, data, err
}

// chatImages 按显式选择加载待发送图片，或复用本次重处理原消息已绑定的图片。
func (tx chatTransaction) chatImages(ctx context.Context, botID string, ids []string, sourceID string) ([]ai.ImageInput, error) {
	if sourceID != "" {
		rows, err := tx.sql.QueryContext(ctx, `SELECT media_type,bytes FROM bot_images WHERE bot_id=? AND message_id=? AND del_flag='0' ORDER BY position LIMIT ?`,
			botID, sourceID, botMessageImages)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var images []ai.ImageInput
		for rows.Next() {
			var img ai.ImageInput
			if err := rows.Scan(&img.MediaType, &img.Data); err != nil {
				return nil, err
			}
			images = append(images, img)
		}
		return images, rows.Err()
	}
	images := make([]ai.ImageInput, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !conversation.ValidID(id) || seen[id] {
			return nil, fmt.Errorf("%w: 图片附件重复或无效", bot.ErrInput)
		}
		seen[id] = true
		var img ai.ImageInput
		err := tx.sql.QueryRowContext(ctx, `SELECT media_type,bytes FROM bot_images WHERE bot_id=? AND id=? AND message_id IS NULL AND del_flag='0'`,
			botID, id).Scan(&img.MediaType, &img.Data)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: 图片未上传完成，请重试或移除图片", bot.ErrInput)
		}
		if err != nil {
			return nil, err
		}
		images = append(images, img)
	}
	return images, nil
}
