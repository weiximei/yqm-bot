package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/consolidation"
)

// checkReceipts 只投影已公开的执行元数据，不复制命令日志或附件正文。
// 仅按已登记且复核过的原始轮次查找，Bot 限首个实际回复，不合并群成员。
func checkReceipts(ctx context.Context, tx *sql.Tx, origin string) (map[consolidation.Check]bool, error) {
	kind, id, _ := strings.Cut(origin, ":")
	var source string
	switch kind {
	case "agent":
		source = "SELECT execution_records FROM agent_turns WHERE id=? AND del_flag='0'"
	case "bot":
		source = "SELECT r.execution_records FROM bot_chat_turns t JOIN bot_chat_replies r ON r.id=t.assistant_id AND r.turn_id=t.id WHERE t.id=? AND r.del_flag='0' AND t.del_flag='0'"
	default:
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT json_extract(value,'$.id'),json_extract(value,'$.title'),json_extract(value,'$.state'),json_extract(value,'$.exitCode'),coalesce(json_extract(value,'$.exitSignal'),'')
FROM json_each((`+source+`)) WHERE json_extract(value,'$.kind')=? AND json_extract(value,'$.operation')=? AND json_type(value,'$.id')='text' AND json_type(value,'$.title')='text' AND json_type(value,'$.state')='text' AND coalesce(json_type(value,'$.exitCode'),'integer')='integer' LIMIT ?`, id, ai.ExecutionTool, ai.ExecutionRun, conversation.MaxExecutionRecords+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []ai.ExecutionRecord
	for rows.Next() {
		r := ai.ExecutionRecord{Kind: ai.ExecutionTool, Operation: ai.ExecutionRun}
		if err = rows.Scan(&r.ID, &r.Title, &r.State, &r.ExitCode, &r.ExitSignal); err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	if err = rows.Err(); err != nil || len(records) > conversation.MaxExecutionRecords {
		return nil, err
	}
	return consolidation.Receipts(records), nil
}

// adoptionRow 只供事务内管理关联，读取原文和对外展示仍需 readReview。
func adoptionRow(ctx context.Context, tx *sql.Tx, scope, id string) (v Review, memoryID string, err error) {
	var raw string
	var state ReviewState
	err = tx.QueryRowContext(ctx, "SELECT payload,memory_id,status FROM learning_reviews WHERE id=? AND scope=?", id, scope).Scan(&raw, &memoryID, &state)
	if err == sql.ErrNoRows {
		return Review{}, "", nil
	}
	if err != nil {
		return
	}
	if err = json.Unmarshal([]byte(raw), &v); err == nil {
		v.State = state
	}
	return
}

// proofIDs 使用原始轮次去重。未解决的失败不因后来成功或反例来源归档而消失。
func proofIDs(ctx context.Context, tx *sql.Tx, scope string, check consolidation.Check, since int64) ([]string, error) {
	var blocked bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM learning_reviews WHERE scope=? AND status=? AND json_extract(payload,'$.check')=?)`, scope, Disputed, check).Scan(&blocked); err != nil || blocked {
		return nil, err
	}
	return reviewIDs(ctx, tx, `SELECT r.id FROM learning_reviews r JOIN learning_sources s ON s.scope=r.scope AND s.origin=json_extract(r.payload,'$.origins[0]')
WHERE r.scope=? AND r.status=? AND json_extract(r.payload,'$.check')=? AND s.create_time>? ORDER BY s.create_time DESC,r.id LIMIT 20`, scope, Verified, check, since)
}

// proofValid 校验当前可见性、原始摘要和真实退出状态，防止旧摘要替代底层证据。
func proofValid(ctx context.Context, tx *sql.Tx, scope, ref string, check consolidation.Check) (bool, error) {
	proof, _, err := adoptionRow(ctx, tx, scope, digest([]any{scope, check, ref}))
	if err != nil || proof.State != Verified || proof.Check != check || len(proof.Origins) != 1 || proof.Origins[0] != ref {
		return false, err
	}
	items, err := inputs(ctx, tx, scope, 0, 0, ref)
	if err != nil || len(items) != 1 || items[0].Text == "" || items[0].Failed {
		return false, err
	}
	receipts, err := checkReceipts(ctx, tx, ref)
	return receipts[check], err
}

// validAdoption 提供和恢复时复核两份独立回执，读取授权由上层另行校验。
func validAdoption(ctx context.Context, tx *sql.Tx, e Entry) (bool, error) {
	v, id, err := adoptionRow(ctx, tx, e.Scope, e.Adoption)
	if err != nil || id != e.ID || v.Check.Topic() == "" || len(v.Origins) != 2 || v.Origins[0] == v.Origins[1] || v.State != Adopted && v.State != Suspended {
		return false, err
	}
	var enabled bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM learning_plans WHERE id=? AND json_extract(payload,'$.autoAdopt')=1)
AND NOT EXISTS(SELECT 1 FROM learning_reviews WHERE scope=? AND status=? AND json_extract(payload,'$.check')=?)`, e.Scope, e.Scope, Disputed, v.Check).Scan(&enabled)
	if err != nil || !enabled {
		return false, err
	}
	for _, ref := range v.Origins {
		if ok, err := proofValid(ctx, tx, e.Scope, ref, v.Check); err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// pauseProject 关闭授权时同事务停用全部仍受管理的自动条目。
func pauseProject(ctx context.Context, tx *sql.Tx, scope string) error {
	ids, err := reviewIDs(ctx, tx, "SELECT memory_id FROM learning_reviews WHERE scope=? AND status=?", scope, Adopted)
	if err != nil {
		return err
	}
	for _, id := range ids {
		e, err := current(ctx, tx, id)
		if err != nil {
			return err
		}
		if err = pauseAdoption(ctx, tx, e); err != nil {
			return err
		}
	}
	return nil
}

// titleTaken 复用记忆同名约束，冲突时保留用户条目与待查证据。
func titleTaken(ctx context.Context, tx *sql.Tx, scope, title string) (bool, error) {
	var taken bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM memories WHERE scope=? AND title=? COLLATE NOCASE)", scope, title).Scan(&taken)
	return taken, err
}
