package desktopimport

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
)

// TestImportDesktopHistoryAfterBotImport 覆盖旧版本已导入 Bot 后补录消息、分页与原库保护。
func TestImportDesktopHistoryAfterBotImport(t *testing.T) {
	root := t.TempDir()
	path := createDesktopFixture(t, root, 3, fixtureFirst)
	db, lib := openDB(t, root)
	if count, err := lib.ImportDesktop(t.Context(), root); err != nil || count != 4 {
		t.Fatalf("准备已导入的目录：%d (%v)", count, err)
	}
	addDesktopHistoryFixture(t, path)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if count, err := lib.ImportDesktopHistory(t.Context(), root, false); err != nil || count != 3 {
		t.Fatalf("接续会话：%d (%v)", count, err)
	}
	solo, err := lib.Conversations(t.Context(), fixtureFirst)
	if err != nil || len(solo) != 2 || !solo[0].Active || solo[0].Ordinal != 1 || solo[1].MessageCount != 25 {
		t.Fatalf("单聊归属、选中或会话边界错误：%+v (%v)", solo, err)
	}
	newest, err := lib.Messages(t.Context(), fixtureFirst, solo[1].ID, 0)
	if err != nil || len(newest.Messages) != 20 || newest.Before != 6 || newest.Messages[0].Body != "单聊 05" {
		t.Fatalf("最新页：%+v (%v)", newest, err)
	}
	oldest, err := lib.Messages(t.Context(), fixtureFirst, solo[1].ID, newest.Before)
	if err != nil || len(oldest.Messages) != 5 || oldest.Before != 0 || oldest.Messages[0].Body != "单聊 00" || oldest.Messages[0].SentAt != nil {
		t.Fatalf("更早页：%+v (%v)", oldest, err)
	}
	group, err := lib.Messages(t.Context(), fixtureGroup, fixtureGroup+":0", 0)
	if err != nil {
		t.Fatal(err)
	}
	var bodies []string
	for _, item := range group.Messages {
		bodies = append(bodies, item.Body)
	}
	if !slices.Equal(bodies, []string{"新式群原文", "第一位回复", "第二位回复", "旧群用户原文", "旧群回复 A", "旧群回复 B", "旧格式独立群消息", "群聊助手回复"}) ||
		group.Messages[1].Speaker != "第一位的历史名称" || group.Messages[1].SpeakerAvatar != bot.AvatarWriter || group.Messages[7].Speaker != "群聊助手" {
		t.Fatalf("群聊去重、顺序或发言人错误：%+v", group)
	}
	if _, err := lib.Messages(t.Context(), fixtureFirst, fixtureGroup+":0", 0); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("其他 Bot 能读取群聊：%v", err)
	}
	view, err := lib.List(t.Context(), catalog.Query{})
	if err != nil || !view.Catalog[0].HasHistory {
		t.Fatalf("侧栏缺少历史状态：%+v (%v)", view, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	_, lib = openDB(t, root)
	if count, err := lib.ImportDesktopHistory(t.Context(), root, false); err != nil || count != 0 {
		t.Fatalf("重启重复导入：%d (%v)", count, err)
	}
	group, err = lib.Messages(t.Context(), fixtureGroup, fixtureGroup+":0", 0)
	if err != nil || len(group.Messages) != 8 {
		t.Fatalf("重启后群聊记录：%+v (%v)", group, err)
	}
	if err := lib.Remove(t.Context(), fixtureGroup, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Conversations(t.Context(), fixtureGroup); !errors.Is(err, bot.ErrMissing) {
		t.Fatalf("已删除群聊仍展示历史：%v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("源库文件发生变化：%v", err)
	}
}

// TestImportDesktopHistoryRollsBack 验证消息写入中断后既不保留会话半成品，也不写完成标记。
func TestImportDesktopHistoryRollsBack(t *testing.T) {
	root := t.TempDir()
	path := createDesktopFixture(t, root, 3, fixtureFirst)
	addDesktopHistoryFixture(t, path)
	db, lib := openDB(t, root)
	if count, err := lib.ImportDesktop(t.Context(), root); err != nil || count != 4 {
		t.Fatalf("准备目录：%d (%v)", count, err)
	}
	if _, err := db.ExecContext(t.Context(), `CREATE TRIGGER history_test_fail BEFORE INSERT ON bot_messages
		WHEN new.body='第一位回复' BEGIN SELECT RAISE(ABORT,'测试历史失败'); END`); err != nil {
		t.Fatal(err)
	}
	if count, err := lib.ImportDesktopHistory(t.Context(), root, true); err == nil || count != 0 {
		t.Fatalf("模拟故障未失败：%d (%v)", count, err)
	}
	var count int
	if err := db.QueryRowContext(t.Context(), `SELECT (SELECT count(*) FROM bot_conversations)+
		(SELECT count(*) FROM bot_messages)+(SELECT count(*) FROM data_imports WHERE id=?)`, desktopHistoryImportID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("故障后残留导入记录：%d (%v)", count, err)
	}
	if _, err := db.ExecContext(t.Context(), "DROP TRIGGER history_test_fail"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if count, err := lib.ImportDesktopHistory(t.Context(), root, false); err != nil || count != 3 {
		t.Fatalf("重试时未使用已保存的原备份：%d (%v)", count, err)
	}
}

// TestImportDesktopHistoryVersionOne 验证旧库尚无群消息表时，仍可去重群成员运行的用户副本。
func TestImportDesktopHistoryVersionOne(t *testing.T) {
	root := t.TempDir()
	path := createDesktopFixture(t, root, 1, fixtureFirst)
	addDesktopHistoryFixture(t, path)
	old, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, editErr := old.ExecContext(t.Context(), "DROP TABLE group_messages; DELETE FROM messages WHERE id='new-round'")
	if err := errors.Join(editErr, old.Close()); err != nil {
		t.Fatal(err)
	}
	_, lib := openDB(t, root)
	if _, err := lib.ImportDesktop(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.ImportDesktopHistory(t.Context(), root, true); err != nil {
		t.Fatal(err)
	}
	group, err := lib.Messages(t.Context(), fixtureGroup, fixtureGroup+":0", 0)
	if err != nil || len(group.Messages) != 6 || group.Messages[0].Body != "成员分发副本 A" {
		t.Fatalf("版本 1 群聊兼容错误：%+v (%v)", group, err)
	}
}

// addDesktopHistoryFixture 使用 Desktop 的实际关系和 JSON 字段构造单聊、群聊和 Agent 隔离样本。
func addDesktopHistoryFixture(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// exec 使用当前夹具连接和测试生命周期，失败立即阻止导入验收。
	exec := func(query string, args ...any) {
		if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`DROP TABLE messages;
		CREATE TABLE conversations(workspace TEXT,id TEXT,owner_id TEXT,ordinal INTEGER,configuration_version INTEGER);
		CREATE TABLE messages(workspace TEXT,conversation_id TEXT,id TEXT,sequence INTEGER,role TEXT,source TEXT,content TEXT,run_id TEXT);
		CREATE TABLE runs(workspace TEXT,id TEXT,owner_id TEXT,conversation_id TEXT,started_at INTEGER,data_json TEXT);
		CREATE TABLE group_messages(workspace TEXT,id TEXT,conversation_id TEXT,owner_id TEXT,created_at INTEGER,data_json TEXT);`)
	solo, second, group := fixtureFirst+":0", fixtureFirst+":1", fixtureGroup+":0"
	exec(`INSERT INTO conversations VALUES('bot',?,?,0,1),('bot',?,?,1,2),('bot',?,?,0,1),('agent','same-id','shared-id',0,1)`,
		solo, fixtureFirst, second, fixtureFirst, group, fixtureGroup)
	exec("INSERT INTO metadata VALUES(?, '1')", "bot-active-conversation:"+fixtureFirst)
	for seq := range 25 {
		exec("INSERT INTO messages VALUES('bot',?,?,?,'user','legacy',?,NULL)", solo, fmt.Sprintf("legacy:%d", seq), seq, fmt.Sprintf("单聊 %02d", seq))
	}
	exec("INSERT INTO messages VALUES('bot',?,'legacy:0',0,'user','legacy','活动单聊',NULL),('agent',?,'legacy:0',0,'user','legacy','Agent 隔离',NULL)", second, second)
	exec(`INSERT INTO group_messages VALUES('bot','new-round',?,?,300,'{"message":{"text":"新式群原文"}}'),
		('bot','missing-index',?,?,400,'{"message":{"text":"旧格式独立群消息","hostReply":{"text":"群聊助手回复","createdAt":410}}}')`, group, fixtureGroup, group, fixtureGroup)
	exec(`INSERT INTO runs VALUES
		('bot','r1',?,?,310,'{"group":{"roundId":"new-round"},"configuration":{"name":"第一位的历史名称","avatar":"writer"},"finishedAt":311}'),
		('bot','r2',?,?,320,'{"group":{"roundId":"new-round"},"configuration":{"name":"第二位"}}'),
		('bot','r3',?,?,330,'{"group":{"roundId":"old-round"}}'),
		('bot','r4',?,?,340,'{"group":{"roundId":"old-round"}}')`, fixtureGroup, group, fixtureGroup, group, fixtureGroup, group, fixtureGroup, group)
	exec(`INSERT INTO messages VALUES
		('bot',?1,'new-round',1,'user','run','新式群原文',NULL),
		('bot',?1,'r1:user',2,'user','run','成员分发副本 A','r1'),('bot',?1,'r1:assistant',3,'assistant','run','第一位回复','r1'),
		('bot',?1,'r2:user',4,'user','run','成员分发副本 B','r2'),('bot',?1,'r2:assistant',5,'assistant','run','第二位回复','r2'),
		('bot',?1,'r3:user',6,'user','run','旧群用户原文','r3'),('bot',?1,'r3:assistant',7,'assistant','run','旧群回复 A','r3'),
		('bot',?1,'r4:user',8,'user','run','旧群重复原文','r4'),('bot',?1,'r4:assistant',9,'assistant','run','旧群回复 B','r4')`, group)
}
