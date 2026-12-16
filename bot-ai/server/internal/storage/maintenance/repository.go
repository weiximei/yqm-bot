package maintenance

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// read 未设置时不自动删除或备份。
func read(ctx context.Context, q storage.RowQuerier) (s State, err error) {
	var raw string
	err = q.QueryRowContext(ctx, "SELECT payload,order_num FROM storage_maintenance WHERE id='local'").Scan(&raw, &s.Marker)
	if err == sql.ErrNoRows {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &s)
	}
	return
}

// store 不在数据根外保存任何原始资料。
func store(ctx context.Context, tx *sql.Tx, s State) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	at := time.Now().UnixMilli()
	_, err = tx.ExecContext(ctx, `INSERT INTO storage_maintenance(id,revision,payload,order_num,create_time,update_time) VALUES('local',?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET revision=excluded.revision,payload=excluded.payload,order_num=excluded.order_num,update_time=excluded.update_time`, s.Version, string(raw), s.Marker, at, at)
	return err
}

// watermark 维护自身不触发重复备份，遗忘等删除通过操作回执计入水位。
func watermark(ctx context.Context, q storage.RowQuerier) (at int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT coalesce(max(t),0) FROM (
SELECT max(update_time) t FROM bot_chat_turns UNION ALL SELECT max(update_time) FROM main_bot_turns UNION ALL SELECT max(update_time) FROM agent_turns UNION ALL SELECT max(update_time) FROM memory_receipts UNION ALL SELECT max(update_time) FROM learning_reviews UNION ALL SELECT max(update_time) FROM workbench_settings)`).Scan(&at)
	return
}

// upload 保存事务内待复核对象的稳定身份及元数据。
type upload struct {
	// Image 区分 Bot 未绑定图片和临时对话上传。
	Image bool
	// ID 库内上传身份。
	ID string
	// Created 创建毫秒。
	Created int64
	// Changed 修改毫秒。
	Changed int64
	// Bytes 二进制载荷字节。
	Bytes int64
}

// preview 仅处理有明确到期定义的两类记录，不检查用户文件、草稿及历史附件。
func preview(ctx context.Context, tx *sql.Tx, p State, now time.Time) (v Preview, items []upload, err error) {
	v.State = p
	rows, err := tx.QueryContext(ctx, `SELECT 1,id,create_time,update_time,length(bytes) FROM bot_images WHERE message_id IS NULL AND create_time<?
UNION ALL SELECT 0,id,create_time,update_time,length(data) FROM dialogue_attachments a WHERE expires>0 AND expires<=? AND NOT EXISTS(SELECT 1 FROM dialogue_message_files f WHERE f.file_id=a.id) ORDER BY 3,2 LIMIT 100`, now.Add(-24*time.Hour).UnixMilli(), now.UnixMilli())
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item upload
		if err = rows.Scan(&item.Image, &item.ID, &item.Created, &item.Changed, &item.Bytes); err != nil {
			return
		}
		items = append(items, item)
		v.Bytes += item.Bytes
	}
	v.Count = len(items)
	raw, err := json.Marshal(items)
	if err != nil {
		return
	}
	v.Token = fmt.Sprintf("%x", sha256.Sum256(raw))
	return v, items, rows.Err()
}

// clean 获取写锁后重新生成预览；整个小批次失败或取消均回滚。
func clean(ctx context.Context, tx *sql.Tx, p *State, token string, now time.Time) error {
	view, items, err := preview(ctx, tx, *p, now)
	if err != nil {
		return err
	}
	if token != "" && token != view.Token {
		return ErrChanged
	}
	for _, item := range items {
		query := "DELETE FROM dialogue_attachments WHERE id=? AND expires>0 AND expires<=? AND NOT EXISTS(SELECT 1 FROM dialogue_message_files WHERE file_id=?)"
		args := []any{item.ID, now.UnixMilli(), item.ID}
		if item.Image {
			query = "DELETE FROM bot_images WHERE id=? AND message_id IS NULL AND create_time<?"
			args = []any{item.ID, now.Add(-24 * time.Hour).UnixMilli()}
		}
		result, e := tx.ExecContext(ctx, query, args...)
		if e != nil {
			return e
		}
		if n, e := result.RowsAffected(); e != nil || n != 1 {
			return ErrChanged
		}
	}
	p.Cleaned = now.Format(time.DateOnly)
	p.Removed = len(items)
	return nil
}
