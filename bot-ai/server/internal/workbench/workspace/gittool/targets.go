package gittool

import "context"

// TargetCandidate 是注册表提供的目标身份及路径。
type TargetCandidate struct {
	// ID 是已登记工作空间的身份。
	ID string
	// Directory 是该项目登记的本机目录。
	Directory string
}

// ReviewTarget 是同仓库已检出本地分支的候选目标。
type ReviewTarget struct {
	// ID 用于用户确认后重新定位登记记录。
	ID string `json:"id"`
	ReviewBranch
}

// ReviewTargets 从登记目录中查找同仓库且正在检出的本地分支。
//
//	targets, err := git.ReviewTargets(ctx, source.Root, registered)
func (service *Service) ReviewTargets(ctx context.Context, source string, candidates []TargetCandidate) ([]ReviewTarget, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	select {
	case service.probes <- struct{}{}:
		defer func() { <-service.probes }()
	case <-ctx.Done():
		return nil, ErrReviewFailed
	}
	git := detect(ctx)
	if git.Status != Available {
		return nil, ErrReviewFailed
	}
	from, err := readCheckout(ctx, git.Path, source)
	if err != nil || from.gitDir == from.common {
		return nil, ErrReviewInvalid
	}
	seen := map[string]bool{from.Directory: true}
	targets := make([]ReviewTarget, 0)
	for _, candidate := range candidates {
		into, err := readCheckout(ctx, git.Path, candidate.Directory)
		if ctx.Err() != nil {
			return nil, ErrReviewFailed
		}
		if err != nil || from.common != into.common || from.ref == into.ref || seen[into.Directory] {
			continue
		}
		seen[into.Directory] = true
		targets = append(targets, ReviewTarget{ID: candidate.ID, ReviewBranch: into.ReviewBranch})
	}
	return targets, nil
}
