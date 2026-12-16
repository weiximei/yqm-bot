package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/space"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite/internal/migrations"
	driver "modernc.org/sqlite"
)

// onlineSource 使用已有驱动的分页快照，保留 rowid 及未合并 WAL 的一致视图。
type onlineSource interface {
	// NewBackup 只接收私有临时目录中的空目标文件。
	NewBackup(string) (*driver.Backup, error)
}

// beforeMemoryUpgrade 仅在已标记的旧版本第一次升级长期记忆前生成快照。
// 失败时绝不执行迁移，临时目录只包含本次创建的文件。
func beforeMemoryUpgrade(ctx context.Context, db *sql.DB, root string) (err error) {
	var app, version int
	if err = db.QueryRowContext(ctx, "PRAGMA application_id").Scan(&app); err != nil || app != migrations.ApplicationID {
		return err
	}
	if err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version < 1 || version >= migrations.Version {
		return err
	}
	return snapshot(ctx, db, root, version, "")
}

// snapshot 校验成功后才将临时目录发布为升级回退点或日期快照。
func snapshot(ctx context.Context, db *sql.DB, root string, version int, name string) (err error) {
	var size int64
	if err = db.QueryRowContext(ctx, "SELECT page_count*page_size FROM pragma_page_count,pragma_page_size").Scan(&size); err != nil {
		return err
	}
	if free := space.Free(root); free >= 0 && free < size+256<<20 {
		return errors.New("数据卷空间不足，无法创建记忆升级前快照，原库未迁移")
	}
	base := filepath.Join(root, "backups")
	if err = os.MkdirAll(base, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() {
		return errors.New("备份位置不是本机目录")
	}
	dir, err := os.MkdirTemp(base, ".upgrade-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(dir))
		}
	}()
	path := filepath.Join(dir, "server.sqlite")
	if err = prepareFile(path); err != nil {
		return err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.Raw(func(raw any) (err error) {
		src, ok := raw.(onlineSource)
		if !ok {
			return errors.New("当前 SQLite 驱动无法创建快照")
		}
		b, err := src.NewBackup(sqliteURI(path, url.Values{}))
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, b.Finish()) }()
		for ctx.Err() == nil {
			more, e := b.Step(256)
			if e != nil || !more {
				return e
			}
		}
		return ctx.Err()
	}); err != nil {
		return err
	}
	if err = verifyUpgrade(ctx, path, version); err != nil {
		return err
	}
	manifest := fmt.Sprintf("{\"applicationId\":%d,\"version\":%d,\"target\":%d}\n", migrations.ApplicationID, version, migrations.Version)
	if err = os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0600); err != nil {
		return err
	}
	if name == "" {
		name = fmt.Sprintf("before-v%d-%s", migrations.Version, filepath.Base(dir)[len(".upgrade-"):])
	}
	return os.Rename(dir, filepath.Join(base, name))
}

// verifyUpgrade 只读打开独立副本，核验标识、版本和数据库完整性。
func verifyUpgrade(ctx context.Context, path string, version int) error {
	copyDB, err := sql.Open("sqlite", sqliteURI(path, url.Values{"mode": {"ro"}}))
	if err != nil {
		return err
	}
	defer copyDB.Close()
	var id, v int
	var check string
	if err = copyDB.QueryRowContext(ctx, "PRAGMA application_id").Scan(&id); err != nil {
		return err
	}
	if err = copyDB.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if err = copyDB.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&check); err != nil {
		return err
	}
	if id != migrations.ApplicationID || version != v || check != "ok" {
		return errors.New("升级快照核验失败")
	}
	return nil
}
