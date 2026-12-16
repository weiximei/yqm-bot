package memory

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/consolidation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/extraction"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/space"
)

// Learning 读取授权范围的进度、候选和复盘，window 为空查全部，指定本地日或 ISO 周时按原始任务筛选。
func (s *Service) Learning(ctx context.Context, scope string, since, after int64, window string) (LearningView, error) {
	if since < 0 || after < 0 || len(window) > 10 {
		return LearningView{}, ErrInput
	}
	return s.repo.learning(ctx, scope, since, after, window)
}

// Learn 统一幂等、范围及版本控制，作业的实际执行与 HTTP 生命周期解耦。
func (s *Service) Learn(ctx context.Context, c LearningCommand) (r Result, err error) {
	now := time.Now()
	if !conversation.ValidID(c.RequestID) || c.Scope == "" || c.Since < 0 || c.Since > now.UnixMilli() {
		return r, ErrInput
	}
	if space.Critical(space.Free(s.root)) && c.Action != StopJob && c.Action != Reject && c.Action != SetPlan {
		return r, ErrSpace
	}
	err = storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
		p, e := learningAccess(ctx, tx, c.Scope)
		if e != nil {
			return e
		}
		hash := digest(c)
		prior, found, e := replay(ctx, tx, c.RequestID, hash, Configure)
		if e != nil {
			return e
		}
		if found {
			r = prior
			return nil
		}
		at := now.UnixMilli()
		switch c.Action {
		case SetPlan:
			if p.Version != c.Version {
				return ErrConflict
			}
			next := c.Plan
			next.AdoptSince = 0
			if next.AutoAdopt {
				if !strings.HasPrefix(c.Scope, "workspace:") {
					return ErrInput
				}
				next.AdoptSince = p.AdoptSince
				if !p.AutoAdopt || next.AdoptSince <= 0 {
					next.AdoptSince = at
				}
			} else if p.AutoAdopt {
				if e = pauseProject(ctx, tx, c.Scope); e != nil {
					return e
				}
			}
			if next.Limit < 1 || next.Limit > 50 || next.Bytes < 1024 || next.Bytes > 1048576 || (next.Model == "") != (next.Connection == "") || next.Model != "" && !ai.ValidModelID(ai.ModeACP, next.Model) {
				return ErrInput
			}
			if next.Model != "" {
				if _, e = s.learningModel(ctx, tx, next); e != nil {
					return ErrInput
				}
			}
			next.Version = p.Version + 1
			due := int64(0)
			if next.Automatic {
				due = now.Add(15 * time.Minute).UnixMilli()
			}
			e = configureLearning(ctx, tx, c.Scope, next, due, at)
			r = Result{c.Scope, next.Version}
		case Organize:
			if p.Version != c.Version {
				return ErrConflict
			}
			batch, readErr := inputs(ctx, tx, c.Scope, c.Since, at, "")
			if readErr != nil {
				return readErr
			}
			if len(batch) == 0 {
				return ErrConflict
			}
			r.ID, e = enqueue(ctx, tx, c.Scope, p.Version, c.Since, at)
		case StopJob, Acknowledge:
			states := []JobState{Queued, RetryWait, Running}
			if c.Action == Acknowledge {
				states = []JobState{NeedsReview, NeedsReview, NeedsReview}
			}
			e = stopLearningJob(ctx, tx, c, states, at)
			r.ID = c.ID
		default:
			r, e = decide(ctx, tx, c, at)
		}
		if e != nil {
			return e
		}
		return receipt(ctx, tx, c.RequestID, hash, r)
	})
	if err == nil {
		s.worker.signal()
	}
	return
}

