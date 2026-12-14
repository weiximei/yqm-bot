package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite/internal/migrations"
)

// TestOpenInitializesAndReopens 检查初次迁移可提交，重启继续读取同一个库。
func TestOpenInitializesAndReopens(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "工作台 数据#甲")
	for range 2 {
		db, err := Open(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		var id, version int
		if err := db.QueryRowContext(ctx, "PRAGMA application_id").Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		if id != migrations.ApplicationID || version != migrations.Version {
			t.Fatalf("意外的应用标识或版本：%#x, %d", id, version)
		}
	}
}

// TestOpenUpgradesBotContextV16 验证 v15 升级添加摘要表及公共字段，并保留原始引用。
func TestOpenUpgradesBotContextV16(t *testing.T) {
	ctx, root := t.Context(), t.TempDir()
	db, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE bot_context_snapshots;
		PRAGMA user_version=15;
		INSERT INTO bots(id,kind,name,name_key,avatar,provider,create_time,update_time,activity)
		VALUES('bot','assistant','助手','助手','research','codex',1,1,1);
		INSERT INTO bot_conversations(id,bot_id,ordinal,configuration_version,create_time,update_time)
		VALUES('thread','bot',0,1,1,1);
		INSERT INTO bot_messages(id,conversation_id,sequence,role,body,create_time,update_time,quoted_message_id)
		VALUES('old','thread',1,'user','保留原文',1,1,NULL),('follow','thread',2,'user','引用原文',2,2,'old');`); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var count int
	err = db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('bot_context_snapshots') WHERE
		(name='id' AND type='TEXT' AND pk=1 AND [notnull]=1)
		OR (name IN ('revision','create_by','update_by','remark') AND type='TEXT' AND [notnull]=0)
		OR (name IN ('create_time','update_time') AND type='INTEGER' AND [notnull]=1)
		OR (name IN ('del_flag','status') AND type='TEXT' AND [notnull]=1 AND trim(dflt_value,char(39)||char(34))='0')
		OR (name='tenant_id' AND type='TEXT' AND [notnull]=1 AND trim(dflt_value,char(39)||char(34))='000000')
		OR (name='order_num' AND type='INTEGER' AND [notnull]=1 AND dflt_value='0')`).Scan(&count)
	if err != nil || count != 11 {
		t.Fatalf("摘要表公共字段有误：%d (%v)", count, err)
	}
	var original, quote string
	err = db.QueryRowContext(ctx, `SELECT source.body,m.quoted_message_id FROM bot_messages m
		JOIN bot_messages source ON m.quoted_message_id=source.id WHERE m.id='follow'`).Scan(&original, &quote)
	if err != nil || original != "保留原文" || quote != "old" {
		t.Fatalf("升级后原始引用或正文不符：%q %q (%v)", original, quote, err)
	}
}

// TestOpenPreservesForeignDatabase 捕捉错把已有 Desktop 格式当作 Go Server 数据库的回归。
func TestOpenPreservesForeignDatabase(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "server.sqlite")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec("PRAGMA application_id = 0x59514D42; PRAGMA user_version = 3; CREATE TABLE history (id TEXT)"); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if db, err := Open(context.Background(), root); err == nil {
		db.Close()
		t.Fatal("错误接受了 Desktop 数据库")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("拒绝数据库时修改了原文件")
	}
}

// TestOpenRejectsUnmarkedNonemptyDatabase 验证形似 SQLite 内部名的普通表仍受保护。
func TestOpenRejectsUnmarkedNonemptyDatabase(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "server.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, createErr := db.Exec("CREATE TABLE sqliteHistory (id TEXT)")
	if err := errors.Join(createErr, db.Close()); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(context.Background(), root); err == nil {
		db.Close()
		t.Fatal("错误接受了非空、未标识的数据库")
	}
}

// TestOpenUpgradesNativeContinuationPreservesTurns 验证 v12 已保存轮次升级后保留正文，并保留 11 个公共字段。
func TestOpenUpgradesNativeContinuationPreservesTurns(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	db, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO agent_sessions(id,workspace_id,provider,title,create_time,update_time)
			VALUES('native-old-session','','codex','旧对话',100,100);
		INSERT INTO agent_turns(id,session_id,request,reply,state,deadline,provider,model,directory,create_time,update_time)
			VALUES('native-old-turn','native-old-session','旧输入','旧回复','completed',150,'codex','','',100,100);
		ALTER TABLE agent_turns DROP COLUMN native_id;
		ALTER TABLE agent_turns DROP COLUMN native_scope;
		ALTER TABLE agent_turns DROP COLUMN native_inputs;
		ALTER TABLE bot_chat_replies DROP COLUMN native_id;
		ALTER TABLE bot_chat_replies DROP COLUMN native_scope;
		ALTER TABLE bot_chat_replies DROP COLUMN native_inputs;
		PRAGMA user_version = 12;
	`); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	migrated, err := Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer migrated.Close()
	var reply, identity, scope, inputs string
	if err := migrated.QueryRowContext(ctx, `SELECT reply,native_id,native_scope,native_inputs FROM agent_turns WHERE id='native-old-turn'`).
		Scan(&reply, &identity, &scope, &inputs); err != nil || reply != "旧回复" || identity != "" || scope != "" || inputs != "[]" {
		t.Fatalf("原有轮次未按 v13 保留: %q, %q, %q, %q (%v)", reply, identity, scope, inputs, err)
	}
	var fields int
	if err := migrated.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('bot_chat_replies') WHERE name IN (
		'id','revision','create_by','create_time','update_by','update_time','del_flag','status','tenant_id','order_num','remark'
	)`).Scan(&fields); err != nil || fields != 11 {
		t.Fatalf("回复表公共字段数量：%d (%v)", fields, err)
	}
}
