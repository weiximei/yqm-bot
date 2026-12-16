package memory

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/extraction"
)

// rollup 维护每日到期与周度复查水位，按授权和证据重新核对。
func rollup(ctx context.Context, tx *sql.Tx, scope string, now time.Time) error {
	var lastDay string
	var audit int64
	if err := tx.QueryRowContext(ctx, "SELECT last_day,audit FROM learning_plans WHERE id=?", scope).Scan(&lastDay, &audit); err != nil {
		return err
	}
	day := now.Format(time.DateOnly)
	if day > lastDay {
		// 仅清除待确认且到期的普通候选；反例和人工核验记录不参与到期清理。
		if _, err := tx.ExecContext(ctx, `UPDATE learning_reviews SET payload='{}',status=?,revision=revision+1 WHERE id IN (SELECT id FROM learning_reviews WHERE scope=? AND status=? AND update_time<? ORDER BY update_time LIMIT 100)`, Rejected, scope, Pending, now.AddDate(0, 0, -30).UnixMilli()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE learning_plans SET last_day=? WHERE id=?", day, scope); err != nil {
			return err
		}
	}
	if audit > now.UnixMilli() {
		return nil
	}
	// 分页检查原始来源，未决反例不因旧来源失效被当作成功。
	ids, err := reviewIDs(ctx, tx, `SELECT id FROM learning_reviews WHERE scope=? AND status<>? AND order_num<=? ORDER BY order_num,id LIMIT 100`, scope, Rejected, now.UnixMilli())
	if err != nil {
		return err
	}
	next := now.AddDate(0, 0, 7).UnixMilli()
	for _, id := range ids {
		v, err := readReview(ctx, tx, scope, id)
		if errors.Is(err, ErrMissing) {
			_, err = tx.ExecContext(ctx, "UPDATE learning_reviews SET payload='{}',status=?,revision=revision+1 WHERE id=? AND status IN (?,?)", Rejected, id, Pending, Verified)
		} else if err == nil && v.State == Verified && v.Check == "" {
			err = propose(ctx, tx, scope, v, now.UnixMilli())
		}
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE learning_reviews SET order_num=? WHERE id=?", next, id); err != nil {
			return err
		}
	}
	if len(ids) == 100 {
		next = now.Add(time.Minute * 15).UnixMilli()
	}
	_, err = tx.ExecContext(ctx, "UPDATE learning_plans SET audit=? WHERE id=?", next, scope)
	return err
}

// reports 从原始证据按记录日和周汇总，不以当前候选分页或审核日期替代，避免重复计数。
func reports(ctx context.Context, tx *sql.Tx, scope string) ([]Summary, error) {
	// 每次执行可能提供多种检查回执。先按原始任务聚合，再与普通候选联结。
	query := `WITH checks AS (
SELECT json_extract(payload,'$.origins[0]') origin,sum(status=?) successes,sum(status=?) negatives
FROM learning_reviews WHERE scope=? AND status IN (?,?) AND json_extract(payload,'$.check') IS NOT NULL GROUP BY origin),
visible AS (SELECT s.day,s.week,nullif(s.review_id,'') review_id,r.status state,coalesce(a.state,t.state,h.phase) outcome,
coalesce(k.successes,0) successes,coalesce(k.negatives,0) negatives` +
		sourceTables + " LEFT JOIN checks k ON k.origin=s.origin " + sourceFilter + ` AND s.processed=1 AND s.day<>'' AND (k.origin IS NOT NULL OR (s.review_id<>'' AND r.status<>? AND json_extract(r.payload,'$.kind')<>?))),
periods AS (SELECT day window,* FROM visible UNION ALL SELECT week window,* FROM visible)
SELECT window,count(*),count(DISTINCT CASE WHEN state=? THEN review_id END),sum(coalesce(state=?,0)+successes),sum(coalesce(state=?,0)+negatives),sum(outcome=?),count(review_id)-count(DISTINCT review_id) FROM periods GROUP BY window ORDER BY max(day) DESC,window LIMIT 45`
	args := append([]any{Verified, Disputed, scope, Verified, Disputed}, sourceArgsForLearning(scope)...)
	args = append(args, Rejected, extraction.Procedure, Accepted, Verified, Disputed, conversation.TurnFailed)
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		var v Summary
		if err = rows.Scan(&v.Window, &v.Total, &v.Confirmed, &v.Verified, &v.Negative, &v.Failures, &v.Repeated); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