// decide 只接受当前版本，确认与写入记忆原子完成。核验流程需要人工提供条件和步骤。
func decide(ctx context.Context, tx *sql.Tx, c LearningCommand, at int64) (Result, error) {
	v, err := readReview(ctx, tx, c.Scope, c.ID)
	if err != nil {
		return Result{}, err
	}
	if v.Version != c.Version {
		return Result{}, ErrConflict
	}
	if v.Check != "" {
		return decideCheck(ctx, tx, c, v, at)
	}
	v.Version++
	v.At = at
	memoryID := ""
	switch c.Action {
	case Accept:
		if v.State != Pending || v.Kind == extraction.Procedure {
			return Result{}, ErrConflict
		}
		entry, err := transition(ctx, tx, "", Change{Action: Create, Scope: c.Scope, Title: c.Title, Statement: c.Statement})
		if err != nil {
			return Result{}, err
		}
		entry.Origin = v.Origins[0]
		if err = storeEntry(ctx, tx, entry); err != nil {
			return Result{}, err
		}
		v.State = Accepted
		memoryID = entry.ID
	case Reject:
		if v.State != Pending {
			return Result{}, ErrConflict
		}
		v.State = Rejected
	case ArchiveDraft:
		if v.Kind != extraction.Procedure || v.State != Pending {
			return Result{}, ErrConflict
		}
		v.State = Archived
	case Verify, Counter, ResolveCounter:
		if v.Kind == extraction.Procedure || len(v.Origins) != 1 || !strings.HasPrefix(c.Scope, "workspace:") {
			return Result{}, ErrInput
		}
		switch c.Action {
		case ResolveCounter:
			if v.State != Disputed {
				return Result{}, ErrConflict
			}
			v.State = Pending
		case Counter, Verify:
			if v.State != Pending && !(v.State == Verified && c.Action == Counter) {
				return Result{}, ErrConflict
			}
			if v.State == Pending {
				v.Condition = strings.TrimSpace(c.Title)
				v.Steps = strings.TrimSpace(c.Statement)
				if !extraction.Safe(v.Condition) || !extraction.Safe(v.Steps) || len(v.Condition) > 160 || !ordered(v.Steps) {
					return Result{}, ErrInput
				}
			}
			v.State = Disputed
			if c.Action == Verify {
				if v.Failed {
					return Result{}, ErrInput
				}
				v.State = Verified
			}
		}
	default:
		return Result{}, ErrInput
	}
	if err = putReview(ctx, tx, c.Scope, v, memoryID); err != nil {
		return Result{}, err
	}
	if v.Steps != "" && v.Kind != extraction.Procedure {
		err = propose(ctx, tx, c.Scope, v, at)
	}
	return Result{v.ID, v.Version}, err
}

// ordered 要求至少两个有顺序且非空的步骤。
func ordered(steps string) bool {
	items := strings.Split(steps, "→")
	for _, s := range items {
		if strings.TrimSpace(s) == "" {
			return false
		}
	}
	return len(items) >= 2
}

// propose 只依据同条件、同顺序的人工作证生成草案。反例立即撤下未发布提议。
func propose(ctx context.Context, tx *sql.Tx, scope string, v Review, at int64) error {
	ids, err := reviewIDs(ctx, tx, `SELECT id FROM learning_reviews WHERE scope=? AND status IN (?,?) AND json_extract(payload,'$.condition')=? AND json_extract(payload,'$.steps')=? ORDER BY id LIMIT 101`, scope, Verified, Disputed, v.Condition, v.Steps)
	if err != nil {
		return err
	}
	var refs []string
	negative := 0
	for _, id := range ids {
		item, err := readReview(ctx, tx, scope, id)
		if errors.Is(err, ErrMissing) {
			continue
		}
		if err != nil {
			return err
		}
		if item.State == Disputed {
			negative++
		} else {
			refs = append(refs, item.Origins[0])
		}
	}
	id := digest([]string{scope, string(extraction.Procedure), v.Condition, v.Steps})
	if len(ids) > 100 || !consolidation.Ready(refs, negative) {
		_, err = tx.ExecContext(ctx, "DELETE FROM learning_reviews WHERE id=? AND status=?", id, Pending)
		return err
	}
	var exists bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM learning_reviews WHERE id=?)", id).Scan(&exists); err != nil || exists {
		return err
	}
	return putReview(ctx, tx, scope, Review{ID: id, Version: int(at), State: Pending, Kind: extraction.Procedure, At: at, Statement: consolidation.Draft(v.Condition, v.Steps, refs), Origins: refs, Condition: v.Condition, Steps: v.Steps}, "")
}

// ReviewDetail 发布前再次校验提议版本与原始证据，不从浏览器接收草案正文。
func (s *Service) ReviewDetail(ctx context.Context, scope, id string) (v Review, err error) {
	err = storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
		if _, err := learningAccess(ctx, tx, scope); err != nil {
			return err
		}
		var e error
		v, e = readReview(ctx, tx, scope, id)
		return e
	})
	return
}
