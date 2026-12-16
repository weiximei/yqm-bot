package dialogue

import (
	"context"
	"encoding/json"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/graph"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
)

// NodeHistory 保存节点在指定计划修订中的最终可见投影，保留重试前的原轮次和答复。
type NodeHistory struct {
	// Revision 是该条记录所属的计划版本。
	Revision int `json:"planRevision"`
	// Phase 包括跳过、依赖阻断等图特有阶段。
	Phase graph.Phase `json:"nodePhase"`
	// Step 是对外可见的业务步骤，不含原生回答及私有参数。
	Step task.Step `json:"step"`
}

// RunPage 返回运行所属任务及最多三十个已提交节点，按较新修订优先。
type RunPage struct {
	// View 是该次运行保存的公开任务投影。
	task.View
	// RetryOf 指向本任务上一次运行。
	RetryOf string `json:"retryOfRunId,omitempty"`
	// Nodes 只包含本次运行的节点。
	Nodes []NodeHistory `json:"nodes"`
	// Before 为不含边界的前页游标，零代表没有前页。
	Before int64 `json:"before,string"`
}

// RunHistory 在一致事务中校验任务归属、读取投影与历史节点。
func (r Repository) RunHistory(ctx context.Context, id, run string, before int64) (RunPage, error) {
	page := RunPage{Nodes: []NodeHistory{}}
	err := r.Write(ctx, func(w *Writer) error {
		record, err := load[task.Record](ctx, w.tx, "SELECT payload FROM workflow_runs WHERE id=? AND task_id=?", run, id)
		if err != nil {
			return err
		}
		page.View, page.RetryOf = record.View, record.RetryOf
		rows, err := w.tx.QueryContext(ctx, `SELECT n.rowid,p.number,n.phase,n.payload FROM workflow_nodes n JOIN workflow_plans p ON p.run_id=n.run_id AND n.id=p.id||':'||json_extract(n.payload,'$.nodeId') WHERE n.run_id=? AND (?=0 OR n.rowid<?) ORDER BY n.rowid DESC LIMIT 31`, run, before, before)
		if err != nil {
			return err
		}
		defer rows.Close()
		var cursor int64
		for rows.Next() {
			if len(page.Nodes) == 30 {
				page.Before = cursor
				break
			}
			var item NodeHistory
			var raw []byte
			if err := rows.Scan(&cursor, &item.Revision, &item.Phase, &raw); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &item.Step); err != nil {
				return err
			}
			page.Nodes = append(page.Nodes, item)
		}
		return rows.Err()
	})
	return page, err
}
