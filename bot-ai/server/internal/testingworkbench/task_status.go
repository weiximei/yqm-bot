package testingworkbench

import (
	"context"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/workbench/taskstatus"
)

// DesktopTasks 读取有界的运行摘要。即时人工输入只投影其存在性。
//
//	tasks, err := service.DesktopTasks(ctx)
func (s *Service) DesktopTasks(ctx context.Context) ([]taskstatus.Task, error) {
	records, err := s.repo.desktopTasks(ctx)
	if err != nil {
		return nil, err
	}
	tasks := make([]taskstatus.Task, 0, len(records))
	for _, record := range records {
		item := record.item
		switch record.status {
		case Queued:
			item.State = taskstatus.Queued
		case Running, Stopping:
			item.State = taskstatus.Running
		case Passed:
			item.State = taskstatus.Done
		case Failed, Blocked:
			item.State = taskstatus.Failed
		case Canceled, Interrupted:
			item.State = taskstatus.Stopped
		default:
			continue
		}
		tasks = append(tasks, item)
	}
	// 执行器可能持有运行锁写入同一连接。Repository 已关闭读取后再拿运行锁。
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range tasks {
		if session := s.live[tasks[i].ID]; tasks[i].State == taskstatus.Running && session != nil && session.view.Manual != nil {
			tasks[i].State = taskstatus.Input
		}
	}
	return tasks, nil
}

// desktopTaskRecord 是不含用例内容或输入的运行投影，保留持久状态以供 Service 分类。
type desktopTaskRecord struct {
	item   taskstatus.Task
	status Outcome
}

// desktopTasks 从报告只读取标识和计数。浏览器现场和步骤输入不会传入工作台。
func (repo *Repository) desktopTasks(ctx context.Context) ([]desktopTaskRecord, error) {
	rows, err := repo.db.QueryContext(ctx, `WITH candidates AS (
		SELECT body,update_time FROM testing_documents WHERE kind=? AND del_flag='0'
		ORDER BY (json_extract(body,'$.status') IN (?,?,?)) DESC, update_time DESC,id LIMIT ?
	)
	SELECT json_extract(c.body,'$.id'),json_extract(c.body,'$.start.projectId'),
		substr(json_extract(c.body,'$.name'),1,96),
		substr(concat_ws(' · ',nullif(json_extract(p.body,'$.name'),''),nullif(json_extract(c.body,'$.environment.name'),'')),1,80),
		json_extract(c.body,'$.status'),coalesce(CAST(unixepoch(json_extract(c.body,'$.finished'),'subsec')*1000 AS INTEGER),c.update_time),
		coalesce((SELECT sum(json_array_length(value,'$.steps')) FROM json_each(c.body,'$.batches')),0),
		coalesce(json_array_length(c.body,'$.results'),0)
	FROM candidates c LEFT JOIN testing_documents p
		ON p.id=(?||':'||json_extract(c.body,'$.start.projectId')) AND p.kind=? AND p.del_flag='0'`,
		runDoc, Queued, Running, Stopping, taskstatus.SourceLimit, projectDoc, projectDoc)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tasks []desktopTaskRecord
	for rows.Next() {
		record := desktopTaskRecord{item: taskstatus.Task{Source: taskstatus.Testing}}
		item := &record.item
		if err := rows.Scan(&item.ID, &item.Owner, &item.Title, &item.Detail, &record.status, &item.Updated, &item.Steps, &item.Completed); err != nil {
			return nil, err
		}
		item.Key = item.ID
		tasks = append(tasks, record)
	}
	return tasks, rows.Err()
}
