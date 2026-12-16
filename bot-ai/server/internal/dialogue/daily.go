package dialogue

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// DailyNote 主对话主动交流的来源说明，仅保存公开引用。
type DailyNote struct {
	// Why 选题说明。
	Why string `json:"why"`
	// Source 原始用户消息 ID，无则空。
	Source string `json:"source"`
	// URL 用户关注的公开资料链接，可空。
	URL string `json:"url"`
}

// PublishDaily 在调用方的投递事务中追加无任务消息，失败由调用方整体回滚。
//
// err := dialogue.PublishDaily(ctx, tx, id, body, note)
func PublishDaily(ctx context.Context, tx *sql.Tx, id, text string, note DailyNote) error {
	w := Writer{tx: tx, ctx: ctx, now: time.Now().UnixMilli()}
	return w.Add(Message{ID: id, Scope: Main, Text: text, Kind: Finding, Proactive: &note}, nil)
}

// dailyMessage 限定主会话及真实投递记录，临时模式与不可见来源禁止再提供。
func dailyMessage(ctx context.Context, q rowReader, id string) (Message, error) {
	return load[Message](ctx, q, `SELECT m.payload FROM dialogue_messages m JOIN main_bot_daily_deliveries d ON d.message=m.id
 WHERE m.scope=? AND m.id=? AND m.del_flag='0' AND NOT EXISTS(SELECT 1 FROM memory_policies p WHERE json_extract(p.payload,'$.temporary') OR EXISTS (SELECT 1 FROM json_each(p.payload,'$.muted') WHERE value='session:main'))
 AND (json_extract(m.payload,'$.proactive.source')='' OR EXISTS(SELECT 1 FROM learning_sources s JOIN main_bot_turns t ON s.origin='main:'||t.id WHERE s.scope='session:main' AND t.id=json_extract(m.payload,'$.proactive.source') AND t.del_flag='0' AND s.del_flag='0'))`, Main, id)
}

// DailyContext 返回已核对引用的原气泡，供规划前重新确认。
func (r Repository) DailyContext(ctx context.Context, id string) (string, error) {
	m, err := dailyMessage(ctx, r.db, id)
	return m.Text, err
}

// AnswerDaily 用户真实回复才清零连续未答数，明确结束后不再推荐。与本轮受理同事务。
func (w *Writer) AnswerDaily(id, text string) error {
	m, err := dailyMessage(w.ctx, w.tx, id)
	if err != nil {
		return err
	}
	if m.Proactive == nil {
		return task.ErrConflict
	}
	if m.Proactive.Source == "" {
		return nil
	}
	closed := false
	for _, term := range []string{"已解决", "解决了", "不用跟进", "不再跟进", "别再问", "已完成"} {
		if strings.Contains(text, term) {
			closed = true
		}
	}
	_, err = w.tx.ExecContext(w.ctx, `UPDATE main_bot_followups SET payload=json_set(payload,'$.count',0,'$.closed',json(CASE WHEN ? OR json_extract(payload,'$.closed') THEN 'true' ELSE 'false' END)),update_time=? WHERE id=?`, closed, w.now, m.Proactive.Source)
	return err
}
