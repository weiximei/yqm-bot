package memory

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/consolidation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/extraction"
)

// collectChecks 在批次提交事务内归并工具回执，独立于生成模型与人工 Skill 审核。
func collectChecks(ctx context.Context, tx *sql.Tx, b *batch, at int64) error {
	// 先记下整批正反例，再为每个检查结算一次，避免同批较晚的失败留下错误采纳版本。
	checks := make(map[consolidation.Check]Review)
	for _, e := range b.data {
		if e.At <= b.plan.AdoptSince || e.Text == "" || extraction.Temporary(e.Text) {
			continue
		}
		receipts, err := checkReceipts(ctx, tx, e.Origin)
		if err != nil {
			return err
		}
		for check, passed := range receipts {
			if passed && e.Failed {
				continue
			}
			b.Checks++
			v := Review{ID: digest([]any{b.scope, check, e.Origin}), Kind: extraction.Experience, Check: check, At: at, Version: 1, Job: b.ID, State: Verified, Origins: []string{e.Origin}, Condition: check.Topic(), Steps: string(check)}
			v.Statement = "工具回执确认成功 · " + string(check)
			if !passed {
				v.State = Disputed
				v.Failed = true
				v.Statement = "检查失败，等待核对 · " + string(check)
			}
			if err = putReview(ctx, tx, b.scope, v, ""); err != nil {
				return err
			}
			if checks[check].State != Disputed {
				checks[check] = v
			}
		}
	}
	for _, v := range checks {
		if err := reconcileCheck(ctx, tx, b.scope, v, b.plan.AdoptSince); err != nil {
			return err
		}
	}
	return nil
}

// reconcileCheck 每个项目与检查只有一份采纳记录。暂停、手动接管及遗忘后不自动重建。
func reconcileCheck(ctx context.Context, tx *sql.Tx, scope string, v Review, since int64) error {
	key := digest([]any{scope, AutoSave, v.Check})
	prior, id, err := adoptionRow(ctx, tx, scope, key)
	if err != nil {
		return err
	}
	if prior.State != "" {
		if prior.State == Adopted && v.State == Disputed {
			entry, err := current(ctx, tx, id)
			if err != nil {
				return err
			}
			return pauseAdoption(ctx, tx, entry)
		}
		return nil
	}
	if v.State != Verified {
		return nil
	}
	ids, err := proofIDs(ctx, tx, scope, v.Check, since)
	if err != nil || len(ids) < 2 {
		return err
	}
	var refs []string
	for _, candidate := range ids {
		proof, _, err := adoptionRow(ctx, tx, scope, candidate)
		if err != nil {
			return err
		}
		if len(proof.Origins) != 1 || slices.Contains(refs, proof.Origins[0]) {
			continue
		}
		ref := proof.Origins[0]
		ok, err := proofValid(ctx, tx, scope, ref, v.Check)
		if err != nil {
			return err
		}
		if ok {
			refs = append(refs, ref)
		}
		if len(refs) == 2 {
			break
		}
	}
	if len(refs) != 2 {
		return nil
	}
	title := v.Check.Topic() + " · " + string(v.Check)
	if taken, err := titleTaken(ctx, tx, scope, title); err != nil || taken {
		return err
	}
	statement := "本项目需要" + v.Check.Topic() + "时，可参考 " + string(v.Check) + " 的退出结果。以当前配置、授权及本次实际结果为准。"
	entry, err := transition(ctx, tx, "", Change{Action: Create, Scope: scope, Title: title, Statement: statement})
	if err != nil {
		return err
	}
	entry.Action = AutoSave
	entry.Adoption = key
	entry.Origin = refs[0]
	if err = storeEntry(ctx, tx, entry); err != nil {
		return err
	}
	v.ID = key
	v.State = Adopted
	v.Origins = refs
	v.Statement = statement
	return putReview(ctx, tx, scope, v, entry.ID)
}

// decideCheck 允许用户指出反例，核对后只解除阻塞，不主动恢复已暂停记忆。
func decideCheck(ctx context.Context, tx *sql.Tx, c LearningCommand, v Review, at int64) (Result, error) {
	if len(v.Origins) != 1 {
		return Result{}, ErrConflict
	}
	switch c.Action {
	case Counter:
		if v.State != Verified {
			return Result{}, ErrConflict
		}
		v.State = Disputed
	case ResolveCounter:
		if v.State != Disputed {
			return Result{}, ErrConflict
		}
		v.State = Rejected
		if !v.Failed {
			v.State = Verified
		}
	default:
		return Result{}, ErrInput
	}
	v.At = at
	v.Version++
	if err := putReview(ctx, tx, c.Scope, v, ""); err != nil {
		return Result{}, err
	}
	if v.State == Disputed {
		if err := reconcileCheck(ctx, tx, c.Scope, v, 0); err != nil {
			return Result{}, err
		}
	}
	return Result{v.ID, v.Version}, nil
}

// pauseAdoption 同时保存暂停版本并撤下全文索引，保留可核对的使用历史。
func pauseAdoption(ctx context.Context, tx *sql.Tx, e Entry) error {
	if e.Paused || e.Adoption == "" {
		return nil
	}
	e.Paused = true
	e.Action = AutoPause
	e.Version++
	e.Updated = time.Now().UnixMilli()
	if err := syncAdoption(ctx, tx, &e); err != nil {
		return err
	}
	return storeEntry(ctx, tx, e)
}

// syncAdoption 用户纠正后条目转为人工维护，不再被后续检查结果改写。
func syncAdoption(ctx context.Context, tx *sql.Tx, e *Entry) error {
	if e.Action != Correct && e.Action != Pause && e.Action != AutoPause && e.Action != Resume {
		return nil
	}
	v, id, err := adoptionRow(ctx, tx, e.Scope, e.Adoption)
	if err != nil {
		return err
	}
	if id != e.ID || v.ID == "" {
		return ErrConflict
	}
	switch e.Action {
	case Correct:
		v.State = Archived
		e.Adoption = ""
	case Resume:
		ok, err := validAdoption(ctx, tx, *e)
		if err != nil {
			return err
		}
		if !ok {
			return ErrConflict
		}
		v.State = Adopted
	case Pause, AutoPause:
		v.State = Suspended
	}
	v.Version++
	v.At = e.Updated
	return putReview(ctx, tx, e.Scope, v, id)
}
