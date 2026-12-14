package testingworkbench

import "context"

// PublishTestedCase 发布刚通过的独立草稿，当前草稿一旦修改，须重新试跑。
func (s *Service) PublishTestedCase(ctx context.Context, id string) (Asset, error) {
	return s.saveTestedCase(ctx, id, publishVersion)
}

// SaveTestedCase 保存通过试跑的同一修订为当前用例。
func (s *Service) SaveTestedCase(ctx context.Context, id string) (Asset, error) {
	return s.saveTestedCase(ctx, id, saveCurrent)
}

// saveTestedCase 校验通过报告与当前草稿的身份及乐观修订。
func (s *Service) saveTestedCase(ctx context.Context, id string, mode assetSaveMode) (Asset, error) {
	run, err := s.Run(ctx, id)
	if err != nil {
		return Asset{}, err
	}
	if run.Status != Passed || run.Start.Version != 0 || len(run.Batches) != 1 || run.Batches[0].Revision == 0 || run.Batches[0].AssetID != run.Start.AssetID {
		return Asset{}, invalid("请选择已通过的单条用例草稿试跑")
	}
	var asset Asset
	if err := s.repo.get(ctx, assetDoc, run.Start.AssetID, &asset); err != nil {
		return asset, err
	}
	if asset.ProjectID != run.Start.ProjectID || asset.Kind != Case || asset.Revision != run.Batches[0].Revision {
		return asset, ErrConflict
	}
	if mode == saveCurrent && asset.Current != nil && asset.Current.Revision == asset.Revision {
		return asset, nil
	}
	return s.saveAsset(ctx, run.Start.ProjectID, asset, mode)
}

// RetestRevision 在原环境和测试输入下运行同一用例的新正式版本，并保留来源报告。
func (s *Service) RetestRevision(ctx context.Context, id string, version int) (Run, error) {
	return s.retestRevision(ctx, id, version, 0)
}

// RetestCurrentRevision 使用原环境启动刚确认的当前用例，避免替换并发保存的其他定义。
func (s *Service) RetestCurrentRevision(ctx context.Context, id string, revision int) (Run, error) {
	if revision < 1 {
		return Run{}, invalid("请选择已保存的当前用例")
	}
	return s.retestRevision(ctx, id, 0, revision)
}

// retestRevision 校验来源并冻结指定新版本或当前定义。
func (s *Service) retestRevision(ctx context.Context, id string, version, revision int) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prior, err := s.Run(ctx, id)
	if err != nil {
		return Run{}, err
	}
	if !terminal(prior.Status) || prior.TaskID != "" || prior.Suite || len(prior.Batches) != 1 || prior.Batches[0].AssetID != prior.Start.AssetID {
		return Run{}, invalid("请选择此用例的新正式版本")
	}
	if revision == 0 && version <= prior.Start.Version {
		return Run{}, invalid("请选择此用例的新正式版本")
	}
	if revision > 0 {
		var asset Asset
		if err := s.repo.get(ctx, assetDoc, prior.Start.AssetID, &asset); err != nil {
			return Run{}, err
		}
		if asset.Current == nil || asset.Current.Revision != revision {
			return Run{}, ErrConflict
		}
	}
	input := prior.replayStart()
	input.RequestID, input.Version, input.Current = "", version, revision > 0
	return s.start(ctx, input, Manual, prior.ID, "", nil, "", nil)
}
