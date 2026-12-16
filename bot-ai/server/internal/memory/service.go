package memory

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/space"

	"github.com/google/uuid"
)

var (
	// ErrInput 表示无效动作或输入字段。
	ErrInput = errors.New("请检查记忆范围、名称、正文和授权连接")
	// ErrConflict 提醒重新核对版本及重复名称。
	ErrConflict = errors.New("记忆版本已变化、名称重复或请求冲突，请刷新核对")
	// ErrMissing 隐藏已撤权和已遗忘对象。
	ErrMissing = errors.New("记忆或来源已不可用")
	// ErrTemporary 表示临时模式禁止写入记忆。
	ErrTemporary = errors.New("临时聊天期间不能保存记忆")
	// ErrSpace 表示可用空间不足。
	ErrSpace = errors.New("磁盘空间不足，已暂停非必要记忆写入")
)

// Change 在短事务内重验来源和修订，指针与请求回执一起提交。
func (s *Service) Change(ctx context.Context, id string, c Change) (result Result, err error) {
	if !conversation.ValidID(c.RequestID) || c.Version < 0 {
		return result, ErrInput
	}
	if c.Action == Configure {
		options, e := s.connections(ctx)
		if e != nil {
			return result, e
		}
		for _, key := range c.Policy.Connections {
			if !slices.ContainsFunc(options, func(v Option) bool { return v.ID == key }) {
				return result, ErrInput
			}
		}
	}
	hash := digest([]any{id, c})
	critical := space.Critical(space.Free(s.root))
	err = storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
		prior, found, e := replay(ctx, tx, c.RequestID, hash, c.Action)
		if e != nil {
			return e
		}
		if found {
			result = prior
			return nil
		}
		policy, e := policy(ctx, tx)
		if e != nil {
			return e
		}
		if c.Action == Configure {
			if id != "" || c.Version != policy.Version {
				return ErrConflict
			}
			if len(c.Policy.Muted) > 0 {
				scopes, err := catalog(ctx, tx)
				if err != nil {
					return err
				}
				for _, key := range c.Policy.Muted {
					if !slices.Contains(policy.Muted, key) && !slices.ContainsFunc(scopes, func(scope Scope) bool { return scope.ID == key }) {
						return ErrInput
					}
				}
			}
			if c.Policy.Connections == nil {
				c.Policy.Connections = []string{}
			}
			c.Policy.Version = policy.Version + 1
			if e = savePolicy(ctx, tx, c.Policy); e != nil {
				return e
			}
			if c.Policy.Temporary {
				if e = invalidate(ctx, tx, ""); e != nil {
					return e
				}
			}
			for _, key := range c.Policy.Muted {
				if !slices.Contains(policy.Muted, key) {
					if e = invalidate(ctx, tx, key); e != nil {
						return e
					}
				}
			}
			result = Result{personal, c.Policy.Version}
		} else {
			if policy.Temporary && c.Action != Forget && c.Action != Pause {
				return ErrTemporary
			}
			if critical && c.Action != Forget && c.Action != Pause {
				return ErrSpace
			}
			entry, e := transition(ctx, tx, id, c)
			if e != nil {
				return e
			}
			if entry.Adoption != "" && c.Action != Forget {
				if e = syncAdoption(ctx, tx, &entry); e != nil {
					return e
				}
			}
			if e = storeEntry(ctx, tx, entry); e != nil {
				return e
			}
			result = Result{entry.ID, entry.Version}
		}
		return receipt(ctx, tx, c.RequestID, hash, result)
	})
	return
}

// transition 区分首次保存与已有对象的显式动作，纠正不会隐式恢复暂停项。
func transition(ctx context.Context, tx *sql.Tx, id string, c Change) (v Entry, err error) {
	if c.Action == Create {
		if id != "" || c.Version != 0 {
			return v, ErrInput
		}
		if err = checkScope(ctx, tx, c.Scope); err != nil {
			return
		}
		if c.Origin != "" {
			if _, err = sourceText(ctx, tx, c.Origin); err != nil {
				return v, ErrMissing
			}
		}
		v = Entry{ID: uuid.NewString(), Scope: c.Scope, Origin: c.Origin}
	} else {
		if id == "" {
			return v, ErrInput
		}
		if v, err = current(ctx, tx, id); err != nil {
			return
		}
		if c.Version != v.Version {
			return v, ErrConflict
		}
	}
	switch c.Action {
	case Create, Correct:
		v.Title = strings.TrimSpace(c.Title)
		v.Statement = strings.TrimSpace(c.Statement)
		if len(v.Title) == 0 || len(v.Title) > 160 || len(v.Statement) == 0 || len(v.Statement) > 3072 || strings.ContainsAny(v.Title, "\x00\r\n") || strings.ContainsRune(v.Statement, 0) {
			return v, ErrInput
		}
	case Pin, Unpin:
		v.Pinned = c.Action == Pin
	case Pause, Resume:
		v.Paused = c.Action == Pause
	case Forget:
	default:
		return v, ErrInput
	}
	v.Action = c.Action
	v.Version++
	v.Updated = time.Now().UnixMilli()
	return
}
