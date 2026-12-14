package storage

import (
	"context"
	"database/sql"
	"errors"
)

// Write 在单一 SQLite 写事务执行调用方指定的步骤，回调失败时回滚。
//
//	err := storage.Write(ctx, db, updateRows)
func Write(ctx context.Context, db *sql.DB, action func(*sql.Tx) error) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if rollback := tx.Rollback(); rollback != nil && !errors.Is(rollback, sql.ErrTxDone) {
			err = errors.Join(err, rollback)
		}
	}()
	if err := action(tx); err != nil {
		return err
	}
	return tx.Commit()
}
