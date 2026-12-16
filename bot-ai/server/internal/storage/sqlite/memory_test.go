package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// TestMemoryUpgrade 对 v38 库模拟索引冲突，检查回滚、备份读回和重复启动。
func TestMemoryUpgrade(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	db, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	tables := []string{"memories", "memory_versions", "memory_policies", "memory_receipts", "memory_usage"}
	for _, name := range append(tables, "memory_search") {
		if _, err = db.Exec("DROP TABLE " + name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.Exec(`PRAGMA user_version=38; INSERT INTO dialogue_scopes(id,sequence,create_time,update_time) VALUES('before',98,1,1); CREATE TABLE idx_memory_versions_memory_id(id TEXT)`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if db, err = Open(ctx, root); err == nil {
		db.Close()
		t.Fatal("索引冲突没有阻止迁移")
	}
	paths, err := filepath.Glob(filepath.Join(root, "backups", "before-v42-*", "server.sqlite"))
	if err != nil || len(paths) != 1 {
		t.Fatal(paths, err)
	}
	for _, path := range []string{paths[0], filepath.Join(root, "data", "server.sqlite")} {
		if err = verifyUpgrade(ctx, path, 38); err != nil {
			t.Fatal(err)
		}
		db, err = sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		var n int
		if err = db.QueryRow("SELECT sequence FROM dialogue_scopes WHERE id='before'").Scan(&n); err != nil || n != 98 {
			t.Fatal(n, err)
		}
		if err = db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='memories'").Scan(&n); err != nil || n != 0 {
			t.Fatal(n, err)
		}
		if path != paths[0] {
			if _, err = db.Exec("DROP TABLE idx_memory_versions_memory_id"); err != nil {
				t.Fatal(err)
			}
		}
		db.Close()
	}
	for range 2 {
		db, err = Open(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range tables {
			var n int
			if err = db.QueryRow("SELECT count(*) FROM pragma_table_info(?) WHERE name IN ('id','revision','create_by','create_time','update_by','update_time','del_flag','status','tenant_id','order_num','remark')", name).Scan(&n); err != nil || n != 11 {
				t.Fatal(name, n, err)
			}
		}
		db.Close()
	}
	paths, err = filepath.Glob(filepath.Join(root, "backups", "before-v42-*", "server.sqlite"))
	if err != nil || len(paths) != 2 {
		t.Fatal("当前库不应重复生成升级备份", paths, err)
	}
}
