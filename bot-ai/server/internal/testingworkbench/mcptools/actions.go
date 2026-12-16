package mcptools

import (
	"context"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/builtin"
	wb "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	"slices"
)

// retryMode 将原快照复测与按当前修订新建运行区分开。
type retryMode string

const (
	original retryMode = "original" // 保留原定义与输入。
	current  retryMode = "current"  // 重新预览当前修订。
)

// input 只承载已通过单工具 Schema 的业务字段，不允许传来源和用户授权。
type input struct {
	ProjectID     string        // 测试项目。
	EnvironmentID string        // 已登记环境。
	AssetID       string        // 项目内定义。
	Revision      int           // 预期草稿修订。
	Fingerprint   string        // YAML 文件指纹。
	YAML          string        // 完整 V1 或 V2 草稿。
	Query         string        // 资产名包含词。
	Offset        int           // 分页偏移。
	Goal          string        // 生成目标。
	JobID         string        // 草稿生成作业。
	RunID         string        // 持久运行号。
	Target        wb.ToolTarget // 预览目标。
	Viewport      wb.Viewport   // 运行视口。
	Index         int           // 同条消息的操作序号。
	Mode          retryMode     // 复测方式。
}

// call 从会话解析项目后才允许访问资产、报告和已配置的真实环境。
func (k action) call(ctx context.Context, s *wb.Service, scope builtin.Scope, in input) (any, error) {
	projects, task, err := s.ToolProjects(ctx, scope)
	if err != nil {
		return nil, err
	}
	visible := []object{}
	for _, p := range projects {
		v := object{"id": p.ID, "name": p.Name, "revision": p.Revision, "environmentCount": len(p.Environments)}
		if task.ProjectID == p.ID {
			v["linkedTask"] = object{"id": task.ID, "name": task.Name, "environmentId": task.EnvironmentID}
		}
		visible = append(visible, v)
	}
	if k == ProjectList || k == ProjectGet && in.ProjectID == "" {
		return object{"projects": visible, "next": "未找到项目时请在会话测试侧栏关联任务，或选择已登记的项目工作空间"}, nil
	}
	pos := slices.IndexFunc(projects, func(p wb.Project) bool { return p.ID == in.ProjectID })
	if pos < 0 {
		return nil, wb.ErrMissing
	}
	p := projects[pos]
	switch k {
	case ProjectGet:
		return visible[pos], nil
	case EnvironmentList:
		envs := []object{}
		for _, e := range p.Environments {
			envs = append(envs, object{"id": e.ID, "name": e.Name, "version": e.Version, "loginConfigured": e.CredentialRef != ""})
		}
		return envs, nil
	case EnvironmentCheck:
		result, e := s.CheckEnvironment(ctx, p.ID, in.EnvironmentID)
		if e != nil {
			return nil, e
		}
		for _, env := range p.Environments {
			if env.ID == in.EnvironmentID {
				return object{"status": result.Status, "version": env.Version, "loginConfigured": env.CredentialRef != "", "environmentId": env.ID}, nil
			}
		}
		return nil, wb.ErrMissing
	case Search:
		assets, e := s.ToolAssets(ctx, p.ID, in.Query, in.Offset)
		summaries := []object{}
		for _, a := range assets {
			summaries = append(summaries, summary(a))
		}
		return summaries, e
	case AssetGet, Validate, Update:
		a, e := s.ProjectAsset(ctx, p.ID, in.AssetID)
		if e != nil {
			return nil, e
		}
		if in.Revision != 0 && a.Revision != in.Revision {
			return nil, wb.ErrConflict
		}
		if k == Validate {
			if a.Kind != wb.Flow {
				return nil, wb.ErrInput
			}
			return s.InspectFlow(ctx, p.ID, a.Draft.Members)
		}
		view := summary(a)
		if a.Kind != wb.Case && a.Kind != wb.Flow {
			if k == Update {
				return nil, wb.ErrInput
			}
			return view, nil
		}
		source, e := s.ReadAssetYAML(ctx, p.ID, a.ID)
		if e != nil {
			return nil, e
		}
		if source.Revision != a.Revision {
			return nil, wb.ErrConflict
		}
		if k == Update {
			if in.Fingerprint == "" || in.Fingerprint != source.Fingerprint || source.Changed || a.Revision != in.Revision {
				return nil, wb.ErrConflict
			}
			next, e := wb.PreviewAssetYAML(wb.AssetYAMLForm{Kind: a.Kind, Text: in.YAML})
			if e != nil {
				return nil, e
			}
			a.Draft = next.Draft
			saved, e := s.SaveAssetYAML(ctx, a, false, false, wb.AssetYAMLEdit{Text: &in.YAML, Fingerprint: in.Fingerprint})
			if e != nil {
				return nil, e
			}
			return object{"before": view, "draft": summary(saved), "activated": false}, nil
		}
		if a.Kind == wb.Case {
			view["variables"] = wb.ToolVariables(a.Draft)
		}
		view["fingerprint"] = source.Fingerprint
		view["externalChange"] = source.Changed
		view["steps"] = steps(a.Draft.Steps)
		ids := []string{}
		for _, m := range a.Draft.Members {
			ids = append(ids, m.ID)
		}
		view["memberIds"] = ids
		return view, nil
	case CaseGenerate, FlowGenerate:
		kind := wb.Case
		if k == FlowGenerate {
			kind = wb.Flow
		}
		id, e := s.QueueToolDraft(ctx, p.ID, in.Goal, kind)
		return object{"jobId": id}, e
	case JobGet:
		job, e := s.DraftProgress(p.ID, in.JobID)
		result := object{"id": job.ID, "status": job.Status, "stages": job.Stages}
		if job.Asset != nil {
			result["asset"] = summary(*job.Asset)
		}
		return result, e
	case Preview:
		card, e := s.ProposeToolRun(ctx, scope, p.ID, in.EnvironmentID, in.Target, in.Viewport, "", false, in.Index)
		return receipt(card), e
	case Status, Report, Analyze, Cancel, Retry:
		run, e := s.Run(ctx, in.RunID)
		if e != nil || run.Start.ProjectID != p.ID {
			return nil, wb.ErrMissing
		}
		switch k {
		case Retry:
			if in.Mode != original && in.Mode != current || run.Status == wb.Queued || run.Status == wb.Running || run.Status == wb.Stopping {
				return nil, wb.ErrInput
			}
			target := wb.ToolTarget{Kind: wb.TaskTarget, ID: run.TaskID, RuleIDs: run.Start.RuleIDs}
			if run.Start.AssetID != "" {
				a, e := s.ProjectAsset(ctx, p.ID, run.Start.AssetID)
				if e != nil {
					return nil, e
				}
				target = wb.ToolTarget{ID: a.ID, Kind: a.Kind}
			}
			card, e := s.ProposeToolRun(ctx, scope, p.ID, run.Start.EnvironmentID, target, run.Start.Viewport, run.ID, in.Mode == original, in.Index)
			return receipt(card), e
		case Cancel:
			if e = s.Cancel(ctx, run.ID); e != nil {
				return nil, e
			}
			run, e = s.Run(ctx, run.ID)
			if e != nil {
				return nil, e
			}
		}
		view := object{"runId": run.ID, "status": run.Status, "deployment": run.Environment.Version, "completed": len(run.Results), "previous": run.Previous}
		if k == Report || k == Analyze {
			points := []object{}
			for _, step := range run.Results {
				if k == Report || step.Status == wb.Failed || step.Status == wb.Blocked {
					points = append(points, object{"batch": step.Batch, "index": step.Index, "status": step.Status})
				}
			}
			view["steps"] = points
			if k == Analyze {
				view["issues"] = wb.ToolFailures(run)
				switch {
				case run.BrowserFailure != nil:
					view["advice"] = "浏览器受阻，请在原报告核对并修复环境"
				case run.Status == wb.Failed:
					view["advice"] = "按失败坐标核对定位、预期及实际结果，业务原因待确认"
				case run.Status == wb.Blocked:
					view["advice"] = "核对部署、登录和前置步骤后再申请复测"
				default:
					view["advice"] = "以报告实测状态为准，独立试跑不代表任务验收"
				}
			}
		}
		return view, nil
	}
	return nil, wb.ErrInput
}

