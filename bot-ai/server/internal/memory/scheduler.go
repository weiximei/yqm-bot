package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai/adapter"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/extraction"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/maintenance"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/space"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"

	"github.com/google/uuid"
)

// worker 只合并唤醒信号，实际状态及授权以数据库为准。
type worker chan struct{}

// signal 通知执行器复查，避免前台等待后台模型。
func (w worker) signal() {
	select {
	case w <- struct{}{}:
	default:
	}
}

// StartLearning 启动一个可取消的本机执行器。关闭连接池前必须等待返回的停止函数。
//
//	stop := svc.StartLearning(ctx)
//	defer stop()
func (s *Service) StartLearning(parent context.Context) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(time.Second)
		var nextMaintenance time.Time
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			case <-s.worker:
			}
			now := time.Now()
			worked, err := s.step(ctx, now)
			if !worked && err == nil && now.After(nextMaintenance) {
				nextMaintenance = now.Add(15 * time.Minute)
				var ready bool
				err = storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
					var e error
					ready, e = idle(ctx, tx, now)
					return e
				})
				if err == nil && ready {
					run, end := context.WithTimeout(ctx, 2*time.Minute)
					err = s.Maintenance().Run(run, now)
					end()
				}
			}
			if err != nil && ctx.Err() == nil {
				log.Print("本地知识整理暂未完成，将按作业状态恢复")
			}
			if worked && err == nil {
				timer.Reset(time.Second)
			} else {
				timer.Reset(time.Minute)
			}
		}
	}()
	return func() { cancel(); <-done }
}

// batch 将策略与唯一租约绑定，证据只在内存暂存。
type batch struct {
	// Job 展示批次统计。
	Job
	// scope 授权范围。
	scope string
	// lease 当前领取令牌。
	lease string
	// plan 领取时策略。
	plan LearningPlan
	// data 有序来源。
	data []evidence
}

