package testingworkbench

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// DraftStage 表示执行器已实际进入的人工生成阶段。
type DraftStage string

const (
	DraftAccepted        DraftStage = "accepted"      // 请求已受理并取得项目生成名额。
	DraftReferencesStage DraftStage = "references"    // 正在读取候选和用户允许的定位参考。
	DraftWaitingModel    DraftStage = "waiting_model" // 上下文已就绪，等待额度与模型连接。
	DraftGenerating      DraftStage = "generating"    // 已调用模型生成。
	DraftValidating      DraftStage = "validating"    // 模型已返回，正在检查响应和定义。
	DraftSaving          DraftStage = "saving"        // 校验已完成，正在尝试写入资产。
)

// DraftJobStatus 表示本轮请求的结算情况。
type DraftJobStatus string

const (
	DraftInProgress DraftJobStatus = "running" // 尚未结算。
	DraftSucceeded  DraftJobStatus = "saved"   // 已保存草稿，可能仍有待补项。
	DraftFailed     DraftJobStatus = "failed"  // 已结束，错误阶段保留在阶段列表中。
)

// DraftStageEntry 记录服务实际上进入该阶段的时刻。
type DraftStageEntry struct {
	Stage DraftStage `json:"stage"` // 阶段代码。
	At    time.Time  `json:"at"`    // 服务 UTC 时间。
}

// DraftJob 是人工生成请求的短期状态快照。
type DraftJob struct {
	ID        string            `json:"id"`              // 客户端请求 ID。
	ProjectID string            `json:"projectId"`       // 所属测试项目。
	Kind      AssetKind         `json:"kind"`            // 用例或编排。
	Status    DraftJobStatus    `json:"status"`          // 运行中或终态。
	Stages    []DraftStageEntry `json:"stages"`          // 实际进入的阶段，末项为当前或失败阶段。
	UpdatedAt time.Time         `json:"updatedAt"`       // 最近阶段变化或结算时刻。
	Asset     *Asset            `json:"asset,omitempty"` // 保存成功时的资产快照，省略 YAML 原文。
	Error     string            `json:"error,omitempty"` // 可向本地用户展示的失败原因。
}

// draftProgress 允许后台规则建议沿用生成策略而不发布人工请求进度。
type draftProgress func(DraftStage)

// mark 发布阶段，后台调用省略观察器时跳过。
func (notify draftProgress) mark(stage DraftStage) {
	if notify != nil {
		notify(stage)
	}
}

// draftJobTTL 保留已结算进度的最长时间。资产始终从 SQLite 恢复。
const draftJobTTL = 15 * time.Minute

// maxDraftJobs 限制同一服务进程内的状态记录数，活动任务最多四轮。
const maxDraftJobs = 32

// draftJobRegistry 单独锁住短期快照，使观察端在领域写入锁占用时仍可读取进度。
type draftJobRegistry struct {
	mu   sync.Mutex
	jobs map[string]DraftJob
}

// begin 登记可查询的请求并剔除过期记录，从不淘汰活动任务。
func (r *draftJobRegistry) begin(id, project string, kind AssetKind) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.jobs == nil {
		r.jobs = make(map[string]DraftJob)
	}
	now := time.Now().UTC()
	for key, job := range r.jobs {
		if job.Status != DraftInProgress && now.Sub(job.UpdatedAt) >= draftJobTTL {
			delete(r.jobs, key)
		}
	}
	if _, exists := r.jobs[id]; exists {
		return fmt.Errorf("%w: 已登记同一生成请求，请读取原进度", ErrConflict)
	}
	if len(r.jobs) >= maxDraftJobs {
		var oldest DraftJob
		for _, job := range r.jobs {
			if job.Status != DraftInProgress && (oldest.ID == "" || job.UpdatedAt.Before(oldest.UpdatedAt)) {
				oldest = job
			}
		}
		delete(r.jobs, oldest.ID)
	}
	r.jobs[id] = DraftJob{ID: id, ProjectID: project, Kind: kind, Status: DraftInProgress,
		Stages: []DraftStageEntry{{Stage: DraftAccepted, At: now}}, UpdatedAt: now}
	return nil
}

// advance 仅在阶段切换处写入实际时间。
func (r *draftJobRegistry) advance(id string, stage DraftStage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job := r.jobs[id]
	job.UpdatedAt = time.Now().UTC()
	job.Stages = append(job.Stages, DraftStageEntry{Stage: stage, At: job.UpdatedAt})
	r.jobs[id] = job
}

// finish 在持久化之后结算，错误时只保留失败原因。
func (r *draftJobRegistry) finish(id string, asset Asset, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job := r.jobs[id]
	job.UpdatedAt = time.Now().UTC()
	if err != nil {
		job.Status, job.Error = DraftFailed, publicDraftError(err)
	} else {
		asset.YAMLSource = ""
		asset.Versions = []Version{} // 进度轮询只需要本轮草稿。历史仍从资产索引读取。
		job.Status, job.Asset = DraftSucceeded, &asset
	}
	r.jobs[id] = job
}

// DraftProgress 按项目和请求 ID 读取最近 15 分钟内未被容量淘汰的生成记录。
//
//	job, err := service.DraftProgress(projectID, submittedRequestID)
func (s *Service) DraftProgress(project, id string) (DraftJob, error) {
	r := &s.draftJobs
	r.mu.Lock()
	defer r.mu.Unlock()
	job, exists := r.jobs[id]
	if !exists || job.ProjectID != project ||
		(job.Status != DraftInProgress && time.Since(job.UpdatedAt) >= draftJobTTL) {
		return DraftJob{}, ErrMissing
	}
	job.Stages = slices.Clone(job.Stages)
	return job, nil
}

// publicDraftError 只透出既有业务错误及模型不可用等公开原因。
func publicDraftError(err error) string {
	switch {
	case errors.Is(err, ErrInput), errors.Is(err, ErrConflict), errors.Is(err, ErrMissing):
		return err.Error()
	case errors.Is(err, context.DeadlineExceeded):
		return "生成在时限内未完成，请核对参考页面或模型连接后重试。"
	case errors.Is(err, ai.ErrUnavailable), errors.Is(err, ai.ErrUpstream):
		return "模型连接未完成生成，请检查连接后重试。"
	default:
		return "本机服务未完成草稿生成，请重试。"
	}
}
