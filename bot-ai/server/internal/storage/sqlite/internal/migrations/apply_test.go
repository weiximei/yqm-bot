package migrations

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// TestOpenUpgradesVersionOne 验证 GORM 升级、公共列和迁移失败时的原子回滚。
func TestOpenUpgradesVersionOne(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old, err := sql.Open("sqlite", filepath.Join(dir, "server.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = old.Close() })
	if _, err := old.ExecContext(ctx, initialSchema+`
		CREATE TABLE legacy_sample (memo TEXT);
		INSERT INTO legacy_sample VALUES ('保留旧记录');
		CREATE INDEX bots_visible_order ON legacy_sample (memo);
	`); err != nil {
		t.Fatal(err)
	}
	if db, err := openMigrated(ctx, root); err == nil {
		_ = db.Close()
		t.Fatal("重复的索引名应让迁移失败")
	}
	var version, tables int
	if err := old.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := old.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE name = 'bots'").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if version != 1 || tables != 0 {
		t.Fatalf("失败的迁移留下版本或表：%d, %d", version, tables)
	}
	if _, err := old.ExecContext(ctx, "DROP INDEX bots_visible_order"); err != nil {
		t.Fatal(err)
	}
	db, err := openMigrated(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != Version {
		t.Fatalf("意外的迁移版本：%d (%v)", version, err)
	}
	var memo string
	if err := db.QueryRowContext(ctx, "SELECT memo FROM legacy_sample").Scan(&memo); err != nil || memo != "保留旧记录" {
		t.Fatalf("旧数据未保留：%q (%v)", memo, err)
	}
	var fields int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('bots') WHERE name IN (
		'id', 'revision', 'create_by', 'create_time', 'update_by', 'update_time',
		'del_flag', 'status', 'tenant_id', 'order_num', 'remark'
	)`).Scan(&fields); err != nil || fields != 11 {
		t.Fatalf("公共字段数量：%d (%v)", fields, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('bot_chat_replies')
		WHERE name IN ('id', 'revision', 'create_by', 'create_time', 'update_by', 'update_time',
			'del_flag', 'status', 'tenant_id', 'order_num', 'remark')
			OR (name='started_at' AND type='INTEGER' AND "notnull"=1 AND dflt_value='0')`).Scan(&fields); err != nil || fields != 12 {
		t.Fatalf("回复公共字段或开始时间定义不匹配：%d (%v)", fields, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('agent_turns')
		WHERE name IN ('id', 'revision', 'create_by', 'create_time', 'update_by', 'update_time',
			'del_flag', 'status', 'tenant_id', 'order_num', 'remark')
			OR (name='execution_records' AND upper(type)='TEXT' AND "notnull"=1 AND trim(dflt_value,char(39)||char(34))='[]')
			OR (name='elapsed_ms' AND upper(type)='INTEGER' AND "notnull"=0)
			OR (name='issue' AND upper(type)='TEXT' AND "notnull"=1 AND trim(dflt_value,char(39)||char(34))='')`).Scan(&fields); err != nil || fields != 14 {
		t.Fatalf("Agent 轮次公共字段或过程列不匹配：%d (%v)", fields, err)
	}
}

// TestOpenUpgradesVersionTwo 验证已有 Web 的 Bot 数据保留，新增导入标记表和公共字段。
func TestOpenUpgradesVersionTwo(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old, err := sql.Open("sqlite", filepath.Join(dir, "server.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = old.Close() })
	tx, err := old.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, initialSchema); err != nil {
		t.Fatal(err)
	}
	if err := migrateBotSchema(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO bots (id,kind,name,name_key,avatar,provider,selected,create_time,update_time,activity)
		VALUES ('web-id','assistant','Web 助手','web 助手','research','codex',1,100,200,200)`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	db, err := openMigrated(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != Version {
		t.Fatalf("意外的版本：%d (%v)", version, err)
	}
	var name string
	if err := db.QueryRowContext(ctx, "SELECT name FROM bots WHERE id='web-id' AND selected=1").Scan(&name); err != nil || name != "Web 助手" {
		t.Fatalf("Web 原记录未保留：%q (%v)", name, err)
	}
	var fields int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('data_imports') WHERE name IN (
		'id','revision','create_by','create_time','update_by','update_time','del_flag','status','tenant_id','order_num','remark'
	)`).Scan(&fields); err != nil || fields != 11 {
		t.Fatalf("导入表公共字段数量：%d (%v)", fields, err)
	}
}

// TestBotNativeToolsUpgrade 验证旧默认值只迁移一次，其他偏好和之后主动保存的受限策略保留。
func TestBotNativeToolsUpgrade(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "server.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `PRAGMA user_version=25;
		INSERT INTO bots (id,kind,name,name_key,avatar,provider,selected,create_time,update_time,activity)
		VALUES ('test-bot','assistant','旧助手','旧助手','research','codex',1,1,1,1);
		INSERT INTO bot_conversations (id,bot_id,ordinal,configuration_version,active,create_time,update_time,revision,settings_json)
		VALUES ('test-chat','test-bot',1,0,1,1,1,3,'{"fileAccess":"read-only","style":"detailed","context":false,"directory":"/work","verifiedDirectory":"/real"}');`); err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	var settings string
	var revision int
	const read = "SELECT settings_json,revision FROM bot_conversations WHERE id='test-chat'"
	if err := db.QueryRowContext(ctx, read).Scan(&settings, &revision); err != nil || revision != 4 ||
		settings != `{"fileAccess":"native","style":"detailed","context":false,"directory":"/work","verifiedDirectory":"/real"}` {
		t.Fatalf("旧会话偏好迁移结果：%s（版本 %d，错误 %v）", settings, revision, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE bot_conversations SET settings_json=json_set(settings_json,'$.fileAccess','read-only') WHERE id='test-chat'`); err != nil {
		t.Fatal(err)
	}
	if err := Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT json_extract(settings_json,'$.fileAccess') FROM bot_conversations WHERE id='test-chat'`).Scan(&settings); err != nil || settings != "read-only" {
		t.Fatalf("用户保存的受限策略被覆盖：%q (%v)", settings, err)
	}
}

// openMigrated 通过实际迁移入口升级临时数据库 fixture。
func openMigrated(ctx context.Context, root string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", filepath.Join(root, "data", "server.sqlite"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := Apply(ctx, db); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

// TestGrowthRollback 模拟升级中途索引依赖缺失，确保 v41 原库与已建结构一起回滚。
func TestGrowthRollback(t *testing.T) {
	ctx := t.Context()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(ctx, "PRAGMA application_id=0x59514D53;PRAGMA user_version=41;CREATE TABLE learning_sources(id TEXT);"); err != nil {
		t.Fatal(err)
	}
	if err = Apply(ctx, db); err == nil {
		t.Fatal("应拒绝缺少字段的库")
	}
	var version, tables int
	if err = db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE name IN ('main_bot_proactive_settings','memory_usage_feedback')").Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if version != 41 || tables != 0 {
		t.Fatal(version, tables)
	}
}
