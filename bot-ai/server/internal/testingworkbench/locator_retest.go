package testingworkbench

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"
)

// locatorRetestCase 识别原运行中的同一用例版本，保留其他版本和相邻环节原样。
type locatorRetestCase struct {
	assetID         string // 原用例 ID。
	version         int    // 已发布版本，草稿为零。
	revision        int    // 草稿修订，正式版本为零。
	currentRevision int    // 手动保存或已修正的当前定义修订。
}

// prepareLocatorRetest 为整个修订生成一次冻结的草稿试跑，沿用原环境、输入和演示速度。
// 覆盖同一浏览器上下文的前置和收尾步骤，独立的未受影响套件成员继续留在原报告。
func (s *Service) prepareLocatorRetest(project Project, original Run, drafts map[string]Asset, changes []LocatorRepairChange) (Run, error) {
	if s.lifetime.Err() != nil {
		return Run{}, errors.New("本机服务正在关闭，请打开修订草稿试跑")
	}
	kind := original.effectiveRunnerKind()
	if _, err := s.runners.resolve(kind); err != nil {
		return Run{}, err
	}
	env, err := environment(project, original.Start.EnvironmentID)
	if err != nil || env.URL != original.Environment.URL || env.VersionPath != original.Environment.VersionPath ||
		env.Login != original.Environment.Login || env.CredentialRef != original.Environment.CredentialRef {
		return Run{}, errors.New("原测试环境配置已变化，请重新选择环境试跑修订草稿")
	}
	for _, asset := range drafts {
		if err := validateDraft(Case, asset.Draft, true); err != nil {
			return Run{}, errors.New("修订后的草稿仍有步骤待补充，请打开草稿检查后试跑")
		}
	}
	batches, baselines := locatorRetestBatches(original, drafts, changes)
	if len(batches) == 0 {
		return Run{}, errors.New("无法从原运行定位待复测步骤，请打开修订草稿试跑")
	}
	input := original.replayStart()
	input.Version, input.Current, input.RequestID, input.AcceptanceToken, input.RuleIDs = 0, false, "", "", nil
	var retested []RetestedDraft
	if original.Start.Current {
		for _, asset := range drafts {
			retested = append(retested, RetestedDraft{AssetID: asset.ID, Revision: asset.Revision})
		}
		slices.SortFunc(retested, func(a, b RetestedDraft) int {
			return cmp.Compare(a.AssetID, b.AssetID)
		})
	}
	name := original.Name
	if len(batches) == 1 && batches[0].AssetID == input.AssetID {
		name = batches[0].Name
	}
	return Run{
		ID: newID(), RunnerKind: kind, Start: input, StepDelayMS: original.StepDelayMS, ProjectDirectory: project.Directory, Name: name,
		Environment: original.Environment, Deployment: original.Deployment, Status: Queued, Trigger: LocatorRetest,
		Created: time.Now().UTC(), Previous: original.ID, Batches: batches, Results: []StepResult{}, Baselines: baselines,
		TaskID: original.TaskID, TaskRevision: original.TaskRevision, Suite: original.Suite, RetestedDrafts: retested,
	}, nil
}

// locatorRetestBatches 选择受影响的共享浏览器上下文，以修订草稿替换相应版本。
// 未修订环节继续使用冻结步骤和对应截图基准，修订草稿按普通试跑结算。
func locatorRetestBatches(original Run, drafts map[string]Asset, changes []LocatorRepairChange) ([]Batch, []Baseline) {
	changed := make(map[int]bool, len(changes))
	revised := make(map[locatorRetestCase]Asset, len(changes))
	for _, change := range changes {
		batch := original.Batches[change.Batch]
		changed[change.Batch] = true
		revised[locatorRetestCase{batch.AssetID, batch.Version, batch.Revision, batch.CurrentRevision}] = drafts[change.AssetID]
	}
	var batches []Batch
	var baselines []Baseline
	for first := 0; first < len(original.Batches); {
		end := first + 1
		affected := changed[first]
		for end < len(original.Batches) && !original.Batches[end].Reset {
			affected = affected || changed[end]
			end++
		}
		if affected {
			for index := first; index < end; index++ {
				batch := original.Batches[index]
				if asset, found := revised[locatorRetestCase{batch.AssetID, batch.Version, batch.Revision, batch.CurrentRevision}]; found {
					batch.Name, batch.Steps = asset.Draft.Name, ordered(asset.Draft.Steps)
					batch.Version, batch.Revision, batch.CurrentRevision = 0, asset.Revision, 0
				} else {
					for _, baseline := range original.Baselines {
						if baseline.Batch == index {
							baseline.Batch = len(batches)
							baselines = append(baselines, baseline)
						}
					}
				}
				batches = append(batches, batch)
			}
		}
		first = end
	}
	return batches, baselines
}

// activateRetestedDrafts 准备通过复测的用例，用户在复测期间另存的内容优先。调用方持有写入锁。
func (s *Service) activateRetestedDrafts(ctx context.Context, run *Run) ([]Asset, error) {
	if run.Trigger != LocatorRetest || run.Status != Passed {
		return nil, nil
	}
	var assets []Asset
	for _, draft := range run.RetestedDrafts {
		var asset Asset
		err := s.repo.get(ctx, assetDoc, draft.AssetID, &asset)
		if errors.Is(err, ErrMissing) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if asset.ProjectID != run.Start.ProjectID || asset.Revision != draft.Revision {
			continue
		}
		asset.Current = &CurrentDefinition{Revision: asset.Revision, Definition: asset.Draft}
		assets = append(assets, asset)
		run.ActivatedDrafts = append(run.ActivatedDrafts, draft)
	}
	return assets, nil
}

// dispatchLocatorRetest 等待浏览器队列有空位。复测已经与原报告一同持久化。
// 与普通提交共用写锁检查容量，等待期间可正常查询、停止和提交其他运行。
func (s *Service) dispatchLocatorRetest(run Run) {
	for s.lifetime.Err() == nil {
		s.mu.Lock()
		select {
		case s.work <- run:
			s.mu.Unlock()
			return
		default:
			s.mu.Unlock()
		}
		select {
		case <-s.lifetime.Done():
			return
		case <-s.workAvailable:
		}
	}
}
