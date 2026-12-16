package mainbot

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/aiprofile"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
)

// TestMainBotMigrationAndRecovery 核对 v33 原库升级、两张表的公共字段以及运行恢复去重。
func TestMainBotMigrationAndRecovery(t *testing.T) {
	ctx, root := t.Context(), t.TempDir()
	db, err := sqlite.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DROP TABLE main_bot_turns; DROP TABLE main_bot_profiles; PRAGMA user_version=33`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sqlite.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, table := range []string{"main_bot_profiles", "main_bot_turns"} {
		var count int
		err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info(?) WHERE
			(name='id' AND type='TEXT' AND pk=1)
			OR (name='revision' AND type='TEXT' AND [notnull]=1)
			OR (name IN ('create_by','update_by','remark') AND type='TEXT' AND [notnull]=0)
			OR (name IN ('create_time','update_time') AND type='INTEGER' AND [notnull]=1)
			OR (name IN ('del_flag','status') AND type='TEXT' AND [notnull]=1 AND trim(dflt_value,char(39)||char(34))='0')
			OR (name='tenant_id' AND type='TEXT' AND [notnull]=1 AND trim(dflt_value,char(39)||char(34))='000000')
			OR (name='order_num' AND type='INTEGER' AND [notnull]=1 AND dflt_value='0')`, table).Scan(&count)
		if err != nil || count != 11 {
			t.Fatalf("%s 公共字段有误: %d %v", table, count, err)
		}
	}
	repo := NewRepository(db)
	if err := repo.initialize(ctx); err != nil {
		t.Fatal(err)
	}
	profile, err := repo.profile(ctx)
	if err != nil || profile.Name != "Bot" || profile.Revision != 1 {
		t.Fatalf("没有初始化默认会话: %+v %v", profile, err)
	}
	if err := repo.rename(ctx, "工作室", profile.Revision); err != nil {
		t.Fatal(err)
	}
	if err := repo.rename(ctx, "过期命名", profile.Revision); !errors.Is(err, ErrConflict) {
		t.Fatalf("应拒绝过期命名: %v", err)
	}
	input := Input{ID: uuid.NewString(), Text: "安排任务", TargetID: uuid.NewString(), NewConversation: true}
	if fresh, err := repo.accept(ctx, input); !fresh || err != nil {
		t.Fatalf("首次受理失败: %v %v", fresh, err)
	}
	if fresh, err := repo.accept(ctx, input); fresh || err != nil {
		t.Fatalf("重复受理错误: %v %v", fresh, err)
	}
	input.NewConversation = false
	if _, err := repo.accept(ctx, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("重复 ID 内容变化应冲突: %v", err)
	}
	if err := repo.save(ctx, Turn{ID: input.ID, Phase: Running, Steps: []Step{{Phase: Running, Result: "已保存的结果"}}}); err != nil {
		t.Fatal(err)
	}
	if err := repo.initialize(ctx); err != nil {
		t.Fatal(err)
	}
	saved, err := repo.profile(ctx)
	if err != nil || saved.Name != "工作室" || saved.ID != profile.ID {
		t.Fatalf("初始化覆盖了已有身份或名称: %+v %v", saved, err)
	}
	turns, _, err := repo.turns(ctx, 0)
	if err != nil || len(turns) != 1 || turns[0].Phase != Unknown || turns[0].Steps[0].Result != "已保存的结果" {
		t.Fatalf("恢复覆盖已写结果或导致任务重复: %+v %v", turns, err)
	}
}

// TestMainBotDefaultNameUpgrade 核对旧默认名升级，以及用户改用或改回任意名称时的保留规则。
func TestMainBotDefaultNameUpgrade(t *testing.T) {
	for _, tc := range []struct {
		label        string
		oldName      string
		oldRevision  int
		wantName     string
		wantRevision int
	}{
		{"未改名", "YQM Bot", 1, "Bot", 2},
		{"自定义名称", "工作室", 2, "工作室", 2},
		{"主动改回旧默认名", "YQM Bot", 3, "YQM Bot", 3},
	} {
		t.Run(tc.label, func(t *testing.T) {
			ctx, root := t.Context(), t.TempDir()
			db, err := sqlite.Open(ctx, root)
			if err != nil {
				t.Fatal(err)
			}
			_, seedErr := db.ExecContext(ctx, `INSERT INTO main_bot_profiles(id,display_name,revision,create_time,update_time)
				VALUES(?,?,?,1,1); PRAGMA user_version=34`, profileID, tc.oldName, tc.oldRevision)
			if err := errors.Join(seedErr, db.Close()); err != nil {
				t.Fatal(err)
			}
			db, err = sqlite.Open(ctx, root)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			profile, err := NewRepository(db).profile(ctx)
			if err != nil || profile.ID != profileID || profile.Name != tc.wantName || profile.Revision != tc.wantRevision {
				t.Fatalf("升级后的主对话有误: %+v %v", profile, err)
			}
		})
	}
}

// TestModelSelectionRetryUsesAcceptedSnapshot 核对执行结算后仍按首次模型选择去重。
func TestModelSelectionRetryUsesAcceptedSnapshot(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	repo := NewRepository(db)
	selection := ModelSelection{
		Selection:   aiprofile.Selection{Provider: ai.ProviderCodex},
		Preferences: ai.Preferences{Model: "fixture-pro", Effort: ai.EffortHigh},
	}
	input := Input{ID: uuid.NewString(), Text: "介绍一下你自己", Model: &selection}
	if fresh, err := repo.accept(ctx, input); !fresh || err != nil {
		t.Fatalf("首次提交未受理: %v %v", fresh, err)
	}
	if err := repo.save(ctx, Turn{ID: input.ID, Phase: Succeeded, model: input.Model}); err != nil {
		t.Fatal(err)
	}
	if fresh, err := repo.accept(ctx, input); fresh || err != nil {
		t.Fatalf("相同模型重试应复用原轮次: %v %v", fresh, err)
	}
	other := selection
	other.Preferences.Effort = ai.EffortLow
	input.Model = &other
	if _, err := repo.accept(ctx, input); !errors.Is(err, ErrConflict) {
		t.Fatalf("同一请求切换思考等级应返回冲突: %v", err)
	}
}

// TestHistoricalReply 核对旧记录展示修复，保留规划、非协议正文及其他尾随内容。
func TestHistoricalReply(t *testing.T) {
	const raw = `{"reply":"第一行\n第二行","steps":[]}`
	const warning = "\n\n> **Warning:** CLI compatibility notice"
	for _, text := range []string{raw + warning, "```json\n" + raw + "\n```" + warning, raw + warning + "\n> more", raw + warning + warning} {
		if got := HistoricalReply(text); got != "第一行\n第二行" {
			t.Fatalf("历史正文未恢复: %q", got)
		}
	}
	for _, text := range []string{raw, "说明" + warning, raw + warning + "\n{}", `{"reply":"计划","steps":[{"targetId":"other"}]}` + warning} {
		if got := HistoricalReply(text); got != text {
			t.Fatalf("误改历史内容: %q", got)
		}
	}
}
