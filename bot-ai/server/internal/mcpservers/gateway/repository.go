// Package gateway 管理工作台本轮许可、交互确认和调用流水。进程退出不恢复许可。
// 例如 g := gateway.New(db)，启动时调用 g.Recover(ctx)，结束轮次时取消 Open 的上下文。
package gateway

import (
	"context"
	"database/sql"
	"encoding/json"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/mcpservers/policy"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"github.com/google/uuid"
	"time"
)

// Phase 是独立的调用或交付状态。
type Phase string

const (
	// Selected 已选择，尚未交付。
	Selected Phase = "selected"
	// Offered 已交给 ACP，不能证明已调用。
	Offered Phase = "offered"
	// Pending 待校验或确认。
	Pending Phase = "pending"
	// Denied 未通过授权。
	Denied Phase = "denied"
	// Running 已登记转发。
	Running Phase = "running"
	// Succeeded 上游明确成功。
	Succeeded Phase = "succeeded"
	// Failed 明确失败。
	Failed Phase = "failed"
	// Cancelled 发出前已取消。
	Cancelled Phase = "cancelled"
	// Unknown 发出后失联，禁止重放。
	Unknown Phase = "unknown"
)

// Record 仅保存公开身份，创建和完成时间由数据库提供。
type Record struct {
	// Revoked 表示原修订已失效，已发出调用仍按真实结果展示。
	Revoked bool `json:"revoked"`
	policy.Item
	// Target 是实际执行者。
	Target contract.Target `json:"target"`
	// Turn 是步骤或消息 ID。
	Turn string `json:"turn"`
	// Attempt 每次准备独立生成。
	Attempt string `json:"attempt"`
	// Name 为当时服务名。
	Name string `json:"name"`
	// ID 是单次交付或调用 ID。
	ID string `json:"id"`
	// Phase 为最后持久化阶段。
	Phase Phase `json:"phase"`
	// Created 为创建时间，毫秒。
	Created int64 `json:"created"`
	// Updated 为最近变化时间，毫秒。
	Updated int64 `json:"updated"`
}

// repository 是代理流水的唯一 SQLite 边界。
type repository struct {
	// db 由启动入口管理。
	db *sql.DB
}

// Register 在轮次事务中锁定选择，不保存凭据。
func Register(ctx context.Context, tx *sql.Tx, turn string, t contract.Target, sel *policy.Selection) error {
	if sel == nil {
		return nil
	}
	for _, i := range sel.Items {
		if i.Member == t.Member {
			if i.Binding != policy.Binding(t) {
				return ErrRefused
			}
			if err := insert(ctx, tx, Record{Item: i, Target: t, Turn: turn, ID: uuid.NewString(), Phase: Selected}); err != nil {
				return err
			}
		}
	}
	return nil
}

// insert 在所属事务或独立连接登记记录。
func insert(ctx context.Context, q interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, r Record) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	_, err = q.ExecContext(ctx, "INSERT INTO mcp_audit(id,turn,server,phase,payload,create_time,update_time) VALUES(?,?,?,?,?,?,?)", r.ID, r.Turn, r.Server, r.Phase, string(raw), now, now)
	return err
}

// advance 只允许从预期阶段结算，迟到的回执不能覆盖终态。
func (r repository) advance(ctx context.Context, id string, from, to Phase) error {
	res, err := r.db.ExecContext(ctx, "UPDATE mcp_audit SET phase=?,update_time=? WHERE id=? AND phase=?", to, time.Now().UnixMilli(), id, from)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return sql.ErrNoRows
	}
	return err
}

// recover 将断电前的未决操作按转发边界结算。
func (r repository) recover(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, "UPDATE mcp_audit SET phase=CASE WHEN phase=? THEN ? ELSE ? END, update_time=? WHERE phase IN (?,?)", Running, Unknown, Cancelled, time.Now().UnixMilli(), Running, Pending)
	return err
}

// Calls 按本机资源和游标读取最近五十条记录，禁止无条件遍历。
func (s *Service) Calls(ctx context.Context, turn, server, cursor string) ([]Record, error) {
	out := []Record{}
	if turn == "" && server == "" {
		return out, nil
	}
	return s.repo.calls(ctx, turn, server, cursor)
}

// calls 通过原轮次与业务主体联合核对归属，禁止已删除会话继续公开记录。
func (r repository) calls(ctx context.Context, turn, server, cursor string) ([]Record, error) {
	out := []Record{}
	rows, err := r.db.QueryContext(ctx, `SELECT a.payload,a.phase,a.create_time,a.update_time,
 NOT EXISTS(SELECT 1 FROM mcp_servers s WHERE s.id=a.server AND s.status='1' AND s.revision=CAST(json_extract(a.payload,'$.revision') AS TEXT)
 AND json_extract(s.check_json,'$.state')='available')
 FROM mcp_audit a WHERE (?='' OR a.turn=?) AND (?='' OR a.server=?)
 AND (?='' OR a.rowid<(SELECT rowid FROM mcp_audit WHERE id=?))
 AND (EXISTS(SELECT 1 FROM bot_chat_turns t JOIN bot_conversations c ON c.id=t.conversation_id JOIN bots b ON b.id=c.bot_id
 WHERE t.id=a.turn AND b.id=json_extract(a.payload,'$.target.ownerId') AND c.id=json_extract(a.payload,'$.target.conversationId')
 AND t.del_flag='0' AND c.del_flag='0' AND b.del_flag='0' AND coalesce(json_extract(a.payload,'$.target.agent'),0)=0)
 OR EXISTS(SELECT 1 FROM agent_turns t JOIN agent_sessions s ON s.id=t.session_id
 WHERE t.id=a.turn AND s.id=json_extract(a.payload,'$.target.ownerId') AND json_extract(a.payload,'$.target.agent')=1
 AND t.del_flag='0' AND s.del_flag='0'))
 ORDER BY a.rowid DESC LIMIT 50`, turn, turn, server, server, cursor, cursor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		var revoked bool
		var p Phase
		var c, u int64
		var v Record
		if err = rows.Scan(&raw, &p, &c, &u, &revoked); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, err
		}
		v.Phase, v.Created, v.Updated, v.Revoked = p, c, u, revoked
		out = append(out, v)
	}
	return out, rows.Err()
}
