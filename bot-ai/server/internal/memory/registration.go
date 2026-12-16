package memory

import (
	"context"
	"database/sql"
	"slices"
	"strings"
)

// RegisterSource 在原始输入事务中仅登记范围、引用和摘要。终态由整理器复核。
// 未开启自动整理的引用只能通过用户指定日期回填。派发镜像和临时聊天不登记。
//
//	err := memory.RegisterSource(ctx, tx, target, input.Text, now)
func RegisterSource(ctx context.Context, tx *sql.Tx, t Target, text string, now int64) error {
	if t.Disabled || strings.TrimSpace(text) == "" || strings.HasPrefix(strings.TrimSpace(text), "/") || strings.HasPrefix(strings.TrimSpace(text), "$") {
		return nil
	}
	p, err := policy(ctx, tx)
	if err != nil || p.Temporary {
		return nil
	}
	keys, err := allowed(ctx, tx, t)
	if err != nil {
		return nil
	} // 无法核实项目时仍允许普通对话。
	origin := "bot:" + t.Turn
	if t.Agent {
		origin = "agent:" + t.Turn
	} else if t.Main {
		origin = "main:" + t.Turn
	}
	for _, key := range keys {
		// 个人学习只接受主对话，项目及私聊不向个人范围复制。
		if key == personal && !t.Main || slices.Contains(p.Muted, key) {
			continue
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO learning_sources(id,scope,origin,fingerprint,automatic,processed,review_id,create_time,update_time)
VALUES(?,?,?,?,EXISTS(SELECT 1 FROM learning_plans WHERE id=? AND due>0),0,'',?,?) ON CONFLICT(id) DO NOTHING`, digest([]string{key, origin}), key, origin, digest(text), key, now, now); err != nil {
			return err
		}
	}
	return nil
}
