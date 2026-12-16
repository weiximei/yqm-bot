package testingworkbench

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/task"
	h "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/handoff"
	"github.com/google/uuid"
)

// handoffDoc 使用既有业务文档和修订号持久化协作检查点。
const handoffDoc documentKind = "test-handoff"

// handoffRegistry 的锁只协调交接指令。实际模型与浏览器由各自原有队列管理。
type handoffRegistry struct {
	sync.Mutex                 // 固定先取交接锁再取测试服务锁。
	bridge     h.Bridge        // 启动时装配主 Bot 入口。
	allow      h.Authorize     // 每次派发和验收前复核。
	active     map[string]bool // 只轮询未结束的交接。
}

// ConnectHandoffs 在主 Bot 恢复后调用一次。后台只跟踪持久引用，重启不会补发远程调用。
// 示例 testingService.ConnectHandoffs(engine, authorize)，由 testingService.Close 结束。
func (s *Service) ConnectHandoffs(bridge h.Bridge, allow h.Authorize) {
	reg := &s.handoffs
	reg.Lock()
	defer reg.Unlock()
	if bridge == nil || allow == nil || reg.bridge != nil {
		return
	}
	prior, err := list[h.Record](s.lifetime, s.repo, handoffDoc, -1)
	if err != nil {
		log.Printf("恢复验收协作失败: %v", err)
		return
	}
	reg.bridge, reg.allow, reg.active = bridge, allow, map[string]bool{}
	for _, r := range prior {
		if !r.Terminal() || r.Pending {
			reg.active[handoffKey(r.Session, r.Task)] = true
		}
	}
	s.workers.Add(1)
	go s.watchHandoffs()
}

// handoffKey 限定同一群会话和测试任务只能有一条进行中的交接。
func handoffKey(session, id string) string { return planDigest([]string{session, id}) }

// watchHandoffs 有界串行读取子任务状态，轮询错误只保留原记录，绝不重新提交。
func (s *Service) watchHandoffs() {
	defer s.workers.Done()
	timer := time.NewTicker(time.Second)
	defer timer.Stop()
	reg := &s.handoffs
	for {
		select {
		case <-s.lifetime.Done():
			return
		case <-timer.C:
		}
		reg.Lock()
		keys := make([]string, 0, len(reg.active))
		for key := range reg.active {
			keys = append(keys, key)
		}
		reg.Unlock()
		for _, key := range keys {
			if s.lifetime.Err() != nil {
				return
			}
			reg.Lock()
			ctx, cancel := context.WithTimeout(s.lifetime, 5*time.Second)
			var r h.Record
			err := s.repo.get(ctx, handoffDoc, key, &r)
			if err == nil && !r.Terminal() {
				err = s.advanceHandoff(ctx, &r)
			}
			// 先持久化再投递。断线只重试主对话回执，不能重新发起模型或浏览器。
			if err == nil && r.Pending && r.Terminal() {
				err = s.deliverHandoff(ctx, &r)
			}
			if err != nil && ctx.Err() == nil {
				log.Printf("核对验收协作失败: %v", err)
			}
			cancel()
			reg.Unlock()
		}
	}
}

// storeHandoff 保存成功后才变更跟踪集合。调用方持有交接锁。
func (s *Service) storeHandoff(ctx context.Context, r *h.Record) error {
	key := handoffKey(r.Session, r.Task)
	r.Revision++
	if r.Terminal() {
		r.Pending = true
	}
	if err := s.repo.save(ctx, handoffDoc, key, *r); err != nil {
		return err
	}
	s.handoffs.active[key] = true
	return nil
}

// authorizedHandoff 检查群权限、原会话任务与验收范围，成员不能继承另一成员的工具。
func (s *Service) authorizedHandoff(ctx context.Context, r h.Record) bool {
	link, err := s.Link(ctx, Bot, r.Session)
	if err != nil || link.TaskID != r.Task || !s.handoffs.allow(ctx, r) {
		return false
	}
	var t DevelopmentTask
	if s.repo.get(ctx, taskDoc, r.Task, &t) != nil || t.Revision != r.Requirement || t.ProjectID != r.Project || t.EnvironmentID != r.Environment {
		return false
	}
	var project Project
	if s.repo.get(ctx, projectDoc, r.Project, &project) != nil {
		return false
	}
	_, err = environment(project, r.Environment)
	return err == nil
}

