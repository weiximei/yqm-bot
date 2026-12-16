package memory

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// Service 复用单用户资料库和已解析的模型运行时，禁止从 HTTP 指定所属用户。
type Service struct {
	// growthLocks 限制同服务同项目同时汇总一次，完成或取消后释放。
	growthLocks sync.Map
	// worker 合并后台调度信号。
	worker worker
	// repo 持有同一份本地数据库。
	repo repository
	// root 是宿主校验过的用户数据根。
	root string
	// runtime 按真实配置解析可授权连接。
	runtime *aiprofile.Runtime
}

// New 在服务启动时装配，不额外打开数据库或扫描历史。
func New(db *sql.DB, root string, runtime *aiprofile.Runtime) *Service {
	return &Service{worker: make(worker, 1), repo: repository{db: db}, root: root, runtime: runtime}
}

// repository 通过同一连接池访问当前资料。
type repository struct {
	// db 生命周期由宿主管理。
	db *sql.DB
}

// digest 生成不可逆请求摘要或范围身份。
func digest(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// personal 是当前单用户数据库内唯一的资料身份，与可修改的昵称无关。
const personal = "user:local"

// mainSession 是主 Bot 的固定会话。
const mainSession = "session:main"

// projectKey 防止相同登记身份重新指向别的项目时错误继承。
func projectKey(id, root string) string { return "workspace:" + id + ":" + digest(root) }

// botKey 将群记忆绑定到实际成员集合，私聊与群不混用。
func botKey(id string, kind bot.Kind, members string) string {
	if kind == bot.KindGroup {
		return "group:" + id + ":" + digest(members)
	}
	return "bot:" + id
}

// sessionKey 将群会话一并绑定成员指纹。
func sessionKey(id, owner string) string { return "session:bot:" + digest([]string{id, owner}) }

// catalog 返回本机可管理的对象，排除已删除会话和原生终端。
func catalog(ctx context.Context, q storage.RowsQuerier) ([]Scope, error) {
	scopes := []Scope{{personal, "个人通用", Personal}, {mainSession, "主 Bot", Session}}
	ws, err := storage.ReadWorkspaces(ctx, q)
	if err != nil {
		return nil, err
	}
	for _, w := range ws {
		scopes = append(scopes, Scope{projectKey(w.ID, w.Root), "项目 · " + w.Name, Project})
	}
	rows, err := q.QueryContext(ctx, `SELECT b.id,b.name,b.kind,b.members,coalesce(c.id,''),coalesce(c.ordinal,0) FROM bots b LEFT JOIN bot_conversations c ON c.bot_id=b.id AND c.del_flag='0' WHERE b.del_flag='0' ORDER BY b.name,b.id,c.ordinal`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var last string
	for rows.Next() {
		var id, name, members, sid string
		var k bot.Kind
		var n int
		if err := rows.Scan(&id, &name, &k, &members, &sid, &n); err != nil {
			return nil, err
		}
		owner := botKey(id, k, members)
		if id != last {
			label, kind := "Bot · ", Private
			if k == bot.KindGroup {
				label, kind = "群聊 · ", Shared
			}
			scopes = append(scopes, Scope{owner, label + name, kind})
			last = id
		}
		if sid != "" {
			scopes = append(scopes, Scope{sessionKey(sid, owner), fmt.Sprintf("会话 · %s #%d", name, n+1), Session})
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	agents, err := q.QueryContext(ctx, "SELECT id,title FROM agent_sessions WHERE kind=? AND archived_at=0 AND del_flag='0' ORDER BY update_time DESC", conversation.AgentSessionChat)
	if err != nil {
		return nil, err
	}
	defer agents.Close()
	for agents.Next() {
		var id, title string
		if err := agents.Scan(&id, &title); err != nil {
			return nil, err
		}
		scopes = append(scopes, Scope{"session:agent:" + id, "Agent · " + title + " · " + id[:min(6, len(id))], Session})
	}
	return scopes, agents.Err()
}

// checkScope 在当前事务内核验可见性，不接受浏览器拼接的任意授权键。
func checkScope(ctx context.Context, q storage.RowsQuerier, key string) error {
	items, err := catalog(ctx, q)
	if err != nil {
		return err
	}
	for _, v := range items {
		if key == v.ID {
			return nil
		}
	}
	return ErrMissing
}

// connectionKey 用稳定连接和修订绑定授权，配置变化后需要重新确认。
func connectionKey(id string, revision int64) string { return fmt.Sprintf("%s@%d", id, revision) }

// connections 只公开可执行连接的身份与名称。
func (s *Service) connections(ctx context.Context) ([]Option, error) {
	out := []Option{}
	if s.runtime == nil {
		return out, nil
	}
	items, err := s.runtime.Available(ctx, s.repo.db, ai.AccessConfigured)
	if err != nil {
		return nil, err
	}
	for _, v := range items {
		id, label := v.ID, v.Name
		if id == "" {
			id = string(v.Provider)
			label = strings.ToUpper(id)
		}
		out = append(out, Option{connectionKey(id, v.Revision), label})
	}
	return out, nil
}

// Overview 读取本机目标与授权，不返回任何历史内容。
func (s *Service) Overview(ctx context.Context) (out Overview, err error) {
	if out.Indexed, err = searchAvailable(ctx, s.repo.db); err != nil {
		return
	}
	if out.Connections, err = s.connections(ctx); err != nil {
		return
	}
	if out.Scopes, err = catalog(ctx, s.repo.db); err != nil {
		return
	}
	out.Policy, err = policy(ctx, s.repo.db)
	// 旧授权属于历史修订，不能阻止用户在配置变化后关闭读取或进入临时模式。
	out.Policy.Connections = slices.DeleteFunc(out.Policy.Connections, func(id string) bool {
		return !slices.ContainsFunc(out.Connections, func(o Option) bool { return id == o.ID })
	})
	return
}

// policy 未配置时拒绝外发，解码失败向上报告。
func policy(ctx context.Context, q storage.RowQuerier) (p Policy, err error) {
	p.Connections = []string{}
	p.Muted = []string{}
	var raw string
	err = q.QueryRowContext(ctx, "SELECT payload FROM memory_policies WHERE id=?", personal).Scan(&raw)
	if err == sql.ErrNoRows {
		return p, nil
	}
	if err != nil {
		return
	}
	err = json.Unmarshal([]byte(raw), &p)
	if p.Muted == nil {
		p.Muted = []string{}
	}
	return
}
