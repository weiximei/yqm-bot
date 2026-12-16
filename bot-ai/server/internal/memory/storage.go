package memory

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/space"
)

// Preview 限量统计普通文件，不跟随符号链接、不删除或整理数据库。
func (s *Service) Preview(ctx context.Context) (v Space, err error) {
	v.Root = s.root
	v.At = time.Now().UnixMilli()
	v.Available = space.Free(s.root)
	v.Low = v.Available >= 0 && v.Available < 1<<30
	v.Critical = space.Critical(v.Available)
	if err = s.repo.estimate(ctx, &v); err != nil {
		return
	}
	count := 0
	err = filepath.WalkDir(s.root, func(path string, d fs.DirEntry, e error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		count++
		if count > 10000 {
			v.Partial = true
			return fs.SkipAll
		}
		if e != nil {
			v.Partial = true
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			v.Partial = true
			return nil
		}
		rel, err := filepath.Rel(s.root, path)
		if err != nil {
			v.Partial = true
			return nil
		}
		dir, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
		switch dir {
		case "backups":
			v.Backups += info.Size()
		case "logs":
			v.Logs += info.Size()
		case "cache":
			v.Cache += info.Size()
		case "models":
			v.Models += info.Size()
		default:
			if path == filepath.Join(s.root, "data", "server.sqlite") {
				v.Database = info.Size()
			} else {
				v.Files += info.Size()
			}
		}
		return nil
	})
	return
}

// estimate 只估计正文和二进制载荷，草稿及已绑定附件不得列入可清理量。
func (r repository) estimate(ctx context.Context, v *Space) error {
	read, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	err := r.db.QueryRowContext(read, `SELECT page_size*freelist_count,
(SELECT coalesce(sum(length(cast(statement as blob))+length(cast(title as blob))),0) FROM memories)+(SELECT coalesce(sum(length(cast(payload as blob))),0) FROM memory_versions),
(SELECT coalesce(sum(length(bytes)),0) FROM agent_attachments)+(SELECT coalesce(sum(length(bytes)),0) FROM bot_images)+(SELECT coalesce(sum(length(data)),0) FROM dialogue_attachments),
(SELECT coalesce(sum(length(cast(body as blob))),0) FROM bot_messages)+(SELECT coalesce(sum(length(cast(request as blob))+length(cast(reply as blob))),0) FROM agent_turns)+(SELECT coalesce(sum(length(cast(body as blob))),0) FROM main_bot_turns)
FROM pragma_page_size,pragma_freelist_count`).Scan(&v.Reusable, &v.Memory, &v.Attachments, &v.Chat)
	if err != nil {
		return err
	}
	if err = r.db.QueryRowContext(read, `SELECT count(*),coalesce(sum(n),0) FROM (
 SELECT length(bytes) n FROM bot_images WHERE message_id IS NULL AND create_time<?
 UNION ALL SELECT length(data) FROM dialogue_attachments a WHERE expires>0 AND expires<=? AND NOT EXISTS (SELECT 1 FROM dialogue_message_files f WHERE f.file_id=a.id)
)`, v.At-(24*time.Hour).Milliseconds(), v.At).Scan(&v.Count, &v.Expired); err != nil {
		return err
	}
	available, err := searchAvailable(read, r.db)
	if err != nil || !available {
		return err
	}
	return r.db.QueryRowContext(read, "SELECT coalesce(sum(length(block)),0) FROM memory_search_data").Scan(&v.Index)
}
