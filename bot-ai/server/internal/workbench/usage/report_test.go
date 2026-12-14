package usage

import (
	"fmt"
	"testing"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/sqlite"
)

// TestUsageReportWindowAndPagination 覆盖跨夏令时、超过旧 100 条明细的真实汇总、未知费用和分页。
func TestUsageReportWindowAndPagination(t *testing.T) {
	ctx := t.Context()
	db, err := sqlite.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 7, 12, 0, 0, 0, location)
	start := now.AddDate(0, 0, -6)
	start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, location)
	for i := range 52 {
		session := fmt.Sprintf("session-%02d", i)
		if _, err := db.ExecContext(ctx, `INSERT INTO agent_sessions(id,workspace_id,provider,title,create_time,update_time) VALUES(?,?,?,?,?,?)`,
			session, "", ai.ProviderCodex, session, start.UnixMilli(), start.UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	insert := func(id, session string, stamp time.Time, provider ai.Provider, cli ai.CatalogID, input, output, cached, cost any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `INSERT INTO agent_turns(id,session_id,request,state,deadline,provider,model,directory,create_time,update_time,usage_cli,input_tokens,output_tokens,cached_tokens,cost_micro_usd)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			id, session, "fixture", conversation.TurnCompleted, stamp.UnixMilli(), provider, "", "", stamp.UnixMilli(), stamp.UnixMilli(),
			cli, input, output, cached, cost); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 104 {
		stamp := start.Add(time.Duration(i) * time.Minute)
		insert(fmt.Sprintf("turn-%03d", i), fmt.Sprintf("session-%02d", i%52), stamp, ai.ProviderCodex, "", 20, 8, 2, nil)
	}
	insert("pi", "session-51", now, ai.ProviderExternal, ai.CatalogPi, 30, 2, 4, 0)
	insert("outside", "session-00", start.Add(-time.Millisecond), ai.ProviderCodex, "", 999, 999, nil, 99)
	insert("future", "session-00", now.Add(time.Millisecond), ai.ProviderClaude, "", 999, 999, nil, 99)

	service := New(db)
	query := UsageReportQuery{Days: 7, Zone: location.String(), Page: 2}
	report, err := service.usageReport(ctx, query, now)
	if err != nil {
		t.Fatal(err)
	}
	if report.Runs != 105 || report.Sessions != 52 || report.AgentSessions != 52 || report.BotSessions != 0 ||
		report.CostReports != 1 || report.CostSessions != 1 || report.CostMicroUSD == nil || *report.CostMicroUSD != 0 ||
		report.InputTokens == nil || *report.InputTokens != 2110 || report.Page != 2 || len(report.Rows) != 2 {
		t.Fatalf("用量汇总、去重和分页错误: %+v", report)
	}
	if len(report.Dates) != 7 || report.Dates[0].Date != "2026-11-01" || report.Dates[0].Runs != 104 ||
		report.Dates[1].Runs != 0 || report.Dates[6].Date != "2026-11-07" || report.Dates[6].Runs != 1 {
		t.Fatalf("日历日统计错误: %+v", report.Dates)
	}
	query.CLI, query.Source = ai.CatalogPi, UsageAgent
	report, err = service.usageReport(ctx, query, now)
	if err != nil || report.Runs != 1 || len(report.CLIs) != 2 || len(report.Providers) != 1 ||
		len(report.Rows) != 1 || report.Page != 1 || report.Rows[0].CLIs[0] != ai.CatalogPi {
		t.Fatalf("CLI 筛选及页码收敛错误: %+v, %v", report, err)
	}
	query.Source = UsageBot
	report, err = service.usageReport(ctx, query, now)
	if err != nil || report.Runs != 0 || report.CostMicroUSD != nil || report.InputTokens != nil || len(report.Rows) != 0 {
		t.Fatalf("空结果计量错误: %+v, %v", report, err)
	}
}
