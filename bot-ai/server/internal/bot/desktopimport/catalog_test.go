package desktopimport

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/catalog"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/bot/history"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
)

const (
	// fixtureFirst 是第一位独立助手的 Desktop 身份。
	fixtureFirst = "11111111-1111-4111-8111-111111111111"
	// fixtureSecond 是第二位独立助手的 Desktop 身份。
	fixtureSecond = "22222222-2222-4222-8222-222222222222"
	// fixtureGroup 是固定群组身份。
	fixtureGroup = "33333333-3333-4333-8333-333333333333"
	// fixtureDeleted 是已软删除的旧助手身份。
	fixtureDeleted = "44444444-4444-4444-8444-444444444444"
)

// TestImportDesktopCopiesOnce 验证配置、群关系、选中和软删除接续及重启幂等。
func TestImportDesktopCopiesOnce(t *testing.T) {
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), ".yqm-bot #接续")
	path := createDesktopFixture(t, root, 3, fixtureFirst)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	db, lib := openDB(t, root)
	if count, err := lib.ImportDesktop(ctx, root); err != nil || count != 4 {
		t.Fatalf("第一次导入：%d, %v", count, err)
	}
	view, err := lib.List(ctx, catalog.Query{})
	if err != nil || len(view.Catalog) != 3 || view.SelectedID != fixtureGroup || view.UnreadCount != 1 {
		t.Fatalf("导入视图：%+v (%v)", view, err)
	}
	group := view.Catalog[0]
	if group.ID != fixtureGroup || !slices.Equal(group.Members, []string{fixtureSecond, fixtureFirst}) {
		t.Fatalf("群聊或成员顺序异常：%+v", group)
	}
	form, err := lib.Detail(ctx, fixtureFirst)
	if err != nil || form.Version != 2 || form.Instructions != "保留用户指令" || form.Directory != "资料 目录" {
		t.Fatalf("导入配置：%+v (%v)", form, err)
	}
	var deleted string
	var createTime, updateTime, activity int64
	if err := db.QueryRowContext(ctx, "SELECT del_flag,create_time,update_time,activity FROM bots WHERE id=?", fixtureDeleted).
		Scan(&deleted, &createTime, &updateTime, &activity); err != nil || deleted != "1" || createTime != 100 || updateTime != 300 || activity != 200 {
		t.Fatalf("软删除或时间异常：%q %d %d %d (%v)", deleted, createTime, updateTime, activity, err)
	}
	var backup string
	if err := db.QueryRowContext(ctx, "SELECT backup FROM data_imports WHERE id=?", desktopBotImportID).Scan(&backup); err != nil {
		t.Fatal(err)
	}
	snapshot, err := sql.Open("sqlite", filepath.Join(root, filepath.FromSlash(backup)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = snapshot.Close() })
	var history string
	if err := snapshot.QueryRowContext(ctx, "SELECT content FROM messages").Scan(&history); err != nil || history != "原历史" {
		t.Fatalf("备份未保留旧历史：%q (%v)", history, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("Desktop 原库发生变化：%v", err)
	}
	if err := lib.Remove(ctx, fixtureGroup, group.Version); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	// 标记使后续启动无需读取旧库，即使文件已被移走或换成不支持的版本。
	if err := os.WriteFile(path, []byte("已替换的旧来源"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, lib = openDB(t, root)
	if count, err := lib.ImportDesktop(ctx, root); err != nil || count != 0 {
		t.Fatalf("重复启动：%d, %v", count, err)
	}
	view, err = lib.List(ctx, catalog.Query{})
	if err != nil || len(view.Catalog) != 2 || view.SelectedID == fixtureGroup {
		t.Fatalf("重启后复活已删除记录：%+v (%v)", view, err)
	}
	backups, err := os.ReadDir(filepath.Join(root, "backups"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("重复启动生成多份备份：%d (%v)", len(backups), err)
	}
}

// TestImportDesktopMergesAndRetries 核对已有 Web 数据、同名消解与写入中途失败可重试。
func TestImportDesktopMergesAndRetries(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	db, lib := openDB(t, root)
	if count, err := lib.ImportDesktop(ctx, root); err != nil || count != 0 {
		t.Fatalf("无旧库时导入：%d (%v)", count, err)
	}
	if err := lib.Save(ctx, "", catalog.Form{Kind: bot.KindAssistant, Name: "研究助手", Instructions: "Web 原指令", Avatar: bot.AvatarGeneral, Provider: bot.ProviderCodex}); err != nil {
		t.Fatal(err)
	}
	view, err := lib.List(ctx, catalog.Query{})
	if err != nil || view.SelectedID == "" {
		t.Fatalf("Web 配置未完成：%v", err)
	}
	webID := view.SelectedID
	createDesktopFixture(t, root, 1, fixtureFirst)
	if _, err := db.ExecContext(ctx, `CREATE TRIGGER import_failure BEFORE INSERT ON bots
		WHEN new.kind='group' BEGIN SELECT RAISE(ABORT,'测试事务回滚'); END`); err != nil {
		t.Fatal(err)
	}
	if count, err := lib.ImportDesktop(ctx, root); err == nil || count != 0 {
		t.Fatalf("预期中途失败，得到 %d (%v)", count, err)
	}
	var records, markers int
	if err := db.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM bots),(SELECT count(*) FROM data_imports)").Scan(&records, &markers); err != nil || records != 1 || markers != 0 {
		t.Fatalf("失败留下数据或标记：%d, %d (%v)", records, markers, err)
	}
	if _, err := db.ExecContext(ctx, "DROP TRIGGER import_failure"); err != nil {
		t.Fatal(err)
	}
	if count, err := lib.ImportDesktop(ctx, root); err != nil || count != 4 {
		t.Fatalf("修复后导入：%d (%v)", count, err)
	}
	view, err = lib.List(ctx, catalog.Query{})
	if err != nil || len(view.Catalog) != 4 || view.SelectedID != webID {
		t.Fatalf("已有 Web 选择丢失：%+v (%v)", view, err)
	}
	imported, err := lib.Detail(ctx, fixtureFirst)
	if err != nil || imported.Name != "研究助手（Desktop）" {
		t.Fatalf("同名处理异常：%+v (%v)", imported, err)
	}
	web, err := lib.Detail(ctx, webID)
	if err != nil || web.Name != "研究助手" || web.Instructions != "Web 原指令" {
		t.Fatalf("已有 Web 配置被覆盖：%+v (%v)", web, err)
	}
}

// TestImportDesktopConcurrentStarts 让两个独立连接争用同一导入标记，验证仅一个事务导入。
func TestImportDesktopConcurrentStarts(t *testing.T) {
	root := t.TempDir()
	createDesktopFixture(t, root, 2, fixtureFirst)
	db, first := openDB(t, root)
	_, second := openDB(t, root)
	type outcome struct {
		// count 是该事务导入的数量。
		count int
		// err 是启动导入错误，成功时为空。
		err error
	}
	start := make(chan struct{})
	done := make(chan outcome, 2)
	for _, library := range []*testLibrary{first, second} {
		go func() {
			<-start
			count, err := library.ImportDesktop(t.Context(), root)
			done <- outcome{count: count, err: err}
		}()
	}
	close(start)
	left, right := <-done, <-done
	if left.err != nil || right.err != nil || left.count+right.count != 4 || left.count == right.count {
		t.Fatalf("并发导入结果异常：%+v %+v", left, right)
	}
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT count(*) FROM data_imports").Scan(&count); err != nil || count != 1 {
		t.Fatalf("并发启动标记异常：%d (%v)", count, err)
	}
}

