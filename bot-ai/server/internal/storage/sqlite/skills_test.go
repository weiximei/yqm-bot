package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// TestSkillUpgrade 核对 v37 数据、建表冲突回滚、公共字段及重复启动。
func TestSkillUpgrade(t *testing.T) {
	root := t.TempDir()
	ctx := t.Context()
	db, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	tables := []string{"skill_index", "skill_versions", "skill_policies", "skill_invocations"}
	for _, table := range tables {
		if _, err = db.Exec("DROP TABLE " + table); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.Exec("PRAGMA user_version=37; INSERT INTO dialogue_scopes(id,sequence,create_time,update_time) VALUES('keep',17,1,1);CREATE TABLE idx_skill_versions_skill_id(id TEXT)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if db, err = Open(ctx, root); err == nil {
		db.Close()
		t.Fatal("索引冲突未回滚")
	}
	db, err = sql.Open("sqlite", filepath.Join(root, "data", "server.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err = db.QueryRow("PRAGMA user_version").Scan(&n); err != nil || n != 37 {
		t.Fatal(err, n)
	}
	if err = db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='skill_index'").Scan(&n); err != nil || n != 0 {
		t.Fatal(err, n)
	}
	if _, err = db.Exec("DROP TABLE idx_skill_versions_skill_id"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for range 2 {
		db, err = Open(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		if err = db.QueryRow("SELECT sequence FROM dialogue_scopes WHERE id='keep'").Scan(&n); err != nil || n != 17 {
			t.Fatal(err, n)
		}
		for _, table := range tables {
			if err = db.QueryRow("SELECT count(*) FROM pragma_table_info(?) WHERE name IN ('id','revision','create_by','create_time','update_by','update_time','del_flag','status','tenant_id','order_num','remark')", table).Scan(&n); err != nil || n != 11 {
				t.Fatal(table, err, n)
			}
		}
		db.Close()
	}
}
