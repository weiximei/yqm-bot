package testingworkbench

import (
	"context"
	"errors"
	"log"
	"maps"
	"strings"
	"time"
)

// SaveRule 保存启用状态、套件身份和触发方式。
func (s *Service) SaveRule(ctx context.Context, r Rule) (Rule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" || len(r.Name) > 240 {
		return r, invalid("请输入自动运行名称")
	}
	if r.Trigger != Schedule && r.Trigger != CI && r.Trigger != Deployment {
		return r, invalid("请选择有效触发来源")
	}
	if r.Trigger == Schedule && (r.Interval < 1 || r.Interval > 43200) {
		return r, invalid("定时周期须为 1 至 43200 分钟")
	}
	if r.Start.Viewport != Mobile && r.Start.Viewport != Desktop {
		return r, invalid("请选择运行视口")
	}
	if r.Start.AcceptanceToken != "" || r.Start.RequestID != "" || r.Start.StepDelayMS != nil || r.Start.BrowserMode != "" || r.Start.Browser != "" {
		return r, invalid("自动规则只可保存套件，不接受手动运行快照")
	}
	var p Project
	var a Asset
	if err := s.repo.get(ctx, projectDoc, r.Start.ProjectID, &p); err != nil {
		return r, err
	}
	if _, err := environment(p, r.Start.EnvironmentID); err != nil {
		return r, err
	}
	if err := s.repo.get(ctx, assetDoc, r.Start.AssetID, &a); err != nil {
		return r, err
	}
	if a.ProjectID != p.ID || a.Kind != Suite {
		return r, invalid("自动运行必须选择项目内已保存的回归套件")
	}
	if _, err := definition(a, currentDefinitionVersion); err != nil {
		return r, err
	}
	if r.TaskID != "" {
		if r.Trigger == Schedule {
			return r, invalid("开发任务验收使用部署或 CI 触发")
		}
		var task DevelopmentTask
		if err := s.repo.get(ctx, taskDoc, r.TaskID, &task); err != nil {
			return r, err
		}
		if task.ProjectID != p.ID || task.EnvironmentID != r.Start.EnvironmentID {
			return r, invalid("开发任务必须使用同项目和相同的验收环境")
		}
	}
	if r.ID == "" {
		r.ID = newID()
		r.LastRun = time.Now().UTC()
	} else {
		var previous Rule
		if err := s.repo.get(ctx, ruleDoc, r.ID, &previous); err != nil {
			return r, err
		}
		if previous.Start.ProjectID != r.Start.ProjectID {
			return r, ErrMissing
		}
		r.LastRun = previous.LastRun
	}
	r.Start.Version, r.Start.Current = 0, true
	return r, s.repo.save(ctx, ruleDoc, r.ID, r)
}

// TriggerRule 由本机部署或 CI 发起已启用的规则，实测版本须明确提供。
func (s *Service) TriggerRule(ctx context.Context, id string, source Trigger, deployment string, changes []string) (Run, error) {
	if (source != CI && source != Deployment) || strings.TrimSpace(deployment) == "" || len(deployment) > 200 || len(changes) > 100 {
		return Run{}, invalid("请提供部署或 CI 来源和实际部署版本")
	}
	var rule Rule
	if err := s.repo.get(ctx, ruleDoc, id, &rule); err != nil {
		return Run{}, err
	}
	if !rule.Enabled || rule.Trigger != source {
		return Run{}, invalid("自动规则未启用或与触发来源不符")
	}
	checked, err := s.verifyTaskDeployment(ctx, rule.TaskID, rule.Start, deployment)
	if err != nil {
		return Run{}, err
	}
	var selection *RunSelection
	if len(changes) != 0 {
		selection, err = s.ruleSelection(ctx, rule, changes)
		if err != nil {
			return Run{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var current Rule
	if err := s.repo.get(ctx, ruleDoc, id, &current); err != nil {
		return Run{}, err
	}
	if !current.Enabled || current.Trigger != source || current.TaskID != rule.TaskID || current.Start.ProjectID != rule.Start.ProjectID || current.Start.EnvironmentID != rule.Start.EnvironmentID ||
		current.Start.AssetID != rule.Start.AssetID || current.Start.Version != rule.Start.Version || current.Start.Current != rule.Start.Current || current.Start.Viewport != rule.Start.Viewport || current.Start.Trace != rule.Start.Trace || !maps.Equal(current.Start.Parameters, rule.Start.Parameters) {
		return Run{}, ErrConflict
	}
	upToDate, err := s.selectionStillCurrent(ctx, selection)
	if err != nil {
		return Run{}, err
	}
	if !upToDate {
		selection = &RunSelection{Full: true, Reasons: []string{"选测期间脚本已保存，执行当前完整套件"}}
	}
	input := current.Start
	input.Version, input.Current = 0, true
	run, err := s.start(ctx, input, source, "", strings.TrimSpace(deployment), selection, current.TaskID, checked)
	if err == nil {
		current.LastRun = run.Created
		if saveErr := s.repo.save(s.lifetime, ruleDoc, current.ID, current); saveErr != nil {
			log.Printf("AI 测试触发时间保存失败: %v", saveErr)
		}
	}
	return run, err
}

// scheduleLoop 逐分钟核对本机启用的计划。服务关闭时不补执行离线期间积压周期。
func (s *Service) scheduleLoop() {
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.lifetime.Done():
			return
		case now := <-ticker.C:
			s.tick(now.UTC())
		}
	}
}

// tick 每个周期只受理一次已启用规则，失败后下次重试。
func (s *Service) tick(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rules, err := list[Rule](s.lifetime, s.repo, ruleDoc, 250)
	if err != nil {
		return
	}
	for _, r := range rules {
		if !r.Enabled || r.Trigger != Schedule || r.Interval < 1 || now.Sub(r.LastRun) < time.Duration(r.Interval)*time.Minute {
			continue
		}
		old := r.LastRun
		r.LastRun = now
		// 先消耗这一周期的触发机会，避免重启重复创建业务数据。
		if err = s.repo.save(s.lifetime, ruleDoc, r.ID, r); err != nil {
			log.Printf("AI 测试定时规则保存失败: %v", err)
			continue
		}
		input := r.Start
		// 旧定时规则也在每次启动时解析当前套件，无需用户重新保存。
		input.Version, input.Current = 0, true
		if _, err = s.start(s.lifetime, input, Schedule, "", "", nil, "", nil); err != nil {
			if errors.Is(err, ErrConflict) {
				r.LastRun = old
				_ = s.repo.save(s.lifetime, ruleDoc, r.ID, r)
			}
			log.Printf("AI 测试定时触发失败: %v", err)
		}
	}
}
