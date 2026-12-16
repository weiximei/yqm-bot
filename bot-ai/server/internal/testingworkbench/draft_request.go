package testingworkbench

import (
	"context"
	"slices"
	"strings"
)

// draftGoalLimit 限制传给生成流程的目标长度，单位为 UTF-8 字节。
const draftGoalLimit = 8000

// DraftRevision 标记要继续补齐的已保存草稿，防止覆盖并发编辑。
type DraftRevision struct {
	ID       string `json:"id"`       // 当前项目中待补齐的用例或编排 ID。
	Revision int    `json:"revision"` // 调用方读取的草稿修订，必须为正整数。
}

// DraftRequest 是用例和编排生成的公共输入。调用方先把业务来源映射为已登记的测试项目和目标。
type DraftRequest struct {
	ProjectID       string         // 必填，工作台已登记的测试项目 ID。
	Goal            string         // 新建和编排补齐必填，首尾空白会被去除，最多 8000 个 UTF-8 字节。
	Module          string         // 可选业务模块名称，空值沿用生成或原草稿的模块。
	ConnectionID    string         // 已登记的模型连接 ID，空值使用服务默认连接。
	RequestID       string         // 可选，供 DraftProgress 查询本轮短期进度，不能重复使用。
	Resume          *DraftRevision // 继续补齐时传入已保存的草稿 ID 和修订，空值新建。
	DraftReferences                // 可选页面及关联源码定位参考。
}

// CaseDraftRequest 在共同输入之外，接收继续补齐单条用例时用户确认的实际缺项。
type CaseDraftRequest struct {
	DraftRequest                   // 本轮用例的项目、目标及可选续生成信息。
	CaseAnswers  []CaseDraftAnswer // Resume 非空时至少提供一项，新建时留空。
}

// DraftInputField 是生成请求中可以定位到的字段，值沿用本机 HTTP 请求名。
type DraftInputField string

const (
	DraftInputKind           DraftInputField = "kind"            // HTTP 入口选择的资产类型。
	DraftInputProjectID      DraftInputField = "projectId"       // 待写入的测试项目。
	DraftInputGoal           DraftInputField = "goal"            // 测试目标。
	DraftInputRequestID      DraftInputField = "requestId"       // 进度查询标识。
	DraftInputResumeID       DraftInputField = "resume.id"       // 待补齐草稿的资产 ID。
	DraftInputResumeRevision DraftInputField = "resume.revision" // 待补齐草稿的当前修订。
	DraftInputCaseAnswers    DraftInputField = "caseAnswers"     // 单条用例的缺项补填内容。
)

// DraftInputError 表示可定位到请求字段的生成参数错误，调用方可用 errors.As 读取该字段。
type DraftInputError struct {
	Field   DraftInputField // 出错的输入字段或嵌套字段路径。
	Message string          // 可直接呈现给调用方的校验说明。
}

// Error 返回可展示的字段校验原因。
func (e *DraftInputError) Error() string { return e.Message }

// Unwrap 保留测试领域通用的输入错误分类。
func (e *DraftInputError) Unwrap() error { return ErrInput }

// GenerateCaseDraft 通过已装配的测试服务起草或补齐单条用例，并保存可编辑的草稿。
// 缺少生成信息时返回草稿及 DraftGaps。参数错误返回 DraftInputError，过期修订返回 ErrConflict。
// 已受理的生成由服务管理，请求上下文结束时只停止等待。提供 RequestID 可继续查询 DraftProgress。
//
//	asset, err := testingService.GenerateCaseDraft(ctx, testingworkbench.CaseDraftRequest{
//		DraftRequest: testingworkbench.DraftRequest{ProjectID: projectID, Goal: "核对订单状态"},
//	})
func (s *Service) GenerateCaseDraft(ctx context.Context, request CaseDraftRequest) (Asset, error) {
	if err := ctx.Err(); err != nil {
		return Asset{}, err
	}
	prepared, err := request.DraftRequest.prepare(request.Resume == nil)
	if err != nil {
		return Asset{}, err
	}
	switch {
	case prepared.Resume == nil && len(request.CaseAnswers) > 0:
		return Asset{}, &DraftInputError{Field: DraftInputCaseAnswers, Message: "请指定待补齐的用例草稿后再提交补填内容"}
	case prepared.Resume != nil && len(request.CaseAnswers) == 0:
		return Asset{}, &DraftInputError{Field: DraftInputCaseAnswers, Message: "请至少填写一项当前缺少的信息"}
	}
	request.DraftRequest = prepared
	request.CaseAnswers = slices.Clone(request.CaseAnswers)
	return s.runDraft(ctx, request.ProjectID, request.RequestID, Case, func(run context.Context, progress draftProgress) (Asset, error) {
		return s.draftCase(run, request, progress)
	}, false)
}