// TestImportDesktopRejectsInvalidSource 确认未知版本和失效成员引用都不会提交标记。
func TestImportDesktopRejectsInvalidSource(t *testing.T) {
	for _, tt := range []struct {
		// name 指定无效来源类型。
		name string
		// version 是模拟 Desktop 库版本。
		version int
		// member 是群内应指向第一位助手的 ID。
		member string
		// message 是预期拒绝理由。
		message string
	}{
		{"未知版本", 99, fixtureFirst, "库标识或版本不受支持"},
		{"已删除成员", 2, fixtureDeleted, "群聊成员未指向"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			createDesktopFixture(t, root, tt.version, tt.member)
			db, lib := openDB(t, root)
			if _, err := lib.ImportDesktop(t.Context(), root); err == nil || !strings.Contains(err.Error(), tt.message) {
				t.Fatalf("无效源库未明确拒绝：%v", err)
			}
			var count int
			if err := db.QueryRowContext(t.Context(), "SELECT (SELECT count(*) FROM data_imports)+(SELECT count(*) FROM bots)").Scan(&count); err != nil || count != 0 {
				t.Fatalf("失败产生数据：%d (%v)", count, err)
			}
		})
	}
}

// openDB 打开测试使用的真实 Server 库并绑定测试生命周期。
func openDB(t *testing.T, root string) (*sql.DB, *testLibrary) {
	t.Helper()
	db, err := sqlite.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, &testLibrary{botCatalog: catalog.New(db), Service: history.New(db), Importer: New(db)}
}

