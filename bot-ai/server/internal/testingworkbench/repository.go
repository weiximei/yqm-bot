package testingworkbench

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/storage"
)

// documentKind 是持久边界中的记录类型。
type documentKind string

const (
	// projectDoc 保存项目及其配置。
	projectDoc documentKind = "project"
	// assetDoc 保存资产草稿及不可变版本。
	assetDoc documentKind = "asset"
	// runDoc 保存运行和证据索引。
	runDoc documentKind = "run"
	// ruleDoc 保存自动触发规则。
	ruleDoc documentKind = "rule"
	// taskDoc 保存开发任务。
	taskDoc documentKind = "task"
	// linkDoc 保存会话关联。
	linkDoc documentKind = "link"
	// settingsDoc 保存全局设置。
	settingsDoc documentKind = "settings"
	// baselineDoc 保存按资产版本和视口约束的截图基准。
	baselineDoc documentKind = "baseline"
	// contextDoc 保存有界的上下文判定队列及幂等标记。
	contextDoc documentKind = "context"
	// materialDoc 保存用户选定的有界资料快照。
	materialDoc documentKind = "material"
	// coverageDoc 保存后台生成的不可变输入和建议快照。
	coverageDoc documentKind = "coverage"
	// requirementChatDoc 保存项目内的需求分析会话。
	requirementChatDoc documentKind = "requirement-chat"
	// requirementChatSourceDoc 保存独立需求会话的原件。
	requirementChatSourceDoc documentKind = "requirement-chat-source"
	// requirementChatTaskDoc 供未关联开发任务的会话复用规则核对队列。
	requirementChatTaskDoc documentKind = "requirement-chat-task"
)

// workspaceProjectsRestoreID 记录旧注册表已接续。后续启动保留用户主动解除的关联。
const workspaceProjectsRestoreID = "workspace-projects-restore-v1"

// Repository 负责测试域的数据库读写，不持有运行状态。
type Repository struct{ db *sql.DB }

// NewRepository 创建测试数据访问层。数据库由 Server 关闭。
//
//	repository := testingworkbench.NewRepository(db)
func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

// workspace 通过公共登记查询读取本机目录身份与修订。
func (r *Repository) workspace(ctx context.Context, id string) (storage.Workspace, error) {
	return storage.LookupWorkspace(ctx, r.db, id)
}

// get 解码一条属于指定类型的有效记录。
func (r *Repository) get(ctx context.Context, kind documentKind, id string, dest any) error {
	var body []byte
	err := r.db.QueryRowContext(ctx, "SELECT body FROM testing_documents WHERE kind=? AND id=? AND del_flag='0'", kind, key(kind, id)).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMissing
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(body, dest)
}

// list 读取指定类型的记录，按最新更新时间先返回。
func list[T any](ctx context.Context, r *Repository, kind documentKind, limit int) ([]T, error) {
	return listDocuments[T](ctx, r.db, kind, limit)
}