// Handoff 驱动主 Bot 群内协作。示例 POST /api/v1/testing/handoffs，先用 read 读取版本。
// 只允许受信工作台提交，拒绝过期版本。拒绝或停止操作不依赖仍有效的运行授权。
func (s *Service) Handoff(ctx context.Context, c h.Command) (h.Record, error) {
	reg := &s.handoffs
	reg.Lock()
	defer reg.Unlock()
	r := h.Record{Phase: h.Idle, Jobs: []h.Job{}}
	if reg.bridge == nil || c.Group == "" || c.Session == "" || c.Task == "" {
		return r, ErrInput
	}
	err := s.repo.get(ctx, handoffDoc, handoffKey(c.Session, c.Task), &r)
	if err != nil && !errors.Is(err, ErrMissing) {
		return r, err
	}
	if r.Group != "" && c.Group != r.Group {
		return r, ErrMissing
	}
	if c.Action == h.Read {
		return r, nil
	}
	if c.Revision != r.Revision {
		return r, ErrConflict
	}
	switch c.Action {
	case h.Begin:
		if r.Pending {
			return r, ErrConflict
		}
		if !r.Terminal() || c.Developer == "" || c.Tester == "" || c.Developer == c.Tester || c.Limit < 1 || c.Limit > 2 || c.Minutes < 1 || c.Minutes > 30 || strings.TrimSpace(c.Brief) == "" || len(c.Brief) > 4000 {
			return r, invalid("请选择两位不同成员、分享内容和有效的修复预算")
		}
		var t DevelopmentTask
		if err := s.repo.get(ctx, taskDoc, c.Task, &t); err != nil {
			return r, err
		}
		if t.EnvironmentID == "" {
			return r, invalid("请先设置任务环境")
		}
		r = h.Record{
			ID: newID(), Group: c.Group, Session: c.Session, Task: c.Task,
			Project: t.ProjectID, Environment: t.EnvironmentID, Requirement: t.Revision,
			Revision: r.Revision, Phase: h.Preparing, Note: "等待开发和测试准备，成员答复不代表验收通过",
			Limit: c.Limit, Deadline: time.Now().UTC().Add(time.Duration(c.Minutes) * time.Minute), Auto: c.Auto,
			Jobs: []h.Job{{ID: uuid.NewString(), Member: c.Developer}, {ID: uuid.NewString(), Member: c.Tester}},
		}
		if !s.authorizedHandoff(ctx, r) {
			return r, invalid("请核对会话关联、群成员和测试成员的项目读取与运行预览授权")
		}
		err = s.dispatchHandoff(ctx, &r, 0, []string{"开发与部署准备。交付变更和可核验的部署版本，未经授权不要部署。\n" + c.Brief, "测试准备。核对已有用例、编排和断言，列出仍需补充的条件，不要自行启动验收。\n" + c.Brief})
	case h.Stop:
		if r.Terminal() {
			return r, ErrConflict
		}
		r.Phase, r.Note, r.Auto = h.Stopping, "用户要求停止协作", false
		err = s.storeHandoff(ctx, &r)
	case h.Repair:
		if !r.CanRepair(time.Now()) || !s.authorizedHandoff(ctx, r) {
			return r, ErrConflict
		}
		// 人工审批可能隔了数分钟，派发前重新核对原报告及其定义。
		run, readErr := s.Run(ctx, r.Run)
		if readErr != nil {
			return r, readErr
		}
		preview, readErr := s.PreviewTaskAcceptance(ctx, r.Task)
		if readErr != nil {
			return r, readErr
		}
		if run.TaskID != r.Task || run.Start.RequestID != r.Proposal || preview.Token != run.Start.AcceptanceToken || !r.CanRepair(time.Now()) {
			r.Phase, r.Note = h.Blocked, "验收范围已变化，请核对原报告后重新发起"
			err = s.storeHandoff(ctx, &r)
			return r, err
		}
		err = s.repairHandoff(ctx, &r)
	case h.Confirm:
		if r.Phase != h.Ready || c.Token == "" || !time.Now().Before(r.Deadline) || !s.authorizedHandoff(ctx, r) {
			return r, ErrConflict
		}
		err = s.confirmHandoff(ctx, &r, c)
	default:
		return r, ErrInput
	}
	return r, err
}

// dispatchHandoff 先持久登记消息身份，再交给主 Bot 的独立 Graph。模型并发受原调度器限制。
func (s *Service) dispatchHandoff(ctx context.Context, r *h.Record, first int, texts []string) error {
	if err := s.storeHandoff(ctx, r); err != nil {
		return err
	}
	for i, text := range texts {
		if !s.authorizedHandoff(ctx, *r) || !time.Now().Before(r.Deadline) || s.handoffs.bridge.Dispatch(ctx, *r, r.Jobs[first+i], text) != nil {
			r.Phase, r.Note = h.Stopping, "派发未确认"
			return s.storeHandoff(ctx, r)
		}
	}
	return nil
}

