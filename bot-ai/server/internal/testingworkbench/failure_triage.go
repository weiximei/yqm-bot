package testingworkbench

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// FailureCategory 表示可用于归组和分享的失败类别。
type FailureCategory string

const (
	FailureOperation FailureCategory = "operation" // 没有更细分类的步骤失败。
	FailureAssertion FailureCategory = "assertion" // 业务或界面断言未满足。
	FailureTarget    FailureCategory = "target"    // 页面目标不存在、重复或无法操作。
	FailureLogin     FailureCategory = "login"     // 测试站点要求建立或确认登录。
	FailureBlocked   FailureCategory = "blocked"   // 前置条件或执行过程受阻。
	FailureBrowser   FailureCategory = "browser"   // 有公开分类的浏览器故障。
)

// FailureOccurrence 是组内单轮的可操作报告索引。
type FailureOccurrence struct {
	RunID   string    `json:"runId"`   // 报告身份。
	At      time.Time `json:"at"`      // UTC 结算时间，旧记录回退到受理时间。
	Version string    `json:"version"` // 被测版本，未登记时为空。
}

// FailureGroup 汇总同项目、环境与步骤的同类故障。Resolved 表示存在已核验的关联复测。
type FailureGroup struct {
	ID          string              `json:"id"`                 // 由稳定故障坐标生成的摘要 ID。
	ProjectID   string              `json:"projectId"`          // 用来打开相应项目内的报告。
	Environment string              `json:"environment"`        // 最近失败时的环境名称。
	Case        string              `json:"case"`               // 最近失败时的环节或运行名称。
	Step        string              `json:"step"`               // 失败步骤名称，运行级受阻为空。
	Category    FailureCategory     `json:"category"`           // 用于展示与筛选的失败类别。
	Occurrences []FailureOccurrence `json:"occurrences"`        // 按时间倒序，每轮一条。
	Resolved    *FailureOccurrence  `json:"resolved,omitempty"` // 同范围关联复测，仍有失败时为空。
}

// DefectSummary 是同源接口返回的纯文本缺陷摘要。
type DefectSummary struct {
	Text       string `json:"text"`       // 仅含有限报告元数据及结构化结论，无现场原文。
	ReportPath string `json:"reportPath"` // 原报告的本机工作台相对路径。
}

// failurePoint 将实际结果投影到汇总和关联复测所需的比较坐标。
type failurePoint struct {
	signature string          // 与具体部署及批次序号解耦的用例和步骤身份。
	category  FailureCategory // 可分享的失败类别。
	code      string          // 类别内具体原因，以公开枚举或通用分类表示。
	batch     int             // 本轮环节下标，运行级故障为 -1。
	index     int             // 本轮步骤下标，运行级故障为 -1。
	result    StepResult      // 实际结果，用于安全证据摘要。
}