// GenerateFlowDraft 通过已装配的测试服务起草或补齐测试编排，优先复用同项目用例。
// 返回保存后的编排，待补环节保留空引用。参数错误返回 DraftInputError，过期修订返回 ErrConflict。
// 已受理的生成由服务管理，请求上下文结束时只停止等待。提供 RequestID 可继续查询 DraftProgress。
//
//	asset, err := testingService.GenerateFlowDraft(ctx, testingworkbench.DraftRequest{
//		ProjectID: projectID, Goal: "验证从订单列表进入订单详情",
//	})
func (s *Service) GenerateFlowDraft(ctx context.Context, request DraftRequest) (Asset, error) {
	if err := ctx.Err(); err != nil {
		return Asset{}, err
	}
	prepared, err := request.prepare(true)
	if err != nil {
		return Asset{}, err
	}
	return s.runDraft(ctx, prepared.ProjectID, prepared.RequestID, Flow, func(run context.Context, progress draftProgress) (Asset, error) {
		return s.draftFlow(run, prepared, progress)
	}, false)
}

// prepare 统一验收两种生成的公共参数。复制引用供业务任务在调用方断开后继续使用。
func (r DraftRequest) prepare(goalRequired bool) (DraftRequest, error) {
	r.Goal = strings.TrimSpace(r.Goal)
	if strings.TrimSpace(r.ProjectID) == "" {
		return DraftRequest{}, &DraftInputError{Field: DraftInputProjectID, Message: "请选择测试项目"}
	}
	if err := validateDraftGoal(r.Goal, goalRequired); err != nil {
		return DraftRequest{}, err
	}
	if r.RequestID != "" && !identifier.MatchString(r.RequestID) {
		return DraftRequest{}, &DraftInputError{Field: DraftInputRequestID, Message: "生成请求标识须为 1 至 64 个字母、数字、点、下划线或连字符，并以字母或下划线开头"}
	}
	if r.Resume != nil {
		if strings.TrimSpace(r.Resume.ID) == "" {
			return DraftRequest{}, &DraftInputError{Field: DraftInputResumeID, Message: "请选择待补齐的草稿"}
		}
		if r.Resume.Revision <= 0 {
			return DraftRequest{}, &DraftInputError{Field: DraftInputResumeRevision, Message: "请提供待补齐草稿的当前修订"}
		}
		r.Resume = new(*r.Resume)
	}
	if r.Page != nil {
		r.Page = new(*r.Page)
	}
	if r.Source != nil {
		r.Source = new(*r.Source)
	}
	if r.UseExisting != nil {
		r.UseExisting = new(*r.UseExisting)
	}
	return r, nil
}

// validateDraftGoal 核对已去除首尾空白的生成目标，公共入口与内部用例生成共用。
func validateDraftGoal(goal string, required bool) error {
	switch {
	case required && goal == "":
		return &DraftInputError{Field: DraftInputGoal, Message: "请描述测试目标、操作及预期结果"}
	case len(goal) > draftGoalLimit:
		return &DraftInputError{Field: DraftInputGoal, Message: "测试目标和补充信息过长，请精简后重试。"}
	default:
		return nil
	}
}
