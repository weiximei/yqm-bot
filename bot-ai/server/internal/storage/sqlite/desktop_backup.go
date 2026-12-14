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
)

const (
	// desktopApplicationID 是 Desktop SQLite 的固定标识 YQMB，与 Server 标识独立。
	desktopApplicationID = 0x59514D42
	// desktopLatestVersion 是已核对 Bot 表结构的最新 Desktop schema 版本。
	desktopLatestVersion = 3
)

// DesktopBackup 是私有目录中的 Desktop SQLite 一致性备份与只读连接。
type DesktopBackup struct {
	// DB 供调用者读取同一份快照，使用后需要关闭。
	DB *sql.DB
	// Path 是备份文件绝对路径，父目录只属于本次尝试。
	Path string
	// Version 是备份的 Desktop SQLite user_version。
	Version int
}

// BackupDesktop 只读打开工作台旧库并生成一致性备份。原库缺失或无 Bot 时返回 nil。
// Desktop 独占旧库时返回错误，调用者可在其正常退出后重试。调用者拥有备份连接，
// 在业务事务成功后保留文件，失败时可删除本次生成的备份目录。
//
//	backup, err := BackupDesktop(ctx, dataDir)
//	if err == nil && backup != nil {
//	    defer backup.DB.Close()
//	}
func BackupDesktop(ctx context.Context, root string) (_ *DesktopBackup, err error) {
	sourcePath := filepath.Join(root, "data", "workbench.sqlite")
	info, err := os.Lstat(sourcePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("检查 Desktop 库: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("Desktop 数据库路径必须是普通文件")
	}
	source, err := openDesktopReadOnly(sourcePath)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	if _, err := desktopVersion(ctx, source); err != nil {
		return nil, err
	}
	var hasBots bool
	if err := source.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM owners WHERE workspace='bot')").Scan(&hasBots); err != nil {
		return nil, fmt.Errorf("检查 Desktop Bot 数据: %w", err)
	}
	if !hasBots {
		return nil, nil
	}
	backupRoot := filepath.Join(root, "backups")
	if err := os.MkdirAll(backupRoot, 0o700); err != nil {
		return nil, fmt.Errorf("准备 SQLite 备份目录: %w", err)
	}
	dir, err := os.MkdirTemp(backupRoot, "desktop-bots-")
	if err != nil {
		return nil, fmt.Errorf("准备 Desktop 备份: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(dir))
		}
	}()
	path := filepath.Join(dir, "workbench.sqlite")
	// 由 SQLite 读取 WAL 和主库生成单文件快照，避免复制正在变化的文件。
	if _, err := source.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return nil, fmt.Errorf("生成 Desktop SQLite 备份: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, fmt.Errorf("设置 Desktop 备份权限: %w", err)
	}
	return openDesktopBackup(ctx, path)
}

// OpenSavedDesktopBackup 只读打开旧导入标记登记的备份。调用者负责关闭返回的连接。
//
//	backup, err := OpenSavedDesktopBackup(ctx, dataDir, savedRelativePath)
func OpenSavedDesktopBackup(ctx context.Context, root, relative string) (*DesktopBackup, error) {
	dir, file := filepath.Split(filepath.FromSlash(relative))
	parent := filepath.Base(filepath.Clean(dir))
	if file != "workbench.sqlite" || !strings.HasPrefix(parent, "desktop-bots-") ||
		filepath.ToSlash(filepath.Join("backups", parent, file)) != relative {
		return nil, errors.New("Desktop 备份位置无效")
	}
	path := filepath.Join(root, "backups", parent, file)
	for _, candidate := range []string{filepath.Join(root, "backups"), filepath.Dir(path)} {
		if info, err := os.Lstat(candidate); err != nil || !info.IsDir() {
			return nil, errors.New("找不到 Desktop 备份目录")
		}
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("找不到 Desktop 备份文件")
	}
	return openDesktopBackup(ctx, path)
}

// openDesktopBackup 核对一致性备份的应用身份和 SQLite 完整性。
func openDesktopBackup(ctx context.Context, path string) (_ *DesktopBackup, err error) {
	backup, err := openDesktopReadOnly(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, backup.Close())
		}
	}()
	version, err := desktopVersion(ctx, backup)
	if err != nil {
		return nil, err
	}
	var integrity string
	if err := backup.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&integrity); err != nil {
		return nil, fmt.Errorf("检查 Desktop 备份: %w", err)
	}
	if integrity != "ok" {
		return nil, errors.New("Desktop 备份未通过 SQLite 完整性检查")
	}
	return &DesktopBackup{DB: backup, Path: path, Version: version}, nil
}

// openDesktopReadOnly 使用普通 SQLite 锁读取 WAL，并禁止把来源当作可写库。
func openDesktopReadOnly(path string) (*sql.DB, error) {
	dsn := sqliteURI(path, url.Values{"mode": {"ro"}, "_pragma": {"busy_timeout(2000)", "trusted_schema(OFF)"}})
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开只读 Desktop SQLite: %w", err)
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// desktopVersion 在读取或保存内容前拒绝其他应用数据库与未知格式。
func desktopVersion(ctx context.Context, db *sql.DB) (int, error) {
	var id, version int
	if err := db.QueryRowContext(ctx, "PRAGMA application_id").Scan(&id); err != nil {
		return 0, fmt.Errorf("读取 Desktop 应用标识: %w", err)
	}
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return 0, fmt.Errorf("读取 Desktop 库版本: %w", err)
	}
	if id != desktopApplicationID || version < 1 || version > desktopLatestVersion {
		return 0, fmt.Errorf("Desktop 库标识或版本不受支持（标识 %#x，版本 %d）", id, version)
	}
	return version, nil
}
