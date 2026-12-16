package sqlite

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// TestFeedbackUpgrade 在隔离 v36 副本上注入索引冲突，检查事务回滚和重复启动。
func TestFeedbackUpgrade(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	db, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"feedback_model_calls", "dialogue_feedback", "feedback_model_health", "feedback_setting_requests", "feedback_model_settings"} {
		if _, err = db.Exec("DROP TABLE " + table); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.Exec(`PRAGMA user_version=36;
 INSERT INTO dialogue_scopes(id,sequence,create_time,update_time) VALUES('old',42,11,11);
 CREATE TABLE feedback_due(id TEXT)`); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if broken, err := Open(ctx, root); err == nil {
		broken.Close()
		t.Fatal("应因索引同名而回滚")
	}
	db, err = sql.Open("sqlite", filepath.Join(root, "data", "server.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	var version, count int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 36 {
		t.Fatal(version, err)
	}
	if err = db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='feedback_model_settings'").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	if _, err = db.Exec("DROP TABLE feedback_due"); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		db, err = Open(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		if err = db.QueryRow("SELECT sequence FROM dialogue_scopes WHERE id='old'").Scan(&count); err != nil || count != 42 {
			t.Fatal(count, err)
		}
		if err = db.QueryRow("SELECT count(*) FROM pragma_foreign_key_check").Scan(&count); err != nil || count != 0 {
			t.Fatal(count, err)
		}
		if err = db.QueryRow("SELECT count(*) FROM pragma_table_info('feedback_model_calls') WHERE name IN ('id','revision','create_by','create_time','update_by','update_time','del_flag','status','tenant_id','order_num','remark')").Scan(&count); err != nil || count != 11 {
			t.Fatal(count, err)
		}
		if err = db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
