// Package testingroutes 将 AI 测试领域挂载到本机 HTTP API。
package testingroutes

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/httpapi/internal/transport"
	test "git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench"
	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/testingworkbench/handoff"
)

// prefix 是 AI 测试工作台独立的本机接口命名空间。
const prefix = "/api/v1/testing"

// assetYAMLRequestLimit 覆盖 512 KiB 源文件的 JSON 转义、结构化草稿和既有历史字段。
const assetYAMLRequestLimit int64 = 4 << 20

// Register 注册同源项目、用例、运行和开发联动接口。
//
//	testingroutes.Register(mux, testingService)
func Register(mux *http.ServeMux, s *test.Service) {
	if s == nil {
		return
	}
	registerRecording(mux, s)
	mux.HandleFunc("POST "+prefix+"/handoffs", write(func(r *http.Request, c handoff.Command) (handoff.Record, error) {
		return s.Handoff(r.Context(), c)
	}))
	mux.HandleFunc("POST "+prefix+"/definitions", writeJSON(assetYAMLRequestLimit, func(r *http.Request, v test.DefinitionExchange) (test.DefinitionPreview, error) {
		return s.ExchangeDefinitions(r.Context(), v)
	}))
	mux.HandleFunc("POST "+prefix+"/flow-assertions", write(func(r *http.Request, v struct {
		ProjectID string `json:"projectId"` // 当前项目。
		ID        string `json:"id"`        // 已保存流程。
	}) ([]test.FlowAssertion, error) {
		return s.FlowAssertions(r.Context(), v.ProjectID, v.ID)
	}))
	mux.HandleFunc("POST "+prefix+"/elements", writeJSON(assetYAMLRequestLimit, func(r *http.Request, v struct {
		test.ElementSource
		Save     bool `json:"save"`     // 显式保存。
		Activate bool `json:"activate"` // 确认激活。
	}) (test.ElementSource, error) {
		return s.Elements(r.Context(), v.ElementSource, v.Save, v.Activate)
	}))
	registerBrowserRecovery(mux, s)
	registerFailureTriage(mux, s)
	registerRequirementChat(mux, s)
	registerConversationRuns(mux, s)
	mux.HandleFunc("GET "+prefix+"/snapshot", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Snapshot(r.Context())
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("PUT "+prefix+"/projects", write(func(r *http.Request, v test.Project) (test.Project, error) { return s.SaveProject(r.Context(), v) }))
	mux.HandleFunc("POST "+prefix+"/projects/{id}/environments/{environment}/check", write(func(r *http.Request, _ struct{}) (test.StepResult, error) {
		return s.CheckEnvironment(r.Context(), r.PathValue("id"), r.PathValue("environment"))
	}))
	mux.HandleFunc("GET "+prefix+"/credential-refs", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.CredentialRefs(r.URL.Query().Get("address"))
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("GET "+prefix+"/scripts", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Scripts()
		respond(w, http.StatusOK, v, err)
	})
	readYAML := func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		v, err := s.ReadAssetYAML(r.Context(), r.PathValue("project"), r.PathValue("id"))
		respond(w, http.StatusOK, v, err)
	}
	mux.HandleFunc("GET "+prefix+"/projects/{project}/assets/{id}/yaml", readYAML)
	mux.HandleFunc("GET "+prefix+"/projects/{project}/assets/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		value, err := s.ProjectAsset(r.Context(), r.PathValue("project"), r.PathValue("id"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("GET "+prefix+"/projects/{project}/cases/{id}/yaml", readYAML)
	previewYAML := writeJSON(assetYAMLRequestLimit, func(_ *http.Request, v test.AssetYAMLForm) (test.AssetYAMLPreview, error) {
		return test.PreviewAssetYAML(v)
	})
	mux.HandleFunc("POST "+prefix+"/asset-yaml/preview", previewYAML)
	mux.HandleFunc("POST "+prefix+"/case-yaml/preview", previewYAML)
	mux.HandleFunc("PUT "+prefix+"/assets", writeJSON(assetYAMLRequestLimit, func(r *http.Request, v assetInput) (test.Asset, error) {
		if v.YAML != nil {
			return s.SaveAssetYAML(r.Context(), v.Asset, v.Activate, v.Publish, *v.YAML)
		}
		if v.Activate {
			if v.Publish {
				return test.Asset{}, test.ErrInput
			}
			return s.SaveCurrentAsset(r.Context(), v.Asset.ProjectID, v.Asset)
		}
		return s.SaveAsset(r.Context(), v.Asset.ProjectID, v.Asset, v.Publish)
	}))
	mux.HandleFunc("POST "+prefix+"/drafts", write(func(r *http.Request, v draftInput) (test.Asset, error) {
		request := test.DraftRequest{
			ProjectID: v.ProjectID, Goal: v.Goal, Module: v.Module, ConnectionID: v.ConnectionID,
			RequestID: v.RequestID, Resume: v.Resume, DraftReferences: v.DraftReferences,
		}
		switch v.Kind {
		case test.Case:
			return s.GenerateCaseDraft(r.Context(), test.CaseDraftRequest{DraftRequest: request, CaseAnswers: v.CaseAnswers})
		case test.Flow:
			if len(v.CaseAnswers) > 0 {
				return test.Asset{}, &test.DraftInputError{Field: test.DraftInputCaseAnswers, Message: "编排补齐使用测试目标描述待补环节"}
			}
			return s.GenerateFlowDraft(r.Context(), request)
		default:
			return test.Asset{}, &test.DraftInputError{Field: test.DraftInputKind, Message: "请选择测试用例或测试编排"}
		}
	}))
	mux.HandleFunc("GET "+prefix+"/projects/{project}/drafts/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		v, err := s.DraftProgress(r.PathValue("project"), r.PathValue("id"))
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("POST "+prefix+"/flows/inspection", write(func(r *http.Request, v flowInspectionInput) (test.FlowInspection, error) {
		return s.InspectFlow(r.Context(), v.ProjectID, v.Members)
	}))
	mux.HandleFunc("POST "+prefix+"/runs", writeStatus(http.StatusAccepted, func(r *http.Request, v runInput) (test.Run, error) { return s.StartRun(r.Context(), v.Start, v.TaskID) }))
	mux.HandleFunc("GET "+prefix+"/runs/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		v, err := s.Run(r.Context(), r.PathValue("id"))
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("GET "+prefix+"/runs/{id}/live", func(w http.ResponseWriter, r *http.Request) {
		if !transport.RequireToolOrigin(w, r) {
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			transport.WriteError(w, http.StatusForbidden, "仅本机工作台可读取即时画面")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		after, _ := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
		v, err := s.Live(r.Context(), r.PathValue("id"), after)
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("GET "+prefix+"/runs/{id}/live/frames", streamBrowserFrames(s))
	mux.HandleFunc("POST "+prefix+"/runs/{id}/manual", write(func(r *http.Request, v manualInput) (struct{}, error) {
		return struct{}{}, s.SubmitManual(r.PathValue("id"), v.ID, v.Value)
	}))
	mux.HandleFunc("POST "+prefix+"/runs/{id}/cancel", writeStatus(http.StatusAccepted, func(r *http.Request, _ struct{}) (struct{}, error) {
		return struct{}{}, s.Cancel(r.Context(), r.PathValue("id"))
	}))
	mux.HandleFunc("POST "+prefix+"/runs/{id}/retry", writeStatus(http.StatusAccepted, func(r *http.Request, _ struct{}) (test.Run, error) { return s.Retry(r.Context(), r.PathValue("id")) }))
	mux.HandleFunc("POST "+prefix+"/runs/{id}/retry-member", writeStatus(http.StatusAccepted, func(r *http.Request, v retryMemberInput) (test.Run, error) {
		if v.Batch == nil {
			return test.Run{}, test.ErrInput
		}
		return s.RetryMember(r.Context(), r.PathValue("id"), *v.Batch)
	}))

	mux.HandleFunc("GET "+prefix+"/runs/{id}/artifacts/{name}", func(w http.ResponseWriter, r *http.Request) {
		data, err := s.Artifact(r.Context(), r.PathValue("id"), r.PathValue("name"))
		if err != nil {
			respond(w, http.StatusOK, nil, err)
			return
		}
		if name := r.PathValue("name"); strings.HasSuffix(name, ".download") {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", "attachment")
		} else if strings.HasSuffix(name, ".zip") {
			w.Header().Set("Content-Type", "application/zip")
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		} else {
			w.Header().Set("Content-Type", "image/png")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Cache-Control", "private, no-store")
		if _, err = w.Write(data); err != nil {
			log.Printf("AI 测试截图响应中断: %v", err)
		}
	})
	mux.HandleFunc("PUT "+prefix+"/runs/{id}/baseline", write(func(r *http.Request, v baselineInput) (test.Baseline, error) {
		return s.SetBaseline(r.Context(), r.PathValue("id"), v.Batch, v.Index, v.Tolerance)
	}))

	mux.HandleFunc("PUT "+prefix+"/rules", write(func(r *http.Request, v test.Rule) (test.Rule, error) { return s.SaveRule(r.Context(), v) }))
	mux.HandleFunc("POST "+prefix+"/rules/{id}/trigger", writeStatus(http.StatusAccepted, func(r *http.Request, v triggerInput) (test.Run, error) {
		return s.TriggerRule(r.Context(), r.PathValue("id"), v.Source, v.Version, v.Changes)
	}))
	mux.HandleFunc("POST "+prefix+"/rules/{id}/selection", write(func(r *http.Request, v ruleSelectionInput) (test.RunSelection, error) {
		return s.PreviewRuleSelection(r.Context(), r.PathValue("id"), v.Changes)
	}))
	mux.HandleFunc("GET "+prefix+"/settings", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.AutoCollect(r.Context())
		respond(w, http.StatusOK, settingsInput{AutoCollect: &v}, err)
	})
	mux.HandleFunc("PUT "+prefix+"/settings", write(func(r *http.Request, v settingsInput) (settingsInput, error) {
		if v.AutoCollect == nil {
			return v, test.ErrInput
		}
		return v, s.SetAutoCollect(r.Context(), *v.AutoCollect)
	}))
	mux.HandleFunc("PUT "+prefix+"/tasks", write(func(r *http.Request, v test.DevelopmentTask) (test.DevelopmentTask, error) {
		return s.SaveTask(r.Context(), v)
	}))
	mux.HandleFunc("GET "+prefix+"/tasks/{id}/acceptance", func(w http.ResponseWriter, r *http.Request) {
		value, err := s.PreviewTaskAcceptance(r.Context(), r.PathValue("id"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+prefix+"/tasks/{id}/materials", func(w http.ResponseWriter, r *http.Request) {
		var body materialInput
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &body, 15<<20) {
			return
		}
		value, err := s.ImportMaterials(r.Context(), r.PathValue("id"), body.Connection, body.Files)
		respond(w, http.StatusAccepted, value, err)
	})
	mux.HandleFunc("POST "+prefix+"/tasks/{id}/materials/directories", write(func(r *http.Request, v test.MaterialDirectorySelection) (test.MaterialDirectory, error) {
		return s.BrowseMaterialDirectory(r.Context(), r.PathValue("id"), v)
	}))
	mux.HandleFunc("POST "+prefix+"/tasks/{id}/materials/import-directory", writeStatus(http.StatusAccepted, func(r *http.Request, v materialDirectoryInput) (test.DevelopmentTask, error) {
		return s.ImportMaterialDirectory(r.Context(), r.PathValue("id"), v.MaterialDirectorySelection, v.Connection)
	}))
	mux.HandleFunc("POST "+prefix+"/tasks/{id}/materials/{material}/retry", write(func(r *http.Request, v materialRetryInput) (test.DevelopmentTask, error) {
		return s.RetryMaterial(r.Context(), r.PathValue("id"), r.PathValue("material"), v.Connection)
	}))
	mux.HandleFunc("GET "+prefix+"/tasks/{id}/materials/{material}", func(w http.ResponseWriter, r *http.Request) {
		data, media, err := s.MaterialContent(r.Context(), r.PathValue("id"), r.PathValue("material"))
		if err != nil {
			respond(w, http.StatusOK, nil, err)
			return
		}
		w.Header().Set("Content-Type", media)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Cache-Control", "private, no-store")
		_, _ = w.Write(data)
	})

	mux.HandleFunc("GET "+prefix+"/links/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Link(r.Context(), test.SourceKind(r.PathValue("kind")), r.PathValue("id"))
		respond(w, http.StatusOK, v, err)
	})
	mux.HandleFunc("GET "+prefix+"/conversation/{kind}/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Conversation(r.Context(), test.SourceKind(r.PathValue("kind")), r.PathValue("id"))
		respond(w, http.StatusOK, v, err)
	})

	mux.HandleFunc("PUT "+prefix+"/links", write(func(r *http.Request, v test.Link) (test.Link, error) { return s.SaveLink(r.Context(), v) }))
	mux.HandleFunc("POST "+prefix+"/tasks/{id}/requirements", write(func(r *http.Request, v requirementInput) (test.DevelopmentTask, error) {
		return s.AddRequirement(r.Context(), r.PathValue("id"), v.Kind, v.SessionID, v.Source, v.Expected)
	}))
	mux.HandleFunc("PUT "+prefix+"/tasks/{id}/requirements/{requirement}", write(func(r *http.Request, v confirmInput) (test.DevelopmentTask, error) {
		return s.ConfirmRequirement(r.Context(), r.PathValue("id"), r.PathValue("requirement"), v.Expected)
	}))
	mux.HandleFunc("PUT "+prefix+"/tasks/{id}/requirements/{requirement}/verification", write(func(r *http.Request, v test.RuleVerification) (test.DevelopmentTask, error) {
		return s.BindVerification(r.Context(), r.PathValue("id"), r.PathValue("requirement"), v)
	}))
	mux.HandleFunc("GET "+prefix+"/tasks/{id}/coverage/{attempt}", func(w http.ResponseWriter, r *http.Request) {
		value, err := s.CoverageAttemptDetail(r.Context(), r.PathValue("id"), r.PathValue("attempt"))
		respond(w, http.StatusOK, value, err)
	})
	mux.HandleFunc("POST "+prefix+"/tasks/{id}/requirements/{requirement}/retry", write(func(r *http.Request, _ struct{}) (test.DevelopmentTask, error) {
		return s.RetryCoverage(r.Context(), r.PathValue("id"), r.PathValue("requirement"))
	}))

}

// assetInput 表示当前草稿和是否冻结新版本。
type assetInput struct {
	Asset    test.Asset          `json:"asset"`          // 当前编辑态及并发版本。
	Publish  bool                `json:"publish"`        // 旧客户端登记历史版本。
	Activate bool                `json:"activate"`       // 保存为下次运行使用的当前定义。
	YAML     *test.AssetYAMLEdit `json:"yaml,omitempty"` // 源文修订及步骤或环节的位置，可由旧客户端省略。
}

// draftInput 表示用户提交的 AI 起草需求。
type draftInput struct {
	ProjectID            string                 `json:"projectId"`             // 测试项目归属。
	Kind                 test.AssetKind         `json:"kind"`                  // 用例或编排。
	Goal                 string                 `json:"goal"`                  // 用户提供的验收目标，用例补填时可为空。
	Module               string                 `json:"module"`                // 可选模块。
	ConnectionID         string                 `json:"connectionId"`          // 本机已登记连接，空使用默认连接。
	RequestID            string                 `json:"requestId,omitempty"`   // 可选，本轮进度查询标识。
	Resume               *test.DraftRevision    `json:"resume,omitempty"`      // 需继续补齐的草稿身份和修订，省略时新建。
	CaseAnswers          []test.CaseDraftAnswer `json:"caseAnswers,omitempty"` // 单条用例的缺项补填内容。
	test.DraftReferences                        // QA 页面、旧客户端关联确认及本轮源码开关。
}

// flowInspectionInput 定位同项目固定用例及其当前顺序。
type flowInspectionInput struct {
	ProjectID string        `json:"projectId"` // 已登记的测试项目。
	Members   []test.Member `json:"members"`   // 当前编辑器草稿的引用与绑定。
}

// manualInput 是工作台用户现场填写的短文本，不进入持久化报告。
type manualInput struct {
	ID    string `json:"id"`    // 当前等待步骤的身份。
	Value string `json:"value"` // 现场输入，仅用于向浏览器提交一次。
}

// runInput 表示运行选择及可选开发任务归属。
type runInput struct {
	Start  test.Start `json:"start"`  // 资产、环境和本轮输入。
	TaskID string     `json:"taskId"` // 关联任务，普通测试为空。
}

// retryMemberInput 选择原套件报告中一项独立成员的初始环节。
type retryMemberInput struct {
	Batch *int `json:"batch"` // 从零开始，nil 表示没有选项。
}

// baselineInput 选定报告中成功截图的步骤和允许差异。
type baselineInput struct {
	Batch     int     `json:"batch"`     // 环节序号，从零开始。
	Index     int     `json:"index"`     // 步骤序号，从零开始。
	Tolerance float64 `json:"tolerance"` // 允许的差异像素百分比。
}

// triggerInput 表示本机 CI 或部署适配器的确定性输入。
type triggerInput struct {
	Source  test.Trigger `json:"source"`  // 已配置的外部触发来源。
	Version string       `json:"version"` // 实际部署版本，必填。
	Changes []string     `json:"changes"` // 可选模块或共享依赖。
}

// ruleSelectionInput 只查询已保存规则的候选范围，不发起执行。
type ruleSelectionInput struct {
	Changes []string `json:"changes"` // 用户明确提交的模块名称或变更文件列表。
}

// settingsInput 保存全局收集偏好，nil 表示请求漏填。
type settingsInput struct {
	AutoCollect *bool `json:"autoCollect"` // 全局是否收集。
}

// requirementInput 表示原窗口中的人工补录。
type requirementInput struct {
	Kind      test.SourceKind `json:"kind"`      // 会话类型。
	SessionID string          `json:"sessionId"` // 已关联会话。
	Source    string          `json:"source"`    // 用户选中的原文。
	Expected  string          `json:"expected"`  // 已确认预期或空。
}

// confirmInput 把用户确认的验收预期写回原来源。
type confirmInput struct {
	Expected string `json:"expected"` // 已确认的明确预期。
}

// write 用 200 成功结果注册安全 JSON 写入处理。
func write[I, O any](fn func(*http.Request, I) (O, error)) http.HandlerFunc {
	return writeStatus(http.StatusOK, fn)
}

// writeJSON 限制带有 YAML 文本的 JSON 请求大小，继续共用同源校验。
func writeJSON[I, O any](limit int64, fn func(*http.Request, I) (O, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body I
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSONLimit(w, r, &body, limit) {
			return
		}
		v, err := fn(r, body)
		respond(w, http.StatusOK, v, err)
	}
}

// writeStatus 统一写入请求的同源、编码和大小校验。
func writeStatus[I, O any](status int, fn func(*http.Request, I) (O, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body I
		if !transport.RequireToolOrigin(w, r) || !transport.ReadJSON(w, r, &body) {
			return
		}
		v, err := fn(r, body)
		respond(w, status, v, err)
	}
}

// respond 映射领域错误为 HTTP，内部存储错误不向界面泄露路径。
func respond(w http.ResponseWriter, status int, value any, err error) {
	var draftInputError *test.DraftInputError
	switch {
	case err == nil:
		if asset, ok := value.(test.Asset); ok {
			// 用例原文只经专用编辑接口返回，普通资产响应保留兼容结构。
			asset.YAMLSource = ""
			value = asset
		}
		transport.WriteJSON(w, status, value)
	case errors.Is(err, test.ErrMissing):
		transport.WriteError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, test.ErrConflict):
		transport.WriteError(w, http.StatusConflict, err.Error())
	case errors.As(err, &draftInputError):
		transport.WriteJSON(w, http.StatusBadRequest, struct {
			Message string               `json:"message"` // 调用方可展示的校验说明。
			Field   test.DraftInputField `json:"field"`   // 稳定的请求字段或嵌套路径。
		}{Message: draftInputError.Message, Field: draftInputError.Field})
	case errors.Is(err, test.ErrInput), errors.Is(err, ai.ErrRestrictedTools):
		transport.WriteError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ai.ErrUnavailable):
		transport.WriteError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, ai.ErrUpstream):
		transport.WriteError(w, http.StatusBadGateway, err.Error())
	default:
		log.Printf("AI 测试工作台操作失败: %v", err)
		transport.WriteError(w, http.StatusInternalServerError, "本机测试操作未完成，请检查浏览器运行时、AI 连接或本机日志")
	}
}

// materialInput 只接收经过浏览器文件选择器明确提交的资料。
type materialInput struct {
	Connection string                `json:"connection"` // 可选分析连接。
	Files      []test.MaterialUpload `json:"files"`      // 有界的文件内容及失败索引。
}

// materialDirectoryInput 确认登记的子目录，并可指定分析连接。
type materialDirectoryInput struct {
	test.MaterialDirectorySelection        // 目录选择和公共登记修订。
	Connection                      string `json:"connection"` // 空值沿用服务默认连接。
}

// materialRetryInput 更换无法处理该资料的模型连接。
type materialRetryInput struct {
	Connection string `json:"connection"` // 空值沿用服务默认连接。
}
