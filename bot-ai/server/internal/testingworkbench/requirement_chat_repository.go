package testingworkbench

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	chat "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/requirementchat"
)

// requirementChats 只投影项目内近期会话标题，列表读取不返回正文。
func (r *Repository) requirementChats(ctx context.Context, projectID string) ([]chat.Summary, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT json_object('id',json_extract(body,'$.id'),
		'projectId',json_extract(body,'$.projectId'),'title',json_extract(body,'$.title'),
		'taskId',coalesce(json_extract(body,'$.taskId'),''),'updated',json_extract(body,'$.updated'))
		FROM testing_documents WHERE kind=? AND del_flag='0' AND json_extract(body,'$.projectId')=?
		ORDER BY json_extract(body,'$.updated') DESC, id LIMIT 100`, requirementChatDoc, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]chat.Summary, 0)
	for rows.Next() {
		var raw []byte
		var item chat.Summary
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// nextRequirementChat 先取已排队的最早会话，只读取需要处理的正文范围。
func (r *Repository) nextRequirementChat(ctx context.Context) (session chat.Session, err error) {
	var raw []byte
	err = r.db.QueryRowContext(ctx, `SELECT body FROM testing_documents WHERE kind=? AND del_flag='0'
		AND (EXISTS (SELECT 1 FROM json_each(body,'$.sections') AS item WHERE json_extract(item.value,'$.progress')=?)
		OR EXISTS (SELECT 1 FROM json_each(body,'$.messages') AS item WHERE json_extract(item.value,'$.progress')=?))
		ORDER BY update_time, id LIMIT 1`, requirementChatDoc, chat.Queued, chat.Queued).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return session, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &session)
	}
	return session, err
}

// pendingCoverageTask 对两种规则队列都直接查持久待处理状态，历史文档不挤占待处理范围。
func (r *Repository) pendingCoverageTask(ctx context.Context, kind documentKind) (task DevelopmentTask, err error) {
	var raw []byte
	err = r.db.QueryRowContext(ctx, `SELECT body FROM testing_documents WHERE kind=? AND del_flag='0'
		AND EXISTS (SELECT 1 FROM json_each(body,'$.requirements') AS item
		WHERE json_extract(item.value,'$.coverage')=? AND json_extract(item.value,'$.expected')<>''
		AND coalesce(json_extract(item.value,'$.superseded'),0)=0)
		ORDER BY update_time, id LIMIT 1`, kind, CoveragePending).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return task, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &task)
	}
	return task, err
}

// requirementChatCases 找到本项目当前定义覆盖相同预期的用例，旧版本仅在缺少当前定义时作为现行定义。
func (r *Repository) requirementChatCases(ctx context.Context, projectID, expected string) ([]Asset, error) {
	var raw []byte
	err := r.db.QueryRowContext(ctx, `SELECT body FROM testing_documents WHERE kind=? AND del_flag='0'
		AND json_extract(body,'$.projectId')=? AND json_extract(body,'$.kind')=?
		AND trim(coalesce(json_extract(body,'$.current.definition.goal'), json_extract(body,'$.versions[#-1].definition.goal'))) = ?
		ORDER BY update_time DESC, id LIMIT 1`, assetDoc, projectID, Case, expected).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var asset Asset
	if err := json.Unmarshal(raw, &asset); err != nil {
		return nil, err
	}
	return []Asset{asset}, nil
}

// saveRequirementChat 原子保存会话、原件与可选任务变更。应用修订时同事务保存原用例版本。
func (r *Repository) saveRequirementChat(ctx context.Context, session chat.Session, files map[string]chat.Content, task *DevelopmentTask, kind documentKind, asset *Asset) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id, file := range files {
		if err := saveDocument(ctx, tx, requirementChatSourceDoc, id, file); err != nil {
			return err
		}
	}
	if task != nil {
		if err := saveDocument(ctx, tx, kind, task.ID, *task); err != nil {
			return err
		}
	}
	if asset != nil {
		if err := saveDocument(ctx, tx, assetDoc, asset.ID, *asset); err != nil {
			return err
		}
	}
	if err := saveDocument(ctx, tx, requirementChatDoc, session.ID, session); err != nil {
		return err
	}
	return tx.Commit()
}