// createDesktopFixture 构造与 Desktop schema 字段一致的隔离来源，包含旧历史和 Agent 域数据。
func createDesktopFixture(t *testing.T, root string, version int, groupFirst string) string {
	t.Helper()
	dir := filepath.Join(root, "data")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "workbench.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), `PRAGMA application_id=0x59514D42;
		CREATE TABLE metadata(key TEXT PRIMARY KEY,value TEXT NOT NULL) STRICT;
		CREATE TABLE owners(workspace TEXT, id TEXT, entry_json TEXT, deleted_at INTEGER, PRIMARY KEY(workspace,id)) STRICT;
		CREATE TABLE configurations(workspace TEXT,owner_id TEXT,version INTEGER,data_json TEXT,PRIMARY KEY(workspace,owner_id,version)) STRICT;
		CREATE TABLE messages(content TEXT) STRICT;
		INSERT INTO messages VALUES('原历史');
		INSERT INTO owners VALUES('agent','shared-id','{}',NULL);`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "PRAGMA user_version="+strconv.Itoa(version)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "INSERT INTO metadata VALUES('selected_bot',?)", fixtureGroup); err != nil {
		t.Fatal(err)
	}
	writeDesktopFixture(t, db, fixtureFirst, "研究助手", bot.KindAssistant, 2, true, []string{}, nil)
	writeDesktopFixture(t, db, fixtureSecond, "写作助手", bot.KindAssistant, 1, false, []string{}, nil)
	writeDesktopFixture(t, db, fixtureGroup, "资料群", bot.KindGroup, 1, false, []string{fixtureSecond, groupFirst}, nil)
	writeDesktopFixture(t, db, fixtureDeleted, "旧助手", bot.KindAssistant, 1, false, []string{}, 300)
	return path
}

// writeDesktopFixture 按当前条目与配置快照两份 JSON 写入一条来源记录。
func writeDesktopFixture(t *testing.T, db *sql.DB, id, name string, kind bot.Kind, version int, unread bool, members []string, deleted any) {
	t.Helper()
	form := catalog.Form{Kind: kind, Name: name, Purpose: "源配置", Instructions: "保留用户指令", Avatar: bot.AvatarResearch,
		Provider: bot.ProviderCodex, Directory: "资料 目录", Members: members, Version: version}
	entry, err := json.Marshal(desktopEntry{Form: form, ID: id, CreatedAt: 100, UpdatedAt: 200, Unread: &unread})
	if err != nil {
		t.Fatal(err)
	}
	form.Version = 0
	snapshot, err := json.Marshal(form)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "INSERT INTO owners VALUES('bot',?,?,?)", id, string(entry), deleted); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "INSERT INTO configurations VALUES('bot',?,?,?)", id, version, string(snapshot)); err != nil {
		t.Fatal(err)
	}
}

// botCatalog 为测试夹具保留可区分的目录服务嵌入名。
type botCatalog = catalog.Service

// testLibrary 为接续测试集中装配目录、历史与启动接续入口。
type testLibrary struct {
	*botCatalog
	*history.Service
	*Importer
}
