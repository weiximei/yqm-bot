// Package mcptools 将系统 AI 测试工具适配到本机工作台。只在启动时调用 mcptools.Package(service)，
// 经 builtin.Register 注册。请求取消沿用网关上下文，长作业由测试服务接管，随服务关闭。
package mcptools

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/builtin"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/skills"
	wb "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"io/fs"
	"net/http"
	"strings"
)

// resources 随二进制只读交付，部署时不依赖源码目录。
//
//go:embed manifest.json skill
var resources embed.FS

// action 是稳定的工具原名，不接受模型动态增加动作。
type action string

const (
	// ProjectList 列出当前会话可见项目。
	ProjectList action = "testing_project_list"
	// ProjectGet 读取项目、当前关联任务与可选范围。
	ProjectGet action = "testing_project_get"
	// EnvironmentList 查询项目内环境及登记部署。
	EnvironmentList action = "testing_environment_list"
	// EnvironmentCheck 访问已登记环境并检查可用性。
	EnvironmentCheck action = "testing_environment_check"
	// Search 按名称查找用例、编排和套件，每页最多 20 条。
	Search action = "testing_case_search"
	// AssetGet 读取草稿修订、参数、指纹和步骤摘要。
	AssetGet action = "testing_asset_get"
	// Validate 核对已保存的编排草稿与缺口。
	Validate action = "testing_flow_validate"
	// CaseGenerate 使用模型起草用例，返回作业号。
	CaseGenerate action = "testing_case_generate"
	// FlowGenerate 使用模型起草编排，返回作业号。
	FlowGenerate action = "testing_flow_generate"
	// Update 按修订和文件指纹保存完整 V1 或 V2 YAML 草稿。
	Update action = "testing_asset_update_draft"
	// JobGet 查询生成进度和结果引用。
	JobGet action = "testing_job_get"
	// Preview 在原消息下发起用户确认，不启动执行。
	Preview action = "testing_run_preview"
	// Status 读取运行真实状态。
	Status action = "testing_run_status"
	// Report 获取脱敏步骤和报告引用。
	Report action = "testing_report_get"
	// Analyze 分析公开失败坐标和建议。
	Analyze action = "testing_report_analyze"
	// Cancel 申请停止已有运行，等待收尾。
	Cancel action = "testing_run_cancel"
	// Retry 按原快照或当前定义申请复测，需用户确认。
	Retry action = "testing_run_retry"
)

// spec 限定每种动作可提交的字段，问号表示可选项。
type spec struct {
	key    action // 稳定工具名。
	title  string // 使用说明。
	fields string // 输入字段清单。
	read   bool   // 是否允许核定只读。
}

// operations 仅发布存在处理器的功能，模型没有确认运行工具。
var operations = []spec{
	{ProjectList, "列出当前会话可见项目", "", true},
	{ProjectGet, "读取项目、当前关联任务与可选范围", "?projectId", true},
	{EnvironmentList, "查询项目内环境及登记部署", "projectId", true},
	{EnvironmentCheck, "访问已登记环境并检查可用性", "projectId environmentId", false},
	{Search, "按名称查找用例、编排和套件，每页最多 20 条", "projectId ?query ?offset", true},
	{AssetGet, "读取草稿修订、参数、指纹和步骤摘要", "projectId assetId ?revision", true},
	{Validate, "核对已保存的编排草稿与缺口", "projectId assetId ?revision", true},
	{CaseGenerate, "使用模型起草用例，返回作业号", "projectId goal", false},
	{FlowGenerate, "使用模型起草编排，返回作业号", "projectId goal", false},
	{Update, "按修订和文件指纹保存完整 V1 或 V2 YAML 草稿", "projectId assetId revision fingerprint yaml", false},
	{JobGet, "查询生成进度和结果引用", "projectId jobId", true},
	{Preview, "在原消息下发起用户确认，不启动执行", "projectId environmentId target ?viewport ?index", true},
	{Status, "读取运行真实状态", "projectId runId", true},
	{Report, "获取脱敏步骤和报告引用", "projectId runId", true},
	{Analyze, "分析公开失败坐标和建议", "projectId runId", true},
	{Cancel, "申请停止已有运行，等待收尾", "projectId runId", false},
	{Retry, "按原快照或当前定义申请复测，需用户确认", "projectId runId mode ?index", true},
}

