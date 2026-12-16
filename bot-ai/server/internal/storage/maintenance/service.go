// Package maintenance 在本机服务的空闲窗口内处理过期未绑定上传和可选自动备份。
// 使用现有数据库，运行期由记忆调度器串行调用，事务失败自动回滚，下一轮按日期重试。
//
//	svc := maintenance.New(db, dataDir)
//	preview, err := svc.View(ctx)
package maintenance

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
)

// Service 不创建新的写连接或常驻进程。
type Service struct {
	// db 宿主数据库。
	db *sql.DB
	// root 应用数据根目录。
	root string
}

// New 使用启动时确定的资料目录，拒绝从网页传入文件路径。
func New(db *sql.DB, root string) Service { return Service{db, root} }

// ErrChanged 预览或策略变化后要求重新获取。
var ErrChanged = errors.New("维护计划已变化，请重新预览")

// State 保存当前维护授权与最近执行结果。
type State struct {
	// Version 策略修订。
	Version int `json:"version"`
	// Automatic 每日清理到期上传，初始关闭。
	Automatic bool `json:"automatic"`
	// Backup 每日空闲自动备份，初始关闭。
	Backup bool `json:"backup"`
	// Cleaned 上次清理日期。
	Cleaned string `json:"cleaned"`
	// Removed 最近删除的过期上传数量。
	Removed int `json:"removed"`
	// Saved 最近完成备份的本地日期。
	Saved string `json:"saved"`
	// Failed 最近备份失败，下一轮重试。
	Failed bool `json:"failed"`
	// Marker 已备份的最近用户数据水位。
	Marker int64 `json:"-"`
}

// Preview 返回最多一百个当前仍未绑定的过期对象的摘要。
type Preview struct {
	// State 维护策略和最近结果。
	State
	// Token 当前集合摘要，同一事务复查。
	Token string `json:"token"`
	// Count 此批上传数。
	Count int `json:"count"`
	// Bytes 预计库内可复用字节。
	Bytes int64 `json:"bytes"`
}

// Change 有预览摘要时仅清理，否则版本化保存独立开关。
type Change struct {
	// Version 预期配置修订。
	Version int `json:"version"`
	// Automatic 是否按日清理。
	Automatic bool `json:"automatic"`
	// Backup 是否按日备份。
	Backup bool `json:"backup"`
	// Token 手动清理时提交预览摘要。
	Token string `json:"token"`
}

// View 返回不含文件标识的清理计划。
func (s Service) View(ctx context.Context) (v Preview, err error) {
	err = storage.Write(ctx, s.db, func(tx *sql.Tx) error {
		p, e := read(ctx, tx)
		if e != nil {
			return e
		}
		v, _, e = preview(ctx, tx, p, time.Now())
		return e
	})
	return
}

// Apply 不扩大预览集合。请求取消时事务中断，已提交结果可在 View 中核对。
func (s Service) Apply(ctx context.Context, c Change) (v State, err error) {
	err = storage.Write(ctx, s.db, func(tx *sql.Tx) error {
		p, e := read(ctx, tx)
		if e != nil {
			return e
		}
		if p.Version != c.Version {
			return ErrChanged
		}
		if c.Token == "" {
			p.Automatic = c.Automatic
			p.Backup = c.Backup
		} else {
			if e = clean(ctx, tx, &p, c.Token, time.Now()); e != nil {
				return e
			}
		}
		p.Version++
		v = p
		return store(ctx, tx, p)
	})
	return
}

// Run 由唯一空闲执行器调用。先提交清理，再在事务外做在线快照。
func (s Service) Run(ctx context.Context, now time.Time) error {
	day := now.Format(time.DateOnly)
	p, err := read(ctx, s.db)
	if err != nil {
		return err
	}
	if p.Automatic && p.Cleaned < day {
		err = storage.Write(ctx, s.db, func(tx *sql.Tx) error {
			current, e := read(ctx, tx)
			if e != nil {
				return e
			}
			if !current.Automatic || current.Cleaned >= day {
				return nil
			}
			if e = clean(ctx, tx, &current, "", now); e != nil {
				return e
			}
			current.Version++
			p = current
			return store(ctx, tx, current)
		})
		if err != nil {
			return err
		}
	}
	if !p.Backup || p.Saved >= day {
		return nil
	}
	marker, err := watermark(ctx, s.db)
	if err != nil || p.Saved != "" && marker <= p.Marker {
		return err
	}
	failure := sqlite.DailySnapshot(ctx, s.root, now)
	err = storage.Write(ctx, s.db, func(tx *sql.Tx) error {
		current, e := read(ctx, tx)
		if e != nil {
			return e
		}
		current.Failed = failure != nil
		if failure == nil {
			current.Saved = day
			current.Marker = marker
		}
		return store(ctx, tx, current)
	})
	return errors.Join(failure, err)
}
