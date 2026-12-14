package desktopimport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/displaytext"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
)

// desktopBotImportID 固定同一数据根目录的 Desktop Bot 接续身份。
const desktopBotImportID = "desktop-bots-v1"

// ImportDesktop 在服务接收请求前接续 Desktop Bot 库，成功后返回写入记录数。
// 已完成或无来源时返回 0。数据与导入标记一起提交，失败时保留原库并释放尝试中的备份。
//
//	importer := desktopimport.New(db)
//	count, err := importer.ImportDesktop(ctx, dataDir)
func (importer *Importer) ImportDesktop(ctx context.Context, root string) (int, error) {
	var backupDir string
	var count int
	err := storage.Write(ctx, importer.db, func(tx *sql.Tx) error {
		var imported bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM data_imports WHERE id=?)", desktopBotImportID).Scan(&imported); err != nil || imported {
			return err
		}
		backup, err := sqlite.BackupDesktop(ctx, root)
		if err != nil || backup == nil {
			return err
		}
		backupDir = filepath.Dir(backup.Path)
		records, selected, readErr := readDesktopLibrary(ctx, backup.DB)
		if err := errors.Join(readErr, backup.DB.Close()); err != nil || len(records) == 0 {
			return err
		}
		if err := mergeDesktop(ctx, tx, records, selected); err != nil {
			return err
		}
		relative, err := filepath.Rel(root, backup.Path)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		if _, err := tx.ExecContext(ctx, `INSERT INTO data_imports(id,create_time,update_time,source_version,imported_count,backup)
			VALUES(?,?,?,?,?,?)`, desktopBotImportID, now, now, backup.Version, len(records), filepath.ToSlash(relative)); err != nil {
			return err
		}
		count = len(records)
		return nil
	})
	if backupDir != "" && (err != nil || count == 0) {
		err = errors.Join(err, os.RemoveAll(backupDir))
	}
	if err != nil {
		return 0, fmt.Errorf("接续 Desktop Bot 数据失败。如 Desktop 正在运行，请正常退出后重启 Go Server: %w", err)
	}
	return count, nil
}

// mergeDesktop 保留 Web 的既有身份和选中项，按稳定源身份写入可见记录及删除标记。
func mergeDesktop(ctx context.Context, tx *sql.Tx, records []desktopRecord, selected string) error {
	items, err := catalog.ReadCatalog(ctx, tx)
	if err != nil {
		return err
	}
	occupied := make(map[string]bool, len(items)+len(records))
	reserved := make(map[string]bool, len(records))
	for _, item := range items {
		occupied[displaytext.Fold(item.Name)] = true
		if item.Selected {
			selected = "" // Web 已选中的记录优先，不产生第二个选中项。
		}
	}
	for _, record := range records {
		if !record.deletedAt.Valid {
			reserved[displaytext.Fold(record.Name)] = true
		}
	}
	if len(items)+lenDesktopActive(records) > catalog.MaxCatalogBots {
		return errors.New("Desktop 和 Web 合并的目录超出受支持的记录数")
	}
	for _, record := range records {
		var duplicate bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM bots WHERE id=?)", record.ID).Scan(&duplicate); err != nil {
			return err
		}
		if duplicate {
			return errors.New("Desktop 和 Web 存在相同的 Bot 身份，请先核对已有数据")
		}
		if !record.deletedAt.Valid {
			if occupied[displaytext.Fold(record.Name)] {
				record.Name = desktopDisplayName(record.Name, occupied, reserved)
			}
			occupied[displaytext.Fold(record.Name)] = true
		}
		members, err := json.Marshal(record.Members)
		if err != nil {
			return err
		}
		updated := record.UpdatedAt
		if record.deletedAt.Valid {
			updated = max(updated, record.deletedAt.Int64)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO bots
			(id,revision,create_time,update_time,del_flag,kind,name,name_key,purpose,instructions,avatar,provider,directory,members,unread,selected,activity)
			VALUES(?,?,?,?,CASE WHEN ? THEN '1' ELSE '0' END,?,?,?,?,?,?,?,?,?,?,?,?)`,
			record.ID, strconv.Itoa(record.Version), record.CreatedAt, updated, record.deletedAt.Valid,
			record.Kind, record.Name, displaytext.Fold(record.Name), record.Purpose, record.Instructions, record.Avatar, record.Provider,
			record.Directory, string(members), *record.Unread, record.ID == selected, record.UpdatedAt); err != nil {
			return fmt.Errorf("写入 Desktop Bot 记录: %w", err)
		}
	}
	return nil
}

// lenDesktopActive 统计受可见目录上限约束的记录，软删除项另行保留。
func lenDesktopActive(records []desktopRecord) int {
	count := 0
	for _, record := range records {
		if !record.deletedAt.Valid {
			count++
		}
	}
	return count
}

// desktopDisplayName 为同名导入项寻找唯一名称，保留真实 Desktop 名称的优先级。
func desktopDisplayName(name string, occupied, reserved map[string]bool) string {
	for index := 1; ; index++ {
		suffix := "（Desktop）"
		if index > 1 {
			suffix = "（Desktop " + strconv.Itoa(index) + "）"
		}
		remaining := 40 - displaytext.Length(suffix)
		var prefix strings.Builder
		for _, char := range name {
			units := 1
			if char > '\uFFFF' {
				units = 2
			}
			if remaining < units {
				break
			}
			remaining -= units
			prefix.WriteRune(char)
		}
		candidate := strings.TrimSpace(prefix.String()) + suffix
		if key := displaytext.Fold(candidate); !occupied[key] && !reserved[key] {
			return candidate
		}
	}
}
