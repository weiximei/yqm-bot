package profile

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// repository 使用服务入口提供的 SQLite，关闭连接由服务入口负责。
type repository struct {
	// db 是已完成初始化的 SQLite 连接。
	db *sql.DB
}

// personalProfile 查询持久化资料，未保存时使用零值。
func (repo repository) personalProfile(ctx context.Context) (PersonalProfile, error) {
	return readPersonalProfile(ctx, repo.db)
}

// readPersonalProfile 读取当前资料与版本，允许在写事务内复用。
func readPersonalProfile(ctx context.Context, db storage.RowQuerier) (PersonalProfile, error) {
	var view PersonalProfile
	err := db.QueryRowContext(ctx, "SELECT display_name,revision FROM personal_profiles WHERE id=? AND del_flag='0'", localProfileID).Scan(&view.Name, &view.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return view, nil
	}
	return view, err
}

// savePersonalProfile 在同一事务内校验修订并提交资料。
func (repo repository) savePersonalProfile(ctx context.Context, value PersonalProfile) (PersonalProfile, error) {
	err := storage.Write(ctx, repo.db, func(tx *sql.Tx) error {
		current, err := readPersonalProfile(ctx, tx)
		if err != nil {
			return err
		}
		if value.Version != current.Version {
			return conversation.ErrSettingsConflict
		}
		if value.Name == current.Name {
			return nil
		}
		value.Version++
		now := time.Now().UnixMilli()
		_, err = tx.ExecContext(ctx, `INSERT INTO personal_profiles(id,display_name,revision,create_time,update_time) VALUES(?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET display_name=excluded.display_name,revision=excluded.revision,update_time=excluded.update_time`,
			localProfileID, value.Name, value.Version, now, now)
		return err
	})
	return value, err
}
