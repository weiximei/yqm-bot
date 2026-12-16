package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite/internal/migrations"
)

// DailySnapshot 使用独立只读连接，分页复制，不占用聊天唯一写连接。
// 同日重启只核验已有副本，失败不轮换。由空闲维护器串行调用。
//
//	err := sqlite.DailySnapshot(ctx, dataDir, time.Now())
func DailySnapshot(ctx context.Context, root string, now time.Time) error {
	base := filepath.Join(root, "backups")
	name := "auto-" + now.Format(time.DateOnly)
	path := filepath.Join(base, name)
	if info, err := os.Lstat(base); err == nil && !info.IsDir() {
		return errors.New("备份根目录无效")
	}
	if info, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		db, err := sql.Open("sqlite", sqliteURI(filepath.Join(root, "data", "server.sqlite"), url.Values{"mode": {"ro"}}))
		if err != nil {
			return err
		}
		defer db.Close()
		if err = snapshot(ctx, db, root, migrations.Version, name); err != nil {
			return err
		}
	} else if err != nil || !info.IsDir() {
		return errors.New("自动备份目标不可用")
	}
	if !owned(path) || verifyUpgrade(ctx, filepath.Join(path, "server.sqlite"), migrations.Version) != nil {
		return errors.New("当前自动备份核验失败")
	}
	return rotate(ctx, base, name)
}

// owned 拒绝额外文件、符号链接和不属于本版本的目录。
func owned(path string) bool {
	entries, err := os.ReadDir(path)
	if err != nil || len(entries) != 2 || entries[0].Name() != "manifest.json" || entries[1].Name() != "server.sqlite" {
		return false
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			return false
		}
	}
	raw, err := os.ReadFile(filepath.Join(path, "manifest.json"))
	return err == nil && string(raw) == fmt.Sprintf("{\"applicationId\":%d,\"version\":%d,\"target\":%d}\n", migrations.ApplicationID, migrations.Version, migrations.Version)
}

// rotate 保留最近七日份和四个不同周的最新副本。升级点和手动备份不纳入。
func rotate(ctx context.Context, base, current string) error {
	entries, err := os.ReadDir(base)
	if err != nil {
		return err
	}
	slices.Reverse(entries)
	weeks := map[[2]int]bool{}
	count := 0
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return err
		}
		name := entry.Name()
		date, e := time.Parse("auto-"+time.DateOnly, name)
		if e != nil || !entry.IsDir() || name > current {
			continue
		}
		path := filepath.Join(base, name)
		if !owned(path) {
			continue
		}
		count++
		y, w := date.ISOWeek()
		key := [2]int{y, w}
		weekly := len(weeks) < 4 && !weeks[key]
		weeks[key] = true
		if count <= 7 || weekly || name == current {
			continue
		}
		if err = verifyUpgrade(ctx, filepath.Join(path, "server.sqlite"), migrations.Version); err != nil {
			continue
		}
		if err = removeSnapshot(path); err != nil {
			return err
		}
	}
	return nil
}

// removeSnapshot 只删除已核验目录中的两个固定文件，出现额外内容时拒绝递归。
func removeSnapshot(path string) error {
	dir, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	err = dir.Remove("server.sqlite")
	if err == nil {
		err = dir.Remove("manifest.json")
	}
	if closeErr := dir.Close(); err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	return os.Remove(path)
}