// repairHandoff 只发送已经核对的失败坐标，不读取原始页面内容或复制聊天回复。
func (s *Service) repairHandoff(ctx context.Context, r *h.Record) error {
	msg := r.Share
	r.Jobs = append(r.Jobs, h.Job{ID: uuid.NewString(), Member: r.Jobs[0].Member})
	r.Phase, r.Note, r.Share = h.Repairing, "等待开发修复，复测须登记新版本并重新确认", ""
	return s.dispatchHandoff(ctx, r, len(r.Jobs)-1, []string{msg})
}

// confirmHandoff 使用当前预览和现场部署，先保留请求身份再受理。探测期间允许用户停止。
func (s *Service) confirmHandoff(ctx context.Context, r *h.Record, c h.Command) error {
	input := Start{ProjectID: r.Project, EnvironmentID: r.Environment, AcceptanceToken: c.Token, Parameters: c.Parameters, Viewport: Desktop, RequestID: conversationRunPrefix + "handoff_" + newID()}
	s.handoffs.Unlock()
	dep, err := s.verifyTaskDeployment(ctx, r.Task, input, "")
	s.handoffs.Lock()
	if err != nil {
		return err
	}
	var current h.Record
	if err = s.repo.get(ctx, handoffDoc, handoffKey(r.Session, r.Task), &current); err != nil {
		return err
	}
	if current.Revision != r.Revision || !s.authorizedHandoff(ctx, *r) || !time.Now().Before(r.Deadline) {
		return ErrConflict
	}
	if dep.evidence.Version == r.Version {
		return invalid("修复后请先核对新的部署版本")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var t DevelopmentTask
	if err := s.repo.get(ctx, taskDoc, r.Task, &t); err != nil {
		return err
	}
	preview, err := s.previewAcceptance(ctx, t, dep.environment)
	if err != nil || preview.Token != c.Token || t.Revision != r.Requirement {
		return ErrConflict
	}
	if len(preview.Items) == 0 || preview.Summary.Ready != len(preview.Items) {
		return invalid("请先补齐全部规则的断言和运行条件")
	}
	var digests []string
	for _, item := range preview.Items {
		digests = append(digests, planDigest([]any{item.Requirement.ID, item.Requirement.Expected, item.Requirement.Verification, item.Digest}))
		for _, k := range item.Parameters {
			if _, ok := input.Parameters[k]; !ok {
				return invalid("请填写本轮参数：" + k)
			}
		}
	}
	scope := dep.environment
	scope.Version = "" // 复测只允许部署变化，凭据别名、地址和操作范围保持不变。
	digest := planDigest([]any{scope, digests, input.Parameters})
	if r.Digest != "" && r.Digest != digest {
		return invalid("定义或输入已经变化，请停止后重新发起协作")
	}
	old := *r
	r.Previous, r.Proposal, r.Run, r.Version, r.Digest = r.Run, input.RequestID, "REQ-"+input.RequestID, dep.evidence.Version, digest
	r.Detail = ""
	r.Phase, r.Note = h.Running, "已确认范围，等待实际测试报告"
	if err = s.storeHandoff(ctx, r); err != nil {
		return err
	}
	if _, err = s.start(ctx, input, Manual, r.Previous, "", nil, r.Task, dep); err != nil {
		old.Revision = r.Revision
		return errors.Join(err, s.storeHandoff(ctx, &old))
	}
	return nil
}

// advanceHandoff 只消费已登记的任务与测试引用。失败、中断、未知状态均不得当作成功。
func (s *Service) advanceHandoff(ctx context.Context, r *h.Record) error {
	before := planDigest(r)
	if r.Phase != h.Stopping && (!time.Now().Before(r.Deadline) || !s.authorizedHandoff(ctx, *r)) {
		r.Phase, r.Note, r.Auto = h.Stopping, "授权或任务范围发生变化", false
		if !time.Now().Before(r.Deadline) {
			r.Note = "已达到时间上限"
		}
		if err := s.storeHandoff(ctx, r); err != nil {
			return err
		}
	}
	switch r.Phase {
	case h.Stopping, h.Preparing, h.Repairing:
		waiting, failed := false, false
		for i, j := range r.Jobs {
			if j.Phase == task.Succeeded || j.Phase == task.Cancelled || j.Phase == task.Failed {
				continue
			}
			job, err := s.handoffs.bridge.Inspect(ctx, *r, j, r.Phase == h.Stopping)
			if err != nil {
				// 存储瞬时故障没有提供终态证据，保持原检查点重查。
				if !errors.Is(err, task.ErrConflict) {
					return err
				}
				failed = true
				continue
			}
			r.Jobs[i] = job
			switch job.Phase {
			case task.Succeeded:
			case task.Failed, task.Cancelled, task.Unknown:
				failed = true
			default:
				waiting = true
			}
		}
		if r.Phase == h.Stopping {
			if r.Run != "" {
				run, err := s.Run(ctx, r.Run)
				if err != nil && !errors.Is(err, ErrMissing) {
					return err
				}
				if err == nil && !terminal(run.Status) && run.TaskID == r.Task && run.Start.RequestID == r.Proposal {
					if err := s.Cancel(ctx, r.Run); err != nil {
						return err
					}
					waiting = true
				}
			}
			if !waiting {
				r.Phase = h.Stopped
				r.Note += "。已停止协作，已有报告仍可查看"
				if failed {
					r.Note += "。部分主任务回执需在主对话核对"
				}
			}
		} else if failed {
			r.Phase, r.Note = h.Stopping, "成员任务未交付，停止后续派发"
		} else if !waiting {
			r.Phase, r.Note = h.Ready, "准备已完成，请核对部署、验收范围和输入"
		}
	case h.Running:
		run, err := s.Run(ctx, r.Run)
		if err != nil && !errors.Is(err, ErrMissing) {
			return err
		}
		if err != nil || run.TaskID != r.Task || run.Start.RequestID != r.Proposal {
			r.Phase, r.Note = h.Blocked, "受理结果未知，请核对原报告，未自动重发"
		} else if terminal(run.Status) {
			if err := s.settleHandoff(ctx, r, run); err != nil {
				return err
			}
			if r.Auto && r.CanRepair(time.Now()) && s.authorizedHandoff(ctx, *r) {
				return s.repairHandoff(ctx, r)
			}
		}
	}
	if before != planDigest(r) {
		return s.storeHandoff(ctx, r)
	}
	return nil
}

// settleHandoff 对照实测版本和逐条证据，单纯模型答复或步骤运行成功都不能替代验收。
func (s *Service) settleHandoff(ctx context.Context, r *h.Record, run Run) error {
	r.Share = ""
	r.Phase, r.Note = h.Blocked, "执行受阻或证据不足，请检查报告中的环境、登录、定位与清理结果"
	p, err := s.PreviewTaskAcceptance(ctx, r.Task)
	if err != nil {
		return err
	}
	if run.Deployment == nil || run.Deployment.Version != r.Version || p.Environment != run.Environment || p.Token != run.Start.AcceptanceToken || len(p.Items) == 0 {
		return nil
	}
	if run.Status == Passed && p.Summary.Passed == len(p.Items) && !slices.ContainsFunc(p.Items, func(i TaskAcceptanceItem) bool { return i.LastRun != run.ID || i.Outcome != Passed }) {
		r.Phase, r.Note = h.Passed, "当前部署全部验收通过，可在测试任务中加入回归套件"
		return nil
	}
	if run.Status != Failed {
		return nil
	}
	points := failurePoints(run)
	if len(points) > 0 {
		r.Detail = defectText(run, points[0])
	}
	// 漏记的清理和未决副作用交回人工，不由模型修复重放。
	for b, batch := range run.Batches {
		for index, step := range batch.Steps {
			if step.Phase == Cleanup && !slices.ContainsFunc(run.Results, func(x StepResult) bool { return x.Batch == b && x.Index == index && x.Status == Passed }) {
				return nil
			}
		}
	}
	if len(points) == 0 {
		return nil
	}
	for _, pt := range points {
		if pt.category != FailureAssertion || !slices.ContainsFunc(run.Acceptance, func(a Acceptance) bool {
			return a.Included && slices.Contains(a.Evidence, AssertionResultRef{Batch: pt.batch, Index: pt.index})
		}) {
			return nil
		}
		if slices.Contains(r.Failures, pt.signature) {
			r.Note = "同一断言再次失败，停止自动修复"
			return nil
		}
	}
	if len(r.Jobs)-2 >= r.Limit {
		r.Note = "修复次数已用完，请人工处理"
		return nil
	}
	for _, pt := range points {
		r.Failures = append(r.Failures, pt.signature)
	}
	pt := points[0]
	r.Phase, r.Note = h.Defect, "业务断言失败，等待确认分享给开发成员"
	r.Share = fmt.Sprintf("请排查验收失败并交付可复测的新版本。报告 %s，环节 %d，步骤 %d，业务断言不符。未经授权不要部署。", run.ID, pt.batch+1, pt.index+1)
	return nil
}

// deliverHandoff 确保主对话回执已落库后才允许同一会话开始新协作。调用方持有交接锁。
func (s *Service) deliverHandoff(ctx context.Context, r *h.Record) error {
	if !r.Pending || !r.Terminal() {
		return ErrConflict
	}
	if err := s.handoffs.bridge.Report(ctx, *r); err != nil {
		return err
	}
	key := handoffKey(r.Session, r.Task)
	r.Pending = false
	if err := s.repo.save(ctx, handoffDoc, key, r); err != nil {
		return err
	}
	delete(s.handoffs.active, key)
	return nil
}