// listDocuments 使用调用方的数据库或事务快照读取指定类目的文档。
func listDocuments[T any](ctx context.Context, db storage.RowsQuerier, kind documentKind, limit int) ([]T, error) {
	rows, err := db.QueryContext(ctx, "SELECT body FROM testing_documents WHERE kind=? AND del_flag='0' ORDER BY update_time DESC, id LIMIT ?", kind, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]T, 0)
	for rows.Next() {
		var body []byte
		var item T
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// save 原子写入记录，公共修订号随每次变更递增。
func (r *Repository) save(ctx context.Context, kind documentKind, id string, value any) error {
	return saveDocument(ctx, r.db, kind, id, value)
}

// flowCandidates 读取本项目已保存的当前或历史用例，限制模型收到的候选数量。
func (r *Repository) flowCandidates(ctx context.Context, projectID string) ([]Asset, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT body FROM testing_documents WHERE kind=? AND del_flag='0'
		AND json_extract(body,'$.projectId')=? AND json_extract(body,'$.kind')=?
		AND (json_type(body,'$.current')='object' OR json_array_length(body,'$.versions')>0)
		ORDER BY update_time DESC, id LIMIT 50`, assetDoc, projectID, Case)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var assets []Asset
	for rows.Next() {
		var body []byte
		var item Asset
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &item); err != nil {
			return nil, err
		}
		assets = append(assets, item)
	}
	return assets, rows.Err()
}

// recentFailureRuns 先按项目及终态限定再取最近 200 轮，供故障归组和关联复测。
func (r *Repository) recentFailureRuns(ctx context.Context, projectID string) ([]Run, error) {
	query := `SELECT body FROM testing_documents WHERE kind=? AND del_flag='0'
		AND json_extract(body,'$.status') IN (?,?,?)`
	args := []any{runDoc, Failed, Blocked, Passed}
	if projectID != "" {
		query += " AND json_extract(body,'$.start.projectId')=?"
		args = append(args, projectID)
	}
	query += " ORDER BY json_extract(body,'$.created') DESC, id DESC LIMIT 200"
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var runs []Run
	for rows.Next() {
		var body []byte
		var run Run
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &run); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// saveLocatorRepairs 在确认目录修订仍一致的事务中保存草稿、原报告摘要及其复测记录。
func (r *Repository) saveLocatorRepairs(ctx context.Context, run Run, assets []Asset, retest Run, workspaceID string, version int64) error {
	return storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		if len(assets) > 0 {
			item, err := storage.LookupWorkspace(ctx, tx, workspaceID)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && item.Version != version) {
				return ErrConflict
			}
			if err != nil {
				return err
			}
		}
		for _, asset := range assets {
			if err := saveDocument(ctx, tx, assetDoc, asset.ID, asset); err != nil {
				return err
			}
		}
		if retest.ID != "" {
			if err := saveDocument(ctx, tx, runDoc, retest.ID, retest); err != nil {
				return err
			}
		}
		return saveDocument(ctx, tx, runDoc, run.ID, run)
	})
}

// saveRunCompletion 同时写入终态报告和复测已通过的当前脚本，避免只提交其中一方。
func (r *Repository) saveRunCompletion(ctx context.Context, run Run, activated []Asset) error {
	if len(activated) == 0 {
		return r.save(ctx, runDoc, run.ID, run)
	}
	return storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		for _, asset := range activated {
			if err := saveDocument(ctx, tx, assetDoc, asset.ID, asset); err != nil {
				return err
			}
		}
		return saveDocument(ctx, tx, runDoc, run.ID, run)
	})
}

// registerWorkspaceProject 在工作空间登记事务内为初始测试项目分配目录并保存。
func (r *Repository) registerWorkspaceProject(ctx context.Context, tx *sql.Tx, p *Project) error {
	if err := allocateProjectDirectory(ctx, tx, p); err != nil {
		return err
	}
	return saveDocument(ctx, tx, projectDoc, p.ID, *p)
}

// restoreWorkspaceProjects 在同一事务读取项目快照，并保存由服务选出的历史项目和完成标记。
func (r *Repository) restoreWorkspaceProjects(ctx context.Context, plan func([]storage.Workspace, []Project) []Project) ([]Project, error) {
	var created []Project
	err := storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		var complete bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM testing_documents WHERE id=? AND kind=? AND del_flag='0')",
			key(settingsDoc, workspaceProjectsRestoreID), settingsDoc).Scan(&complete); err != nil || complete {
			return err
		}
		workspaces, err := storage.ReadWorkspaces(ctx, tx)
		if err != nil {
			return err
		}
		projects, err := listDocuments[Project](ctx, tx, projectDoc, -1)
		if err != nil {
			return err
		}
		created = plan(workspaces, projects)
		for _, project := range created {
			if err := saveDocument(ctx, tx, projectDoc, project.ID, project); err != nil {
				return err
			}
		}
		return saveDocument(ctx, tx, settingsDoc, workspaceProjectsRestoreID, true)
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

// allocateProjectDirectory 以当前数据库快照为普通项目分配产物目录。
func (r *Repository) allocateProjectDirectory(ctx context.Context, p *Project) error {
	return allocateProjectDirectory(ctx, r.db, p)
}

// writer 是事务及数据库共用的最小写接口。
type writer interface {
	// ExecContext 执行一条参数化 SQL。
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// saveDocument 使用统一的字段与修订号保存规则。
func saveDocument(ctx context.Context, db writer, kind documentKind, id string, value any) error {
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	_, err = db.ExecContext(ctx, `INSERT INTO testing_documents (id,kind,body,create_time,update_time)
		VALUES (?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body,update_time=excluded.update_time,
		revision=CAST(CAST(testing_documents.revision AS INTEGER)+1 AS TEXT)`, key(kind, id), kind, string(body), now, now)
	return err
}

// saveCoverage 在同一事务登记建议稿及其任务来源，避免任务指向没有保存的资产。
func (r *Repository) saveCoverage(ctx context.Context, kind documentKind, task DevelopmentTask, draft Asset, detail CoverageDetail) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if draft.ID != "" {
		if err = saveDocument(ctx, tx, assetDoc, draft.ID, draft); err != nil {
			return err
		}
	}
	if err = saveDocument(ctx, tx, coverageDoc, detail.ID, detail); err != nil {
		return err
	}
	if err = saveDocument(ctx, tx, kind, task.ID, task); err != nil {
		return err
	}
	return tx.Commit()
}

// key 分隔不同类型的独立身份，避免同一外部会话标识冲突。
func key(kind documentKind, id string) string { return string(kind) + ":" + id }

// nextContext 读取最早入队且尚未结算的会话输入。
func (r *Repository) nextContext(ctx context.Context) (job contextJob, err error) {
	var body []byte
	err = r.db.QueryRowContext(ctx, "SELECT body FROM testing_documents WHERE kind=? AND del_flag='0' AND json_extract(body,'$.done')=0 ORDER BY rowid LIMIT 1", contextDoc).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return job, ErrMissing
	}
	if err != nil {
		return job, err
	}
	return job, json.Unmarshal(body, &job)
}

// conversationRunJobs 读取单个对话最近的运行提案，包含尚待结算的原消息索引。
func (r *Repository) conversationRunJobs(ctx context.Context, kind SourceKind, session string) ([]contextJob, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT body FROM testing_documents WHERE kind=? AND del_flag='0'
		AND json_extract(body,'$.runIntent')=1 AND json_extract(body,'$.kind')=?
		AND json_extract(body,'$.sessionId')=? ORDER BY rowid DESC LIMIT 100`, contextDoc, kind, session)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := make([]contextJob, 0)
	for rows.Next() {
		var body []byte
		var job contextJob
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &job); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

// finishContext 同时更新任务并清除已结算判定的临时原文。
func (r *Repository) finishContext(ctx context.Context, job contextJob, task *DevelopmentTask) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	job.Done, job.Text, job.Recent = true, "", nil
	if err = saveDocument(ctx, tx, contextDoc, job.ID, job); err != nil {
		return err
	}
	if task != nil {
		if err = saveDocument(ctx, tx, taskDoc, task.ID, *task); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// saveMaterials 原子提交用户所选资料内容和所属任务索引。
func (r *Repository) saveMaterials(ctx context.Context, task DevelopmentTask, contents map[string]materialContent) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id, content := range contents {
		if err = saveDocument(ctx, tx, materialDoc, id, content); err != nil {
			return err
		}
	}
	if err = saveDocument(ctx, tx, taskDoc, task.ID, task); err != nil {
		return err
	}
	return tx.Commit()
}

// toolAssets 在数据库中按项目、名称分页，工具不加载其他项目的资产。
func (r *Repository) toolAssets(ctx context.Context, project, query string, offset int) ([]Asset, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT body FROM testing_documents WHERE kind=? AND del_flag='0' AND json_extract(body,'$.projectId')=? AND instr(lower(json_extract(body,'$.draft.name')),lower(?))>0 ORDER BY rowid DESC LIMIT 20 OFFSET ?`, assetDoc, project, query, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Asset
	for rows.Next() {
		var raw []byte
		var a Asset
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// commitIndex 提交本批全部记录并清除同一事务的恢复内容。
func (r *Repository) commitIndex(ctx context.Context, id string, writes []definitionWrite) error {
	return storage.Write(ctx, r.db, func(tx *sql.Tx) error {
		for _, w := range writes {
			if err := saveDocument(ctx, tx, w.kind, w.id, w.value); err != nil {
				return err
			}
		}
		return saveDocument(ctx, tx, journalDoc, id, sourceJournal{ID: id})
	})
}

// projectAssets 只读本项目资产，避免工作台分页截断引用关系。
func (r *Repository) projectAssets(ctx context.Context, project string) ([]Asset, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT body FROM testing_documents WHERE kind=? AND del_flag='0' AND json_extract(body,'$.projectId')=? ORDER BY id`, assetDoc, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var assets []Asset
	for rows.Next() {
		var a Asset
		var body []byte
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &a); err != nil {
			return nil, err
		}
		assets = append(assets, a)
	}
	return assets, rows.Err()
}

// taskEvidence 按受理时刻倒序查询本任务已结束的真实验收，流式传给 visit，返回 false 即停止读取。
func (r *Repository) taskEvidence(ctx context.Context, id, env string, visit func(Run) bool) error {
	rows, err := r.db.QueryContext(ctx, `SELECT body FROM testing_documents WHERE kind=? AND del_flag='0' AND json_extract(body,'$.taskId')=? AND json_extract(body,'$.start.environmentId')=? AND json_extract(body,'$.finished') IS NOT NULL AND json_array_length(body,'$.acceptance')>0 ORDER BY json_extract(body,'$.created') DESC,id DESC`, runDoc, id, env)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var body []byte
		var run Run
		if err := rows.Scan(&body); err != nil {
			return err
		}
		if err := json.Unmarshal(body, &run); err != nil {
			return err
		}
		if !visit(run) {
			break
		}
	}
	return rows.Err()
}

// elementPages 只读取本项目已登记页面，限制扫描结果归属。
func (r *Repository) elementPages(ctx context.Context, project string) ([]ElementSource, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT body FROM testing_documents WHERE kind=? AND del_flag='0' AND json_extract(body,'$.projectId')=? ORDER BY id`, elementDoc, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pages []ElementSource
	for rows.Next() {
		var body []byte
		var page ElementSource
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	return pages, rows.Err()
}
