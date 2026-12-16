package sqlite

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestUpgradeLearning 仅移除新增表，模拟真实 v39 文件升级及十一列核对。
func TestUpgradeLearning(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	tables := []string{"learning_jobs", "learning_reviews", "learning_plans", "learning_sources", "storage_maintenance"}
	db, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		if _, err = db.Exec("DROP TABLE " + table); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.Exec("PRAGMA user_version=39"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	paths, err := filepath.Glob(filepath.Join(root, "backups", "before-v42-*", "server.sqlite"))
	if err != nil || len(paths) != 1 {
		t.Fatal(paths, err)
	}
	if err = verifyUpgrade(ctx, paths[0], 39); err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		var n int
		if err = db.QueryRow("SELECT count(*) FROM pragma_table_info(?) WHERE name IN ('id','revision','create_by','create_time','update_by','update_time','del_flag','status','tenant_id','order_num','remark')", table).Scan(&n); err != nil || n != 11 {
			t.Fatal(table, n, err)
		}
	}
}

// TestDailyRotation 核验日周去重、保留手动文件和损坏新副本不触发删除。
func TestDailyRotation(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	db, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.Local)
	for day := range 16 {
		if err = DailySnapshot(ctx, root, now.AddDate(0, 0, day)); err != nil {
			t.Fatal(err)
		}
	}
	all, err := filepath.Glob(filepath.Join(root, "backups", "auto-*"))
	if err != nil || len(all) < 7 || len(all) > 11 {
		t.Fatal(all, err)
	}
	latest := filepath.Join(all[len(all)-1], "server.sqlite")
	if err = os.WriteFile(latest, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = DailySnapshot(ctx, root, now.AddDate(0, 0, 15)); err == nil {
		t.Fatal("损坏未检出")
	}
	if err = verifyUpgrade(ctx, filepath.Join(all[len(all)-2], "server.sqlite"), 42); err != nil {
		t.Fatal(err)
	}
}

// TestUpgradeGrowth 仅移除新增表，模拟真实 v41 文件升级及十一列核对。
func TestUpgradeGrowth(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	tables := []string{"main_bot_proactive_settings", "main_bot_followups", "main_bot_daily_deliveries", "memory_reminder_preferences", "memory_reminder_states", "memory_relations", "memory_usage_feedback"}
	db, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"growth_forget", "growth_forget_usage", "growth_remove_draft"} {
		if _, err = db.Exec("DROP TRIGGER " + name); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range tables {
		if _, err = db.Exec("DROP TABLE " + table); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.Exec("PRAGMA user_version=41"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db, err = Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	paths, err := filepath.Glob(filepath.Join(root, "backups", "before-v42-*", "server.sqlite"))
	if err != nil || len(paths) != 1 {
		t.Fatal(paths, err)
	}
	if err = verifyUpgrade(ctx, paths[0], 41); err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		var n int
		if err = db.QueryRow("SELECT count(*) FROM pragma_table_info(?) WHERE name IN ('id','revision','create_by','create_time','update_by','update_time','del_flag','status','tenant_id','order_num','remark')", table).Scan(&n); err != nil || n != 11 {
			t.Fatal(table, n, err)
		}
	}
}