// Package 生成独立的清单与闭包，嵌入文件缺失时返回错误供启动入口隔离。
func Package(service *wb.Service) (builtin.Package, error) {
	var p builtin.Package
	data, err := resources.ReadFile("manifest.json")
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(data, &p); err != nil {
		return p, err
	}
	err = fs.WalkDir(resources, "skill", func(path string, d fs.DirEntry, e error) error {
		if e != nil || d.IsDir() {
			return e
		}
		content, e := resources.ReadFile(path)
		if e != nil {
			return e
		}
		p.Files = append(p.Files, skills.File{Path: strings.TrimPrefix(path, "skill/"), Data: content})
		return nil
	})
	if err != nil {
		return p, err
	}
	p.Tools = map[string]builtin.Tool{}
	for _, op := range operations {
		p.Tools[string(op.key)] = builtin.Tool{ReadOnly: op.read, Declaration: &mcp.Tool{Name: string(op.key), Description: op.title, InputSchema: schema(op.fields), OutputSchema: op.key.outputSchema()}, Handle: func(ctx context.Context, scope builtin.Scope, raw json.RawMessage) (any, error) {
			var in input
			if json.Unmarshal(raw, &in) != nil {
				return nil, wb.ErrInput
			}
			result, e := op.key.call(ctx, service, scope, in)
			if e != nil {
				return nil, publicFailure(e)
			}
			return object{"data": result}, nil
		}}
	}
	return p, nil
}

// object 表示 JSON Schema 或脱敏工具投影，不直接序列化领域实体。
type object map[string]any

// schema 默认拒绝未知字段，尤其是伪造审批、身份和任意站点。
func schema(fields string) object {
	props := object{}
	required := []string{}
	for _, field := range strings.Fields(fields) {
		k := strings.TrimPrefix(field, "?")
		if k == field {
			required = append(required, k)
		}
		var v object
		switch k {
		case "target":
			v = schema("kind id ?ruleIds ?version ?draftRevision")
		case "ruleIds":
			v = object{"type": "array", "maxItems": 200, "items": object{"type": "string", "minLength": 1, "maxLength": 128}}
		case "kind":
			v = object{"type": "string", "enum": []wb.AssetKind{wb.TaskTarget, wb.Case, wb.Flow, wb.Suite}}
		case "viewport":
			v = object{"type": "string", "enum": []wb.Viewport{wb.Desktop, wb.Mobile}}
		case "mode":
			v = object{"type": "string", "enum": []retryMode{original, current}}
		case "index":
			v = object{"type": "integer", "minimum": 0, "maximum": 7}
		case "revision", "draftRevision", "version":
			v = object{"type": "integer", "minimum": 1}
		case "offset":
			v = object{"type": "integer", "minimum": 0, "maximum": 100000}
		default:
			limit := 256
			if k == "goal" {
				limit = 8000
			} else if k == "yaml" {
				limit = 512 << 10
			}
			v = object{"type": "string", "minLength": 1, "maxLength": limit}
		}
		props[k] = v
	}
	return object{"type": "object", "properties": props, "required": required, "additionalProperties": false}
}

// publicFailure 按领域错误给出下一步，避免模型读到路径、原始输入和底层报错。
func publicFailure(err error) error {
	switch {
	case errors.Is(err, wb.ErrInput):
		return &builtin.Failure{Code: http.StatusBadRequest, Next: "核对字段、目标类型和必填参数"}
	case errors.Is(err, wb.ErrMissing):
		return &builtin.Failure{Code: http.StatusNotFound, Next: "请在原会话核对项目、任务和资源归属"}
	case errors.Is(err, wb.ErrConflict):
		return &builtin.Failure{Code: http.StatusConflict, Retryable: true, Next: "请先重新查询修订和队列状态，核对后再申请"}
	default:
		return &builtin.Failure{Code: http.StatusInternalServerError, Next: "在测试工作台核对作业或运行记录，避免重复提交"}
	}
}

// outputSchema 限定各类响应的结构，拒绝返回裸领域对象和错误字符串。
func (k action) outputSchema() object {
	data := object{"type": "object"}
	var keys []string
	switch k {
	case ProjectList:
		keys = []string{"projects"}
	case ProjectGet:
		data["anyOf"] = []object{{"required": []string{"projects"}}, {"required": []string{"id", "name", "revision"}}}
	case Search, EnvironmentList:
		data = object{"type": "array", "items": object{"type": "object", "required": []string{"id", "name"}}}
	case EnvironmentCheck:
		keys = []string{"status"}
	case AssetGet:
		keys = []string{"id", "kind", "revision"}
	case Validate:
		keys = []string{"members", "inputs"}
	case Update:
		keys = []string{"before", "draft", "activated"}
	case CaseGenerate, FlowGenerate:
		keys = []string{"jobId"}
	case JobGet:
		keys = []string{"id", "status", "stages"}
	case Preview, Retry:
		keys = []string{"proposalId"}
	case Status, Report, Analyze, Cancel:
		keys = []string{"runId", "status", "completed"}
	}
	if len(keys) > 0 {
		data["required"] = keys
	}
	return object{"type": "object", "required": []string{"data"}, "properties": object{"data": data}, "additionalProperties": false}
}