// summary 只公开引用、名称和修订，避免把账号、页面原文和数据来源传给模型。
func summary(a wb.Asset) object {
	return object{"sourceId": a.Draft.SourceID, "id": a.ID, "name": a.Draft.Name, "kind": a.Kind, "revision": a.Revision, "hasCurrent": a.Current != nil || len(a.Versions) > 0, "gapCount": len(a.DraftGaps), "stepCount": len(a.Draft.Steps), "memberCount": len(a.Draft.Members)}
}

// steps 只投影操作和定位类型，省略输入值和请求体。
func steps(values []wb.Step) []object {
	out := []object{}
	for _, step := range values {
		out = append(out, object{"id": step.ID, "name": step.Name, "action": step.Action, "phase": step.Phase, "locator": step.Locator, "output": step.Output})
	}
	return out
}

// receipt 绝不把确认令牌、现场参数或完整规则放进工具响应。
func receipt(card wb.ConversationRun) object {
	out := object{"proposalId": card.ID}
	if card.Run != nil {
		out["state"] = wb.ProposalAccepted
		out["runId"] = card.Run.ID
		out["status"] = card.Run.Status
	}
	if card.Preview != nil {
		out["state"] = wb.ProposalWaiting
		out["deployment"] = card.Preview.Environment.Version
		out["effects"] = card.Effects
		items := []object{}
		for _, i := range card.Preview.Items {
			items = append(items, object{"id": i.Requirement.ID, "included": i.Included, "reason": i.Reason, "parameters": i.Parameters})
		}
		out["items"] = items
		out["next"] = "请用户在原消息核对并确认运行"
	}
	return out
}
