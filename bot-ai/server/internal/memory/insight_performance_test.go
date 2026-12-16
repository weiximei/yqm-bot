package memory

import (
	"database/sql"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/insights"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// TestInsightScale 用隔离库生成一万条项目记忆及发送版本，观察分页、摘要和并发受理写入。
func TestInsightScale(t *testing.T) {
	if testing.Short() {
		t.Skip("跳过批量造数")
	}
	ctx := t.Context()
	s := fixture(t)
	target, scope := adoptionProject(t, s)
	now := time.Now()
	var ids []string
	for range 100 {
		ids = append(ids, checkTurn(t, s, target, now.UnixMilli(), 0))
	}
	err := storage.Write(ctx, s.repo.db, func(tx *sql.Tx) error {
		for _, stmt := range []string{
			`WITH RECURSIVE row(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM row WHERE n<10000)
 INSERT INTO memories(id,scope,title,statement,revision,pinned,paused,origin,create_time,update_time,status)
 SELECT 'bulk'||n,?,'测试规则'||n,'仅限本次验证',1,0,0,'',1,1,'create' FROM row`,
			`INSERT INTO memory_versions(id,memory_id,payload,create_time,update_time,order_num)
 SELECT id,id,json_object('id',id,'scope',scope,'title',title,'statement',statement,'version',1,'action',status),1,1,1 FROM memories WHERE scope=?`,
		} {
			if _, e := tx.ExecContext(ctx, stmt, scope); e != nil {
				return e
			}
		}
		_, e := tx.ExecContext(ctx, `INSERT INTO memory_usage(id,memory_id,turn,version,reason,connection,sent,create_time,update_time)
 SELECT id,id,json_extract(?, '$[' || (rowid%100) || ']'),1,?,'codex',1,1,1 FROM memories WHERE scope=?`, encoded(ids), keyword, scope)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ChangeInsight(ctx, insights.Command{Scope: scope, Action: insights.Configure, RequestID: uuid.NewString(), Enabled: true}); err != nil {
		t.Fatal(err)
	}
	var times []time.Duration
	for range 20 {
		start := time.Now()
		if _, err = s.Insights(ctx, InsightQuery{Kind: AgentSession, Section: OverviewSection, Session: target.Session}); err != nil {
			t.Fatal(err)
		}
		times = append(times, time.Since(start))
	}
	slices.Sort(times)
	start := time.Now()
	pending := make(chan error, 1)
	go func() {
		v, e := s.Insights(ctx, InsightQuery{Section: GrowthSection, Week: insights.Week(now), Scope: scope})
		if e == nil && (v.Totals.Tasks != 100 || v.Totals.Count != 10000 || len(v.Uses) != 20 || v.Next == "") {
			e = ErrConflict
		}
		pending <- e
	}()
	time.Sleep(10 * time.Millisecond)
	write := time.Now()
	checkTurn(t, s, target, now.UnixMilli(), 0)
	elapsed := time.Since(write)
	if e := <-pending; e != nil {
		t.Fatal(e)
	}
	t.Logf("摘要 P95 %v，周报及并发写入 %v，写入 %v", times[18], time.Since(start), elapsed)
}