// FailureGroups 在指定项目或全局近期终态内计算重复故障和关联复测。
//
//	groups, err := service.FailureGroups(ctx, projectID)
func (s *Service) FailureGroups(ctx context.Context, projectID string) ([]FailureGroup, error) {
	runs, err := s.repo.recentFailureRuns(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return groupFailures(runs), nil
}

// groupFailures 使用已冻结的报告，逐组核对现行失败和后续关联复测。
func groupFailures(runs []Run) []FailureGroup {
	byRun := make(map[string]Run, len(runs))
	byPrevious := make(map[string][]Run)
	slices.SortFunc(runs, func(a, b Run) int {
		if order := failureTime(b).Compare(failureTime(a)); order != 0 {
			return order
		}
		return strings.Compare(b.ID, a.ID)
	})
	groups := make([]FailureGroup, 0)
	indexes := make(map[string]int)
	latest := make(map[string][]failurePoint)
	for _, run := range runs {
		byRun[run.ID] = run
		if run.Previous != "" {
			byPrevious[run.Previous] = append(byPrevious[run.Previous], run)
		}
		for _, point := range failurePoints(run) {
			location := ""
			if point.batch >= 0 {
				step := run.Batches[point.batch].Steps[point.index]
				location = failureDigest(step.Target, step.Scope, step.Locator, step.PagePath, step.Frames)
			}
			key := failureDigest(run.Start.ProjectID, run.Start.EnvironmentID, point.signature, point.category, point.code, location)
			index, found := indexes[key]
			if !found {
				group := FailureGroup{ID: key, ProjectID: run.Start.ProjectID, Environment: run.Environment.Name,
					Case: run.Name, Category: point.category}
				if point.batch >= 0 {
					batch := run.Batches[point.batch]
					group.Case, group.Step = batch.Name, batch.Steps[point.index].Name
				}
				index = len(groups)
				indexes[key] = index
				groups = append(groups, group)
			}
			group := &groups[index]
			if len(group.Occurrences) == 0 || group.Occurrences[len(group.Occurrences)-1].RunID != run.ID {
				group.Occurrences = append(group.Occurrences, failureOccurrence(run))
			}
			if group.Occurrences[0].RunID == run.ID {
				latest[key] = append(latest[key], point)
			}
		}
	}
	for i := range groups {
		group := &groups[i]
		original := byRun[group.Occurrences[0].RunID]
		group.Resolved = resolvedBy(original, latest[group.ID], byPrevious)
	}
	return groups
}

// failurePoints 从失败终态提取根步骤。依赖受阻留在原报告，整轮缺少根步骤时使用运行故障。
func failurePoints(run Run) []failurePoint {
	if run.Status != Failed && run.Status != Blocked {
		return nil
	}
	var points []failurePoint
	if run.BrowserFailure != nil {
		points = append(points, failurePoint{signature: runIdentity(run), batch: -1, index: -1,
			category: FailureBrowser, code: string(run.BrowserFailure.Issue)})
	}
	for _, result := range run.Results {
		if result.Status != Failed && result.Status != Blocked ||
			result.Status == Blocked && result.Actual == "依赖的前序步骤失败或缺少输入" {
			continue
		}
		signature := failureStepIdentity(run, result)
		if signature == "" {
			continue
		}
		point := failurePoint{signature: signature, category: FailureOperation, batch: result.Batch,
			index: result.Index, result: result}
		if result.Status == Blocked {
			point.category = FailureBlocked
		} else if summaryHTTPStatus.MatchString(result.Actual) {
			point.category = FailureAssertion
		}
		if diagnostic := result.Diagnostic; diagnostic != nil {
			switch diagnostic.Issue {
			case LocatorMissing, LocatorMultiple, LocatorUnusable:
				point.category, point.code = FailureTarget, string(diagnostic.Issue)
			case LocatorLogin:
				point.category = FailureLogin
			case LocatorMismatch:
				point.category = FailureAssertion
			}
		}
		points = append(points, point)
	}
	if len(points) == 0 {
		category := FailureOperation
		if run.Status == Blocked {
			category = FailureBlocked
		}
		points = append(points, failurePoint{signature: runIdentity(run), batch: -1, index: -1, category: category})
	}
	return points
}

// runIdentity 使用冻结资产或任务身份。只有早期匿名运行回退到快照名称。
func runIdentity(run Run) string {
	if run.Start.AssetID != "" || run.TaskID != "" {
		return failureDigest(run.Start.AssetID, run.TaskID)
	}
	return failureDigest(run.Name)
}

// failureStepIdentity 对照冻结步骤，在原计划与失败成员复测之间保持身份。
func failureStepIdentity(run Run, result StepResult) string {
	if result.Batch < 0 || result.Batch >= len(run.Batches) {
		return ""
	}
	batch := run.Batches[result.Batch]
	if result.Index < 0 || result.Index >= len(batch.Steps) {
		return ""
	}
	step := batch.Steps[result.Index]
	asset := batch.AssetID
	if asset == "" {
		asset = failureDigest(runIdentity(run), batch.Name)
	}
	return failureDigest(asset, result.Index, step.Name, step.Action, step.Phase, step.Value,
		step.ExpectedStatus, step.ExpectedJSON, step.Attribute, step.Count, step.ExpectedSHA256, step.ExpectedDownloadText)
}

// failureDigest 组合不直接展示的比较值，避免步骤值进入聚合响应。
func failureDigest(values ...any) string {
	raw, _ := json.Marshal(values)
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

// failureTime 优先使用终态结算时间，兼容缺少结算时间的旧报告。
func failureTime(run Run) time.Time {
	if run.Finished != nil {
		return *run.Finished
	}
	return run.Created
}

// failureOccurrence 提取报告身份、版本和时间。
func failureOccurrence(run Run) FailureOccurrence {
	version := run.Environment.Version
	if run.Deployment != nil && run.Deployment.Version != "" {
		version = run.Deployment.Version
	}
	return FailureOccurrence{RunID: run.ID, At: failureTime(run), Version: version}
}

// resolvedBy 沿报告复测关系查找通过的后继。使用已访问集合兼容历史异常数据。
func resolvedBy(original Run, points []failurePoint, byPrevious map[string][]Run) *FailureOccurrence {
	queue := []string{original.ID}
	seen := map[string]bool{original.ID: true}
	var resolution *FailureOccurrence
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, candidate := range byPrevious[id] {
			if seen[candidate.ID] || candidate.Start.ProjectID != original.Start.ProjectID ||
				candidate.Start.EnvironmentID != original.Start.EnvironmentID {
				continue
			}
			seen[candidate.ID] = true
			queue = append(queue, candidate.ID)
			if candidate.Status != Passed || !failureTime(candidate).After(failureTime(original)) ||
				!coversFailure(original, points, candidate) {
				continue
			}
			item := failureOccurrence(candidate)
			if resolution == nil || item.At.After(resolution.At) {
				resolution = &item
			}
		}
	}
	return resolution
}

// coversFailure 要求实际通过步骤能明确对应失败项，重复的同身份步骤保守保留。
func coversFailure(original Run, points []failurePoint, retest Run) bool {
	if len(points) != 1 {
		return false
	}
	point := points[0]
	if point.batch == -1 {
		return retest.BrowserFailure == nil && runIdentity(original) == runIdentity(retest) &&
			(len(original.Batches) == 0 || len(original.Batches) == len(retest.Batches))
	}
	passed := 0
	for _, result := range retest.Results {
		if result.Status == Passed && failureStepIdentity(retest, result) == point.signature {
			passed++
		}
	}
	return passed == 1
}

// BuildDefectSummary 返回持久报告的脱敏缺陷说明。无坐标时使用第一个实际失败点。
//
//	summary, err := service.BuildDefectSummary(ctx, runID, nil)
func (s *Service) BuildDefectSummary(ctx context.Context, id string, coordinate *AssertionResultRef) (DefectSummary, error) {
	run, err := s.Run(ctx, id)
	if err != nil {
		return DefectSummary{}, err
	}
	points := failurePoints(run)
	if len(points) == 0 {
		return DefectSummary{}, invalid("请从失败或受阻的报告生成缺陷摘要")
	}
	point := points[0]
	if coordinate != nil {
		at := slices.IndexFunc(points, func(p failurePoint) bool { return p.batch == coordinate.Batch && p.index == coordinate.Index })
		if at < 0 {
			return DefectSummary{}, invalid("该坐标没有可分享的实际失败")
		}
		point = points[at]
	}
	return DefectSummary{Text: defectText(run, point), ReportPath: runReportPath(run)}, nil
}

// runReportPath 生成当前运行的同源完整报告入口。
func runReportPath(run Run) string {
	query := url.Values{"workspace": {"testing"}, "section": {"report"}, "project": {run.Start.ProjectID}, "detail": {run.ID}}
	return "/?" + query.Encode()
}

// defectText 只输出报告元数据、固定分类和有限的数值诊断。
func defectText(run Run, point failurePoint) string {
	category := map[FailureCategory]string{
		FailureOperation: "步骤失败", FailureAssertion: "断言不符", FailureTarget: "定位失败",
		FailureLogin: "需要登录", FailureBlocked: "执行受阻", FailureBrowser: "浏览器故障",
	}[point.category]
	location := "运行阶段"
	expected, actual := "已配置的检查可以执行并通过", category
	if point.batch >= 0 {
		step := run.Batches[point.batch].Steps[point.index]
		location = fmt.Sprintf("环节 %d，步骤 %d（%s）", point.batch+1, point.index+1, step.Action)
		switch {
		case step.Action == HTTPStatus || step.Action == HTTPRequest:
			status := step.ExpectedStatus
			if status == 0 {
				status = 200
			}
			expected = fmt.Sprintf("HTTP 状态码 %d", status)
			if matches := summaryHTTPStatus.FindStringSubmatch(point.result.Actual); len(matches) > 1 {
				actual = "HTTP 状态码 " + matches[1]
			} else if step.ExpectedJSON != "" {
				expected += "，响应符合配置的 JSON 断言"
			}
		case point.category == FailureTarget && point.result.Diagnostic != nil:
			expected = "匹配唯一可操作的页面目标"
			actual = fmt.Sprintf("实际匹配 %d 项，是否可操作：%s", point.result.Diagnostic.Count, map[bool]string{true: "是", false: "否"}[point.result.Diagnostic.Actionable])
		case point.category == FailureAssertion:
			expected = "页面或业务结果与用例中的断言一致"
		}
	}
	evidence := []string{}
	if point.result.Artifact != "" {
		evidence = append(evidence, "现场截图")
	}
	if len(run.Traces) > 0 {
		evidence = append(evidence, "浏览器轨迹")
	}
	if len(evidence) == 0 {
		evidence = append(evidence, "此处无可用截图或轨迹")
	}
	bits := []string{
		"环境 " + summaryField(run, run.Environment.Name),
		"被测版本 " + summaryField(run, failureOccurrence(run).Version),
		"失败类别 " + category,
		"失败位置 " + location,
		"预期 " + expected,
		"实际 " + actual,
		"证据 " + strings.Join(evidence, "、"),
		"原报告 " + run.ID,
	}
	return strings.Join(bits, "\n")
}

// summaryHTTPStatus 只提取固定公开错误样式中的三位 HTTP 状态码。
var summaryHTTPStatus = regexp.MustCompile(`^预期 HTTP [1-5][0-9]{2}，实际 HTTP ([1-5][0-9]{2})$`)

// summaryField 限制报告元数据的长度和格式，并清除已知的本轮运行输入。
func summaryField(run Run, value string) string {
	for _, input := range run.Start.Parameters {
		if input != "" {
			value = strings.ReplaceAll(value, input, "…")
		}
	}
	value = strings.Join(strings.Fields(value), " ")
	if value == "" || len([]rune(value)) > 120 || strings.ContainsAny(value, "/\\?=&@") ||
		strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "未登记或已隐藏"
	}
	return value
}
