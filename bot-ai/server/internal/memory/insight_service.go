package memory

import (
	"context"
	"database/sql"
	"slices"
	"strconv"
	"strings"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/conversation"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/memory/insights"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage/space"
)

// Insights 只允许设置页选择项目，聊天摘要及逐轮反馈必须反查真实会话。
//
// view,err:=svc.Insights(ctx,memory.InsightQuery{Scope:key,Section:memory.GrowthSection})
func (s *Service) Insights(ctx context.Context, q InsightQuery) (out InsightView, err error) {
	now := time.Now()
	out.At = now.UnixMilli()
	out.Current = insights.Week(now)
	timeout := 5 * time.Second
	if q.Section == GrowthSection {
		if _, used := s.growthLocks.LoadOrStore(q.Scope, true); used {
			return out, ErrConflict
		}
		defer s.growthLocks.Delete(q.Scope)
	}
	if q.Session != "" && q.Section == OverviewSection && !q.All {
		timeout = 200 * time.Millisecond
	}
	call, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	err = s.repo.insightRead(call, q, now, &out)
	return
}

// paginate 对同一快照内的列表分页，过滤条件或顺序变更使旧游标失效。
func paginate(out *InsightView, q InsightQuery) error {
	cursor := q.After
	q.After = ""
	if q.Session != "" && q.Section == OverviewSection && !q.All {
		out.Items = out.Items[:min(len(out.Items), 1)]
		return nil
	}
	var ids []string
	for _, v := range out.Items {
		ids = append(ids, v.ID)
	}
	for _, v := range out.Uses {
		ids = append(ids, v.ID)
	}
	for _, v := range out.Edges {
		ids = append(ids, v.ID)
	}
	for _, v := range out.Evidence {
		ids = append(ids, v.ID)
	}
	for _, v := range out.Checks {
		ids = append(ids, v.Origin+v.Name)
	}
	limit := max(len(out.Evidence), len(out.Items), len(out.Edges), len(out.Uses), len(out.Checks))
	offset := 0
	hash := digest([]any{q, ids})
	if cursor != "" {
		left, right, _ := strings.Cut(cursor, ".")
		n, e := strconv.Atoi(left)
		if e != nil || right != hash || n < 0 || n >= limit || n%20 != 0 {
			return ErrConflict
		}
		offset = n
	}
	if offset+20 < limit {
		out.Next = strconv.Itoa(offset+20) + "." + hash
	}
	out.Evidence = window(out.Evidence, offset)
	out.Uses = window(out.Uses, offset)
	out.Items = window(out.Items, offset)
	out.Edges = window(out.Edges, offset)
	out.Checks = window(out.Checks, offset)
	return nil
}

// window 每类明细最多二十项。
func window[T any](a []T, n int) []T { return a[min(len(a), n):min(len(a), n+20)] }

// ChangeInsight 校验动作身份、空间和范围后，在一个事务内提交用户选择及幂等结果。
func (s *Service) ChangeInsight(ctx context.Context, c insights.Command) (Result, error) {
	if !conversation.ValidID(c.RequestID) || c.Version < 0 || !strings.HasPrefix(c.Scope, "workspace:") {
		return Result{}, ErrInput
	}
	if space.Critical(space.Free(s.root)) && c.Action != insights.Unlink && c.Action != insights.Clear {
		return Result{}, ErrSpace
	}
	return s.repo.insightChange(ctx, c, time.Now())
}

// prepareGrowth 根据服务端日历对照两周，先计算总数，再按筛选项显示明细。
func prepareGrowth(ctx context.Context, tx *sql.Tx, q InsightQuery, now time.Time, out *InsightView) error {
	if q.Week == "" {
		q.Week = insights.Week(now.AddDate(0, 0, -7))
	}
	day, ok := insights.Monday(q.Week)
	if !ok {
		return ErrInput
	}
	start, end := day.UnixMilli(), day.AddDate(0, 0, 7).UnixMilli()
	previous := day.AddDate(0, 0, -7)
	cur, e := uses(ctx, tx, q, start, end, "")
	if e != nil {
		return e
	}
	prior, e := uses(ctx, tx, q, previous.UnixMilli(), start, "")
	if e != nil {
		return e
	}
	out.Totals = insights.Count(q.Week, cur)
	out.Previous = insights.Count(insights.Week(previous), prior)
	switch q.Metric {
	case "", insights.All:
	case insights.Rated, insights.Unrated, insights.Useful, insights.Unsuitable:
		cur = slices.DeleteFunc(cur, func(v insights.Use) bool {
			switch q.Metric {
			case insights.Rated:
				return v.Rating == ""
			case insights.Unrated:
				return v.Rating != ""
			case insights.Useful:
				return v.Rating != insights.Helpful
			default:
				return v.Rating != insights.Negative
			}
		})
	default:
		return ErrInput
	}
	out.Uses = cur
	out.Checks, e = checks(ctx, tx, q.Scope, start, end)
	out.CheckTotals = insights.SummarizeChecks(out.Checks)
	return e
}
