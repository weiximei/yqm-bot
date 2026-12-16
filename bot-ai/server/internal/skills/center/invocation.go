package center

import (
	"context"
	"log"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills/contract"
)

// Phase 记录独立交付状态，不代替任务成功或脚本回执。
type Phase string

const (
	// Selected 已登记，尚未准备。
	Selected Phase = "selected"
	// Prepared 已校验完整包。
	Prepared Phase = "prepared"
	// Delivered 收到执行端正文或正常返回。
	Delivered Phase = "delivered"
	// Blocked 准备阶段失败。
	Blocked Phase = "blocked"
	// Cancelled 发送前取消。
	Cancelled Phase = "cancelled"
	// Unknown 发送结果不明，不重放。
	Unknown Phase = "unknown"
)

// Feedback 是用户评价，不是工具执行证明。
type Feedback string

const (
	// Adopted 明确采纳。
	Adopted Feedback = "adopted"
	// Corrected 需要纠正。
	Corrected Feedback = "corrected"
)

// Use 仅记录公开身份与状态，不保存模型输入。
type Use struct {
	// ID 按轮次和成员唯一。
	ID string `json:"id"`
	// Turn 为发起步骤或消息 ID。
	Turn string `json:"turn"`
	// Target 是接收者。
	Target contract.Target `json:"target"`
	// Ref 是实际版本引用。
	Ref contract.Ref `json:"reference"`
	// Phase 是交付阶段。
	Phase Phase `json:"phase"`
	// Feedback 缺省未评价。
	Feedback Feedback `json:"feedback"`
	// Time 是登记时间，Unix 毫秒。
	Time int64 `json:"time"`
}

// Uses 读取本机使用历史，可按轮次筛选。
func (s *Service) Uses(ctx context.Context, turn string) ([]Use, error) {
	return s.repo.uses(ctx, turn)
}

// Rate 拒绝伪造执行证明。
func (s *Service) Rate(ctx context.Context, id string, f Feedback) error {
	if f != Adopted && f != Corrected {
		return skills.ErrInput
	}
	return s.repo.rate(ctx, id, f)
}

// Attempt 由实际接收者独占，调用者必须在模型返回后结算。
type Attempt struct {
	// Use 是本轮锁定引用。
	Use
	// TextOnly 为实际执行通道限制，纯文本不得接收附带文件。
	TextOnly bool
	// service 由受理方装配，结算后清空。
	service *Service
	// expected 是用户确认的接收者，防止等待期间切换项目或连接。
	expected contract.Target
	// ready 表示已经完成发送前检查。
	ready bool
}

// AttemptFor 从已验证的选择生成本轮记录，无选择时返回空。
func (s *Service) AttemptFor(turn string, t contract.Target, selection *contract.Selection) *Attempt {
	if selection == nil {
		return nil
	}
	for i, ref := range selection.Items {
		if ref.MemberID == t.Member {
			var expected contract.Target
			if i < len(selection.Targets) {
				expected = selection.Targets[i]
			}
			return &Attempt{service: s, expected: expected, Use: Use{Turn: turn, ID: turn + ":" + t.Member, Target: t, Ref: ref}}
		}
	}
	return nil
}

// Prepare 从固定快照加载，重验权限与当前连接的依赖，不能退回到新版本。
func (s *Service) Prepare(ctx context.Context, a *Attempt, native bool, servers []string) (string, *skills.ChatBundle, error) {
	if a == nil || a.service != s || a.ready {
		return "", nil, skills.ErrInput
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return "", nil, ctx.Err()
	}
	v, raw, err := s.repo.load(ctx, a.Ref.SkillID, a.Ref.VersionID)
	if err != nil {
		return "", nil, err
	}
	if v.PackageID != "" && (a.Ref.Origin != contract.Builtin || !s.installed(a.Ref.SkillID, v.PackageID)) {
		return "", nil, skills.ErrMissing
	}
	if err = v.Check(); err != nil || v.Requires.MCP != "" && !slices.Contains(servers, v.Requires.Key()) {
		return "", nil, skills.ErrMissing
	}
	b, err := skills.Restore(raw, v.Digest)
	if err != nil {
		return "", nil, err
	}
	if b.HasAssets() && !native {
		return "", nil, skills.ErrInput
	}
	item, err := s.repo.find(ctx, a.Ref.SkillID, "")
	if err != nil || !item.Enabled {
		return "", nil, skills.ErrMissing
	}
	rules, err := s.repo.bindings(ctx)
	if err != nil {
		return "", nil, err
	}
	rule, _ := effective(a.Ref.SkillID, scopes(a.Target), rules)
	if rule.Mode == Deny || rule.VersionID != "" && rule.VersionID != v.VersionID {
		return "", nil, skills.ErrInput
	}
	if err = s.repo.phase(ctx, a.ID, Prepared); err != nil {
		return "", nil, err
	}
	a.ready = true
	return qualified(a.Ref.Origin, strings.TrimPrefix(item.Slug, "builtin:")), b, nil
}

// Finish 在原执行返回后独立结算，传输错误没有证据时不推断已交付。
func (a *Attempt) Finish(ctx context.Context, ok bool) {
	if a == nil || a.service == nil {
		return
	}
	defer func() { a.service = nil }()
	phase := Blocked
	if a.ready {
		phase = Unknown
		if ok {
			phase = Delivered
		}
	} else if ctx.Err() != nil {
		phase = Cancelled
	}
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := a.service.repo.phase(save, a.ID, phase); err != nil {
		log.Printf("Skill 交付结算失败 %s: %v", a.ID, err)
	}
}
