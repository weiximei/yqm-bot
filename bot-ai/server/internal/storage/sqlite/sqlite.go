// Package sqlite 管理本地服务的 SQLite 初始化和版本检查。
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite/internal/migrations"
	_ "modernc.org/sqlite"
)

// Open 在 root/data/server.sqlite 中打开本地 Go Server 的数据库。
// 首次启动创建仅用户可读写的数据库文件，拒绝其他应用、非空未标记库和未知版本。
// 返回的连接由调用者在 HTTP 停止后关闭，失败时释放已打开的连接。
//
// 使用示例（服务启动时）：
//
//	db, err := sqlite.Open(ctx, dataDir)
//	if err != nil {
//	    return err
//	}
//	defer db.Close()
func Open(ctx context.Context, root string) (*sql.DB, error) {
	path := filepath.Join(root, "data", "server.sqlite")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("准备数据库目录: %w", err)
	}
	if err := prepareFile(path); err != nil {
		return nil, err
	}
	params := url.Values{
		"_pragma": {"foreign_keys(1)", "busy_timeout(3000)"},
		"_txlock": {"immediate"}, // 写事务先取锁，避免两个服务同时判断需要导入。
	}
	db, err := sql.Open("sqlite", sqliteURI(path, params))
	if err != nil {
		return nil, fmt.Errorf("创建 SQLite 连接: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := beforeMemoryUpgrade(ctx, db, root); err != nil {
		return nil, errors.Join(fmt.Errorf("创建记忆升级快照: %w", err), db.Close())
	}
	if err := migrations.Apply(ctx, db); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

// sqliteURI 保留 Windows 盘符并转义含空格、中文、# 等字符的绝对路径。
func sqliteURI(path string, params url.Values) string {
	filePath := filepath.ToSlash(path)
	if !strings.HasPrefix(filePath, "/") {
		filePath = "/" + filePath
	}
	dsn := url.URL{Scheme: "file", Path: filePath, RawQuery: params.Encode()}
	return dsn.String()
}

// prepareFile 以排他创建方式建立私有空文件，已有路径必须是普通文件。
func prepareFile(path string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		return file.Close()
	}
	if !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("准备数据库文件: %w", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("检查数据库文件: %w", err)
	}
	if !info.Mode().IsRegular() {
		return errors.New("数据库路径必须是普通文件")
	}
	return nil
}
