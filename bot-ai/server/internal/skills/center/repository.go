package center

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
	"time"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
)

// repository 统一管理发布、绑定和使用记录的短事务。
type repository struct {
	// db 由本机服务持有，随宿主关闭。
	db *sql.DB
}

// encode 仅编码本包不含循环、浮点和任意接口的固定值类型。
func encode(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// find 按稳定身份或兼容别名读取当前发布，不加载包正文。
func (r repository) find(ctx context.Context, id, slug string) (v Item, err error) {
	var meta string
	err = r.db.QueryRowContext(ctx, `SELECT s.id,s.slug,s.current,s.working,s.status='1',v.metadata FROM skill_index s JOIN skill_versions v ON v.id=s.current WHERE s.slug IS NOT NULL AND (s.id=? OR s.slug=?)`, id, slug).Scan(&v.SkillID, &v.Slug, &v.VersionID, &v.working, &v.Enabled, &meta)
	if errors.Is(err, sql.ErrNoRows) {
		return v, skills.ErrMissing
	}
	if err == nil {
		err = json.Unmarshal([]byte(meta), &v.Version)
	}
	return
}

// publish 把版本与当前指针一次提交，任意失败保留原指针。
func (r repository) publish(ctx context.Context, v Item, raw []byte) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UnixMilli()
	id := uuid.NewString()
	if v.SkillID == "" || v.VersionID == "" {
		if v.SkillID == "" {
			v.SkillID = uuid.NewString()
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO skill_index(id,slug,current,working,status,create_time,update_time) VALUES(?,?,?,?,'1',?,?)`, v.SkillID, v.Slug, id, v.working, now, now)
	} else {
		var res sql.Result
		res, err = tx.ExecContext(ctx, `UPDATE skill_index SET current=?,working=?,update_time=? WHERE id=? AND current=? AND slug=?`, id, v.working, now, v.SkillID, v.VersionID, v.Slug)
		if err == nil {
			if n, _ := res.RowsAffected(); n != 1 {
				return skills.ErrStale
			}
		}
	}
	if err != nil {
		return err
	}
	v.VersionID = id
	_, err = tx.ExecContext(ctx, `INSERT INTO skill_versions(id,skill_id,digest,metadata,bundle,order_num,create_time,update_time) VALUES(?,?,?,?,?,(SELECT count(*)+1 FROM skill_versions WHERE skill_id=?),?,?)`, id, v.SkillID, v.Digest, encode(v.Version), raw, v.SkillID, now, now)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// versions 只列出指定技能已提交的清单。
func (r repository) versions(ctx context.Context, id string) ([]Version, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT metadata FROM skill_versions WHERE skill_id=? ORDER BY order_num DESC", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Version{}
	for rows.Next() {
		var meta string
		var v Version
		if err := rows.Scan(&meta); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(meta), &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// load 强制联合核对版本与技能，防止跨技能嫁接。
func (r repository) load(ctx context.Context, id, version string) (v Version, raw []byte, err error) {
	var meta string
	err = r.db.QueryRowContext(ctx, "SELECT metadata,bundle FROM skill_versions WHERE skill_id=? AND id=?", id, version).Scan(&meta, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		err = skills.ErrMissing
	}
	if err == nil {
		err = json.Unmarshal([]byte(meta), &v)
	}
	return
}

// change 条件停用、启用或释放别名，不删除历史版本。
func (r repository) change(ctx context.Context, v Item, remove bool) error {
	res, err := r.db.ExecContext(ctx, `UPDATE skill_index SET slug=CASE WHEN ? THEN NULL ELSE slug END,status=CASE WHEN ? THEN '1' ELSE '0' END,update_time=? WHERE id=? AND current=? AND slug IS NOT NULL`, remove, v.Enabled && !remove, time.Now().UnixMilli(), v.SkillID, v.VersionID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return skills.ErrStale
	}
	return nil
}

// bindings 读取本机用户所有作用域及并发修订。
func (r repository) bindings(ctx context.Context) ([]Policy, error) { return readPolicies(ctx, r.db) }

// readPolicies 可在业务受理事务内读取同一时点的策略。
func readPolicies(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]Policy, error) {
	// 已删除身份仅保留历史，不能阻止同一作用域下其他技能的下一次编辑。
	rows, err := q.QueryContext(ctx, `SELECT json_set(p.rules,'$.rules',json((
		SELECT json_group_array(json(entry.value)) FROM json_each(p.rules, '$.rules') entry
		JOIN skill_index s ON s.id = json_extract(entry.value,'$.skillId') AND s.slug IS NOT NULL
	))),p.revision FROM skill_policies p ORDER BY p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Policy{}
	for rows.Next() {
		var rules, revision string
		var p Policy
		if err := rows.Scan(&rules, &revision); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(rules), &p); err != nil {
			return nil, err
		}
		p.Revision = revision
		if p.Rules == nil {
			p.Rules = []Rule{}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// save 只替换用户实际看到的作用域版本。
func (r repository) save(ctx context.Context, p Policy) error {
	now := time.Now().UnixMilli()
	res, err := r.db.ExecContext(ctx, `INSERT INTO skill_policies(id,rules,revision,create_time,update_time) SELECT ?,?,?,?,? WHERE ?='' OR EXISTS(SELECT 1 FROM skill_policies WHERE id=?) ON CONFLICT(id) DO UPDATE SET rules=excluded.rules,revision=excluded.revision,update_time=excluded.update_time WHERE skill_policies.revision=?`, p.Scope, encode(p), uuid.NewString(), now, now, p.Revision, p.Scope, p.Revision)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return skills.ErrStale
	}
	return nil
}

// Register 把技能选择和真实轮次放入同一受理事务，同一轮次与成员不能重复登记。
//
// err := center.Register(ctx, tx, attempt)
func Register(ctx context.Context, tx *sql.Tx, a *Attempt) error {
	if a == nil {
		return nil
	}
	u := a.Use
	// 首轮允许服务端新建会话，已有会话不允许改派。新 Agent 只继承项目和连接。
	t := a.expected
	if t.Owner != "" && (t.Workspace != u.Target.Workspace || t.Connection != u.Target.Connection || t.Member != u.Target.Member || t.Agent != u.Target.Agent || !t.Agent && t.Owner != u.Target.Owner || t.Owner == u.Target.Owner && t.Conversation != "" && t.Conversation != u.Target.Conversation) {
		return skills.ErrStale
	}
	// 事务内仅核对索引和已发布元数据，不能调用文件、连接或模型。
	var meta string
	if err := tx.QueryRowContext(ctx, `SELECT v.metadata FROM skill_versions v JOIN skill_index s ON s.id=v.skill_id WHERE s.status='1' AND s.slug IS NOT NULL AND v.skill_id=? AND v.id=?`, u.Ref.SkillID, u.Ref.VersionID).Scan(&meta); err != nil {
		return skills.ErrStale
	}
	var v Version
	if json.Unmarshal([]byte(meta), &v) != nil {
		return skills.ErrStale
	}
	if a.TextOnly {
		if v.Requires.MCP != "" || v.Requires.Runtime != "" {
			return skills.ErrInput
		}
		for _, file := range v.Files {
			if !file.Directory && file.Path != skills.MainFile {
				return skills.ErrInput
			}
		}
	}
	rules, err := readPolicies(ctx, tx)
	if err != nil {
		return err
	}
	rule, _ := effective(u.Ref.SkillID, scopes(u.Target), rules)
	if rule.Mode == Deny || rule.VersionID != "" && rule.VersionID != u.Ref.VersionID {
		return skills.ErrInput
	}
	now := time.Now().UnixMilli()
	res, err := tx.ExecContext(ctx, `INSERT INTO skill_invocations(id,turn,skill_id,target,reference,phase,feedback,create_time,update_time) VALUES(?,?,?,?,?,?,'',?,?) ON CONFLICT(id) DO NOTHING`, u.ID, u.Turn, u.Ref.SkillID, encode(u.Target), encode(u.Ref), Selected, now, now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return skills.ErrStale
	}
	return nil
}

// phase 终态不接受重连或晚到事件改写。
func (r repository) phase(ctx context.Context, id string, next Phase) error {
	before := Selected
	if next == Delivered || next == Unknown {
		before = Prepared
	}
	res, err := r.db.ExecContext(ctx, `UPDATE skill_invocations SET phase=?,update_time=? WHERE id=? AND phase=?`, next, time.Now().UnixMilli(), id, before)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return skills.ErrStale
	}
	return nil
}

// recover 将关机前未结算的交付保守标为未知。
func (r repository) recover(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, "UPDATE skill_invocations SET phase=?,update_time=? WHERE phase IN (?,?)", Unknown, time.Now().UnixMilli(), Selected, Prepared)
	return err
}

// uses 读取最近记录或按原轮次查找固定引用。
func (r repository) uses(ctx context.Context, turn string) ([]Use, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,turn,target,reference,phase,feedback,create_time FROM skill_invocations WHERE ?='' OR turn=? ORDER BY create_time DESC LIMIT 200`, turn, turn)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Use{}
	for rows.Next() {
		var u Use
		var t, f string
		if err := rows.Scan(&u.ID, &u.Turn, &t, &f, &u.Phase, &u.Feedback, &u.Time); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(t), &u.Target) != nil || json.Unmarshal([]byte(f), &u.Ref) != nil {
			return nil, skills.ErrInput
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// rate 评价只属于实际交付的调用，重复选择同值不增加统计。
func (r repository) rate(ctx context.Context, id string, f Feedback) error {
	res, err := r.db.ExecContext(ctx, "UPDATE skill_invocations SET feedback=?,update_time=? WHERE id=? AND phase=?", f, time.Now().UnixMilli(), id, Delivered)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return skills.ErrMissing
	}
	return nil
}

// corrected 查出有用户反例的版本，未经复核不再自动预选。
func (r repository) corrected(ctx context.Context) (map[string]bool, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT DISTINCT json_extract(reference,'$.versionId') FROM skill_invocations WHERE feedback=?", Corrected)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}

// dependencies 只读列出引用稳定身份的版本及真正绑定该版本的默认范围。
func (r repository) dependencies(ctx context.Context, id, alias string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT i.slug, v.id,coalesce((
 SELECT group_concat(p.id, '、') FROM skill_policies p,json_each(p.rules,'$.rules') rule
 WHERE json_extract(rule.value,'$.skillId')=i.id AND json_extract(rule.value,'$.mode')=?
 AND coalesce(nullif(json_extract(rule.value,'$.versionId'),''),i.current)=v.id),'')
 FROM skill_versions v JOIN skill_index i ON v.skill_id=i.id WHERE i.slug IS NOT NULL AND json_extract(v.metadata,'$.requires.mcp') IN (?,?) ORDER BY i.slug,v.order_num DESC`, Default, id, alias)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var slug, version, scopes string
		if err = rows.Scan(&slug, &version, &scopes); err != nil {
			return nil, err
		}
		line := slug + " · " + version
		if scopes != "" {
			line += " · 默认绑定 " + scopes
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

// requiredTools 预览只取依赖元数据，避免把每位成员的整个归档加载到内存。
func (r repository) requiredTools(ctx context.Context, ref contract.Ref) (Dependencies, error) {
	var meta string
	err := r.db.QueryRowContext(ctx, "SELECT metadata FROM skill_versions WHERE skill_id=? AND id=?", ref.SkillID, ref.VersionID).Scan(&meta)
	if errors.Is(err, sql.ErrNoRows) {
		return Dependencies{}, skills.ErrMissing
	}
	var v Version
	if err == nil {
		err = json.Unmarshal([]byte(meta), &v)
	}
	return v.Requires, err
}

// BindTemplate 在新 Bot 的创建事务内登记默认版本策略，不授予任何工具调用权。
// 例如 err := center.BindTemplate(ctx, tx, botID, skillID)，失败时调用方回滚创建。
func BindTemplate(ctx context.Context, tx *sql.Tx, botID, skillID string) error {
	p := Policy{Scope: "bot:" + botID, Rules: []Rule{{SkillID: skillID, Mode: Default}}}
	now := time.Now().UnixMilli()
	res, err := tx.ExecContext(ctx, `INSERT INTO skill_policies(id,rules,revision,create_time,update_time)
 SELECT ?,?,?,?,? FROM skill_index WHERE id=? AND slug LIKE 'builtin:%'`, p.Scope, encode(p), uuid.NewString(), now, now, skillID)
	if err != nil {
		return err
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return skills.ErrMissing
	}
	return nil
}