// idle 包含等待用户的前台任务。自动整理还需连续两分钟没有活跃任务。
func idle(ctx context.Context, tx *sql.Tx, now time.Time) (bool, error) {
	var busy bool
	cut := now.Add(-2 * time.Minute).UnixMilli()
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM bot_chat_turns WHERE update_time>? OR (state=? AND deadline>?))
OR EXISTS(SELECT 1 FROM agent_turns WHERE update_time>? OR (state=? AND deadline>?))
OR EXISTS(SELECT 1 FROM main_bot_turns WHERE update_time>? OR phase IN (?,?,?))`, cut, conversation.TurnRunning, now.UnixMilli(), cut, conversation.TurnRunning, now.UnixMilli(), cut, task.Running, task.Waiting, task.Queued).Scan(&busy)
	return !busy, err
}

// schedule 按到期顺序轮转，休眠期间错过的窗口合并处理，过期外发不能自动重做。
func schedule(ctx context.Context, tx *sql.Tx, now time.Time) error {
	at := now.UnixMilli()
	if _, err := tx.ExecContext(ctx, `UPDATE learning_jobs SET status=CASE WHEN bytes>0 THEN ? ELSE ? END,lease='' WHERE status=? AND due<=?`, NeedsReview, RetryWait, Running, at); err != nil {
		return err
	}
	var scope string
	err := tx.QueryRowContext(ctx, `SELECT id FROM learning_plans WHERE due>0 AND due<=? ORDER BY due,id LIMIT 1`, at).Scan(&scope)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	ready, err := idle(ctx, tx, now)
	if err != nil || !ready {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE learning_plans SET due=? WHERE id=?", now.Add(15*time.Minute).UnixMilli(), scope); err != nil {
		return err
	}
	p, err := learningAccess(ctx, tx, scope)
	if errors.Is(err, ErrMissing) || errors.Is(err, ErrTemporary) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = rollup(ctx, tx, scope, now); err != nil {
		return err
	}
	data, err := inputs(ctx, tx, scope, 0, at, "")
	if err != nil || len(data) == 0 {
		return err
	}
	_, err = enqueue(ctx, tx, scope, p.Version, 0, at)
	if errors.Is(err, ErrConflict) {
		return nil
	}
	return err
}

// claim 固定证据窗口并获得九十秒租约，不在事务内运行模型。
func (r repository) claim(ctx context.Context, now time.Time) (b batch, err error) {
	err = storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		if err := schedule(ctx, tx, now); err != nil {
			return err
		}
		var raw string
		var revision int
		err := tx.QueryRowContext(ctx, `SELECT scope,payload,revision FROM learning_jobs WHERE status IN (?,?) AND due<=? ORDER BY due,id LIMIT 1`, Queued, RetryWait, now.UnixMilli()).Scan(&b.scope, &raw, &revision)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		if err = json.Unmarshal([]byte(raw), &b.Job); err != nil {
			return err
		}
		b.plan, err = learningAccess(ctx, tx, b.scope)
		if errors.Is(err, ErrMissing) || errors.Is(err, ErrTemporary) || err == nil && revision != b.plan.Version {
			b.ID = ""
			return invalidate(ctx, tx, b.scope)
		}
		if err != nil {
			return err
		}
		b.data, err = inputs(ctx, tx, b.scope, b.Since, b.At, "")
		if err != nil {
			return err
		}
		b.lease = uuid.NewString()
		b.Attempts++
		b.State = Running
		_, err = tx.ExecContext(ctx, `UPDATE learning_jobs SET lease=?,status=?,payload=?,due=? WHERE id=?`, b.lease, b.State, encoded(b.Job), now.Add(90*time.Second).UnixMilli(), b.ID)
		return err
	})
	return
}

// valid 重验策略、原文、终态、范围和租约，拒绝取消后的结果。
func (b *batch) valid(ctx context.Context, tx *sql.Tx, now time.Time) error {
	var ok bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM learning_jobs WHERE id=? AND lease=? AND status=? AND due>?)", b.ID, b.lease, Running, now.UnixMilli()).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrConflict
	}
	p, err := learningAccess(ctx, tx, b.scope)
	if err != nil {
		return err
	}
	data, err := inputs(ctx, tx, b.scope, b.Since, b.At, "")
	if err != nil {
		return err
	}
	if b.plan != p || digest(data) != digest(b.data) {
		return ErrConflict
	}
	return nil
}

// learningModel 仅允许指定修订的隔离 ACP 适配器，不回退默认账号。
func (s *Service) learningModel(ctx context.Context, tx *sql.Tx, p LearningPlan) (ai.Model, error) {
	id, _, ok := strings.Cut(p.Connection, "@")
	if !ok || id == "" || s.runtime == nil {
		return nil, ErrInput
	}
	v, err := s.runtime.Resolve(ctx, tx, aiprofile.ParseSelection(id), ai.AccessRestricted)
	if err != nil || connectionKey(id, v.Revision) != p.Connection {
		return nil, ErrInput
	}
	return adapter.ExpressionModel(v.Model, p.Model)
}

// reserve 先提交今日预算再调用；进程崩溃后仍保留尝试凭据。
func (s *Service) reserve(ctx context.Context, b *batch, size int) (model ai.Model, err error) {
	now := time.Now()
	err = storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
		if err := b.valid(ctx, tx, now); err != nil {
			return err
		}
		calls, used, e := budget(ctx, tx, now)
		if e != nil {
			return e
		}
		if calls >= b.plan.Limit || used+size > b.plan.Bytes {
			b.Note = "当日预算不足，仅本地规则"
			return nil
		}
		model, e = s.learningModel(ctx, tx, b.plan)
		if e != nil {
			b.Note = "受限连接不可用，仅本地规则"
			return nil
		}
		return reserveBudget(ctx, tx, b, now, size)
	})
	if err == nil && model != nil {
		b.Bytes = size
	}
	return
}

// infer 前台优先。用户取消、撤权或停止服务时终止流并等待实际退出。
func (s *Service) infer(ctx context.Context, b *batch, texts []string) (map[int]extraction.Finding, error) {
	call, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if s.runtime == nil {
		b.Note = "没有受限连接，仅本地规则"
		return nil, nil
	}
	release, ok := s.runtime.Budget().TryFeedback(cancel)
	if !ok {
		b.Note = "前台占用模型，仅本地规则"
		return nil, nil
	}
	defer release()
	prompt := extraction.Prompt(texts)
	m, err := s.reserve(call, b, len(encoded(prompt)))
	if err != nil || m == nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(500 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-call.Done():
				return
			case <-tick.C:
			}
			if !s.repo.ownsLease(call, b) {
				cancel()
				return
			}
		}
	}()
	out, usage, err := extraction.Infer(call, m, prompt, len(texts))
	cancel()
	<-done
	b.Usage = usage
	if err != nil {
		if errors.Is(err, ai.ErrToolProtocol) {
			b.Note = "模型结果无效，仅本地规则"
			return nil, nil
		}
		b.Note = "调用结果不明，请核对用量"
		b.State = NeedsReview
	}
	return out, nil
}

// step 每次只处理一批，推理结束重新进入短事务校验。
func (s *Service) step(ctx context.Context, now time.Time) (bool, error) {
	if space.Critical(space.Free(s.root)) {
		return false, ErrSpace
	}
	b, err := s.repo.claim(ctx, now)
	if err != nil || b.ID == "" {
		return false, err
	}
	texts := make([]string, len(b.data))
	anyText := false
	for i, e := range b.data {
		if e.Text != "" && !extraction.Temporary(e.Text) {
			texts[i] = e.Text
			anyText = true
		}
	}
	rules := extraction.Rules(texts)
	for i, e := range b.data {
		if e.Failed && texts[i] != "" {
			rules[i] = extraction.Finding{Index: i, Kind: extraction.Episode, Statement: "本次请求未完成，需核对失败条件和修复结果：" + texts[i]}
		}
	}
	var semantic map[int]extraction.Finding
	if b.plan.Model != "" && anyText {
		semantic, err = s.infer(ctx, &b, texts)
	}
	if err == nil {
		err = s.commitBatch(ctx, &b, rules, semantic)
	}
	if err != nil && ctx.Err() == nil {
		b.Added, b.Merged, b.Skipped = 0, 0, 0
		switch {
		case b.Bytes > 0:
			b.State = NeedsReview
		case errors.Is(err, ErrConflict) || errors.Is(err, ErrMissing) || errors.Is(err, ErrTemporary):
			b.State = Cancelled
		case b.Attempts >= 4:
			b.State = Failed
		default:
			b.State = RetryWait
		}
		due := time.Now()
		if b.State == RetryWait {
			due = due.Add([]time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}[b.Attempts-1])
		}
		err = errors.Join(err, s.repo.settle(ctx, &b, due))
	}
	return true, err
}

// settle 旧租约绝不能覆盖其他执行器或已取消作业。
func (r repository) settle(ctx context.Context, b *batch, due time.Time) error {
	_, err := r.db.ExecContext(ctx, "UPDATE learning_jobs SET status=?,payload=?,lease='',due=?,update_time=? WHERE id=? AND lease=?", b.State, encoded(b.Job), due.UnixMilli(), time.Now().UnixMilli(), b.ID, b.lease)
	return err
}

// commitBatch 候选、进度、后续分批与最终状态共同提交。
func (s *Service) commitBatch(ctx context.Context, b *batch, rules, semantic map[int]extraction.Finding) error {
	now := time.Now()
	return storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
		if err := b.valid(ctx, tx, now); err != nil {
			return err
		}
		if b.Bytes > 0 {
			if _, err := s.learningModel(ctx, tx, b.plan); err != nil {
				return ErrConflict
			}
		}
		for i, e := range b.data {
			f := rules[i]
			byModel := false
			if item, ok := semantic[i]; ok && !e.Failed && e.Text != "" && !extraction.Temporary(e.Text) {
				f = item
				byModel = true
			}
			if err := mergeFinding(ctx, tx, b.scope, e, f, byModel, &b.Job, now.UnixMilli()); err != nil {
				return err
			}
		}
		if b.plan.AutoAdopt && b.plan.AdoptSince > 0 {
			if err := collectChecks(ctx, tx, b, now.UnixMilli()); err != nil {
				return err
			}
		}
		if b.State == Running {
			b.State = Succeeded
		}
		if err := finishJob(ctx, tx, b, now); err != nil {
			return err
		}
		if b.Since > 0 && len(b.data) == 20 && b.State == Succeeded {
			next, err := inputs(ctx, tx, b.scope, b.Since, b.At, "")
			if err != nil {
				return err
			}
			if len(next) > 0 {
				_, err = enqueue(ctx, tx, b.scope, b.plan.Version, b.Since, b.At)
				return err
			}
		}
		return nil
	})
}

// Maintenance 复用本机数据库及根目录，独立保管清理与备份授权。
//
//	preview, err := svc.Maintenance().View(ctx)
func (s *Service) Maintenance() maintenance.Service { return maintenance.New(s.repo.db, s.root) }

// MaintenanceChange 暴露工作台可提交的维护开关及预览令牌，不接收用户路径。
type MaintenanceChange = maintenance.Change

// ErrMaintenanceChanged 通知管理端重新预览，旧范围不可继续清理。
var ErrMaintenanceChanged = maintenance.ErrChanged
