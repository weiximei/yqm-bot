// Package testingworkbench 管理自研应用的测试项目、版本化资产、开发任务和可追溯运行。
package testingworkbench

import (
	"time"

	"git.yqmshop.cn/yqm-ai/yqm-bot/bot-ai/server/internal/ai"
)

// AssetKind 区分三类可运行的测试资产。
type AssetKind string

const (
	// Case 是由浏览器步骤构成的用例。
	Case AssetKind = "case"
	// Flow 是按顺序共享浏览器及输出的用例集合。
	Flow AssetKind = "flow"
	// Suite 是独立执行各成员的回归套件。
	Suite AssetKind = "suite"
	// Playwright 是由本机清单登记的测试脚本资产。
	Playwright AssetKind = "playwright"
)

// Action 是执行器公开支持的操作，不接收代码或任意脚本。
type Action string

const (
	// Open 在选定环境中打开相对路径。
	Open Action = "open"
	// Click 点击唯一且可操作的元素。
	Click Action = "click"
	// Fill 输入显式的测试值。
	Fill Action = "fill"
	// SelectOption 按值或显示文字选择原生下拉框中的选项。
	SelectOption Action = "select_option"
	// ManualInput 暂停浏览器，等用户从工作台填入验证码等一次性内容。
	ManualInput Action = "manual_input"
	// Read 提取文本并保存为本轮输出。
	Read Action = "read"
	// Reload 刷新当前页面。
	Reload Action = "reload"
	// Visible 检查唯一元素可见。
	Visible Action = "visible"
	// Actionable 检查元素能否被点击但不提交点击。
	Actionable Action = "actionable"
	// TextEquals 检查元素的标准化文本。
	TextEquals Action = "text_equals"
	// Screenshot 保存当前视口或指定区域的 PNG。
	Screenshot Action = "screenshot"
	// HTTPStatus 通过同源只读接口核对 HTTP 状态码。
	HTTPStatus Action = "http_status"
	// URLEquals 等待当前页面到达预期同源 URL，不触发导航。
	URLEquals Action = "url_equals"
	// Press 在指定控件或当前标签页按键或组合键。
	Press Action = "press"
	// Hover 将鼠标悬停于唯一目标。
	Hover Action = "hover"
	// DoubleClick 双击唯一目标。
	DoubleClick Action = "double_click"
	// RightClick 右击唯一目标。
	RightClick Action = "right_click"
	// Drag 将源目标拖到同一文档内的目标。
	Drag Action = "drag"
	// Scroll 将目标滚动到视口，或按像素滚动当前范围。
	Scroll Action = "scroll"
	// Check 将单选框或复选框置为选中。
	Check Action = "check"
	// Uncheck 将复选框置为未选中。
	Uncheck Action = "uncheck"
	// Upload 将项目夹具文件填入文件输入框。
	Upload Action = "upload"
	// Download 点击触发器并保存本轮下载证据。
	Download Action = "download"
	// Hidden 等待目标隐藏或从页面消失。
	Hidden Action = "hidden"
	// ValueEquals 检查表单当前值。
	ValueEquals Action = "value_equals"
	// AttributeEquals 检查元素指定属性的值。
	AttributeEquals Action = "attribute_equals"
	// CountEquals 检查匹配元素的数量。
	CountEquals Action = "count_equals"
	// Checked 检查控件已选中。
	Checked Action = "checked"
	// Unchecked 检查控件未选中。
	Unchecked Action = "unchecked"
	// Disabled 检查控件已禁用。
	Disabled Action = "disabled"
	// HTTPRequest 发送同源 HTTP 请求并核对状态和可选 JSON。
	HTTPRequest Action = "http_request"
	// If 依据本轮参数或输出选择一个分支执行。
	If Action = "if"
	// Repeat 顺序执行有固定次数上限的步骤块。
	Repeat Action = "repeat"
)

// RequestMethod 是结构化同源请求可用的方法。省略时沿用 GET。
type RequestMethod string

const (
	// MethodGet 读取测试资源。
	MethodGet RequestMethod = "GET"
	// MethodHead 读取测试资源的头部。
	MethodHead RequestMethod = "HEAD"
	// MethodPost 创建测试资源或触发业务操作。
	MethodPost RequestMethod = "POST"
	// MethodPut 替换测试资源。
	MethodPut RequestMethod = "PUT"
	// MethodPatch 更新测试资源的部分字段。
	MethodPatch RequestMethod = "PATCH"
	// MethodDelete 删除测试资源。
	MethodDelete RequestMethod = "DELETE"
)

// StepCondition 比较两个完整字符串，可以引用运行输入及已有输出。
type StepCondition struct {
	Left  string `json:"left" yaml:"left"`   // 左侧字符串，可以引用参数，空字符串有效。
	Right string `json:"right" yaml:"right"` // 右侧字符串，可以引用参数，空字符串有效。
}

// OptionMatch 定义原生下拉选项的精确匹配方式，缺省时按值匹配。
type OptionMatch string

const (
	// OptionMatchValue 精确匹配 option.value，可匹配空字符串。
	OptionMatchValue OptionMatch = "value"
	// OptionMatchLabel 精确匹配 option.label，即选项显示文字。
	OptionMatchLabel OptionMatch = "label"
)

// LocatorKind 是执行器注册的定位策略。
type LocatorKind string

const (
	// TestID 通过 data-testid 匹配区域和目标，默认策略。
	TestID LocatorKind = "test_id"
	// Placeholder 通过输入框完整的占位文本匹配目标。父区域仍用 data-testid。
	Placeholder LocatorKind = "placeholder"
	// Text 通过控件的完整可见文字查找按钮或断言目标。
	Text LocatorKind = "text"
	// RoleName 使用可访问角色与完整名称查询控件或区域。
	RoleName LocatorKind = "role"
	// Label 使用表单控件关联的完整标签。
	Label LocatorKind = "label"
	// CSS 使用 CSS 选择器在当前同源范围内匹配。
	CSS LocatorKind = "css"
	// XPath 使用 XPath 在当前同源范围内匹配。
	XPath LocatorKind = "xpath"
)

// Phase 表示步骤在本轮业务生命周期中的阶段。
type Phase string

const (
	// Prepare 通过业务路径准备本轮数据。
	Prepare Phase = "prepare"
	// Verify 执行业务与视觉验证，默认阶段。
	Verify Phase = "verify"
	// Cleanup 在前置失败后仍执行已声明的收尾步骤。
	Cleanup Phase = "cleanup"
)

// Outcome 记录运行终态或步骤状态。
type Outcome string

const (
	// Queued 已持久化请求但等待执行。
	Queued Outcome = "queued"
	// Running 已开始真实浏览器执行。
	Running Outcome = "running"
	// Stopping 已登记取消，等待资源回收。
	Stopping Outcome = "stopping"
	// Passed 所有适用检查通过。
	Passed Outcome = "passed"
	// Failed 操作或断言失败。
	Failed Outcome = "failed"
	// Blocked 前置条件或执行器缺失。
	Blocked Outcome = "blocked"
	// Canceled 已回收用户取消的运行。
	Canceled Outcome = "canceled"
	// Interrupted 服务退出前未能结算。
	Interrupted Outcome = "interrupted"
)

// Viewport 是支持的标准浏览器视口。
type Viewport string

const (
	// Desktop 是 1440 × 900 桌面视口。
	Desktop Viewport = "desktop"
	// Mobile 是 390 × 844 手机视口。
	Mobile Viewport = "mobile"
)

// Trigger 是运行受理来源。
type Trigger string

const (
	// Manual 表示工作台显式发起，默认值。
	Manual Trigger = "manual"
	// Deployment 表示部署完成推送。
	Deployment Trigger = "deployment"
	// CI 表示本机 CI 调用。
	CI Trigger = "ci"
	// Schedule 表示本机定时任务。
	Schedule Trigger = "schedule"
	// LocatorRetest 表示定位修订保存后的一次草稿复测。
	LocatorRetest Trigger = "locator_retest"
)

// SourceKind 是开发侧受支持的会话来源。
type SourceKind string

const (
	// Bot 表示一个 Bot 对话窗口。
	Bot SourceKind = "bot"
	// Agent 表示一个 Agent 聊天。
	Agent SourceKind = "agent"
	// Terminal 表示原生终端，只有显式补录可以采集非结构化 PTY。
	Terminal SourceKind = "terminal"
	// MaterialSource 是用户明确添加的需求或原型文件。
	MaterialSource SourceKind = "material"
	// RequirementChatSource 表示需求分析会话中已确认的共享规则。
	RequirementChatSource SourceKind = "requirement_chat"
)

// Environment 保存项目方提供的独立测试环境，不写入明文账号密码。
type Environment struct {
	ID            string       `json:"id"`                      // 稳定环境 ID。
	Name          string       `json:"name"`                    // 显示名称。
	URL           string       `json:"url"`                     // HTTP(S) 测试入口，不含凭据。
	Version       string       `json:"version"`                 // 部署版本。
	VersionPath   string       `json:"versionPath,omitempty"`   // 同源部署版本端点，空则读取入口的部署版本响应头。
	Account       string       `json:"account"`                 // 业务测试账号引用说明，非秘密。
	CredentialRef string       `json:"credentialRef,omitempty"` // 本机凭据别名，空表示匿名访问。
	Conditions    string       `json:"conditions"`              // 业务前置条件。
	Login         BrowserLogin `json:"login,omitempty"`         // 外部 Web 项目的登录方式，空值沿用匿名。
	Viewport      Viewport     `json:"viewport,omitempty"`      // 外部 Web 项目的默认视口。
}

// Project 是同一可维护应用的配置。
type Project struct {
	ID           string        `json:"id"`                    // 稳定项目 ID。
	Revision     int           `json:"revision"`              // 乐观更新版本，创建时为零。
	Name         string        `json:"name"`                  // 项目名称。
	Description  string        `json:"description"`           // 项目来源及说明。
	Directory    string        `json:"directory,omitempty"`   // Go 分配的持久产物目录名，旧项目可空。
	WorkspaceID  *string       `json:"workspaceId,omitempty"` // 公共登记 ID。旧请求省略时保留，提交空字符串时解除关联。
	Environments []Environment `json:"environments"`          // 可选测试环境。
	Kind         ProjectKind   `json:"kind,omitempty"`        // 空值兼容已有自研 Web 项目。
}

// Step 保存一个受限操作及可选断言。未登记策略的旧目标和父区域继续使用 data-testid。
type Step struct {
	ID                   string           `json:"id,omitempty" yaml:"id,omitempty"`                                     // V2 同用例唯一的步骤身份。
	Element              string           `json:"element,omitempty" yaml:"-"`                                           // 仅冻结计划记录原共享引用。
	Alternatives         []ElementLocator `json:"alternatives,omitempty" yaml:"-"`                                      // 同一范围内已校验的交互备选。
	Name                 string           `json:"name" yaml:"name"`                                                     // 步骤名。
	Phase                Phase            `json:"phase" yaml:"phase,omitempty"`                                         // 准备、验证或收尾，块内可省略并继承父阶段。
	Action               Action           `json:"action" yaml:"action"`                                                 // 浏览器操作。
	Target               string           `json:"target" yaml:"target,omitempty"`                                       // 目标在选定策略下的唯一定位值。
	Scope                string           `json:"scope" yaml:"scope,omitempty"`                                         // 唯一父区域 data-testid，可空。
	Value                string           `json:"value" yaml:"value,omitempty"`                                         // 相对路径、预期文本或表单值，支持 {{参数}}。选择动作的空值匹配空字符串。
	OptionBy             OptionMatch      `json:"optionBy,omitempty" yaml:"optionBy,omitempty"`                         // 仅用于原生下拉选项，空值按 option.value 匹配。
	Output               string           `json:"output" yaml:"output,omitempty"`                                       // 读取后登记的输出名。
	Locator              LocatorKind      `json:"locator,omitempty" yaml:"locator,omitempty"`                           // 定位策略，空值沿用 data-testid。
	Role                 string           `json:"role,omitempty" yaml:"role,omitempty"`                                 // 角色名称策略中的受支持 ARIA 角色。
	ScopeLocator         LocatorKind      `json:"scopeLocator,omitempty" yaml:"scopeLocator,omitempty"`                 // 父区域策略，空值沿用 data-testid。
	ScopeRole            string           `json:"scopeRole,omitempty" yaml:"scopeRole,omitempty"`                       // 角色名称父区域的受支持 ARIA 角色。
	PagePath             string           `json:"pagePath,omitempty" yaml:"pagePath,omitempty"`                         // 绑定同源标签页路径，空值使用当前主页面。
	Frames               []string         `json:"frames,omitempty" yaml:"frames,omitempty"`                             // 由主文档到目标的同源框架路径链。
	ExpectedStatus       int              `json:"expectedStatus,omitempty" yaml:"expectedStatus,omitempty"`             // HTTP 核对状态码，零值默认为 200。
	Destination          string           `json:"destination,omitempty" yaml:"destination,omitempty"`                   // 拖拽目标，在同一范围内沿用源的定位策略和角色，支持参数。
	Attribute            string           `json:"attribute,omitempty" yaml:"attribute,omitempty"`                       // 要检查的 HTML 属性名。
	Count                *int             `json:"count,omitempty" yaml:"count,omitempty"`                               // 预期元素数，含 0，省略表示未填写。
	ScrollX              int              `json:"scrollX,omitempty" yaml:"scrollX,omitempty"`                           // 水平滚动像素，正数向右，默认 0。
	ScrollY              int              `json:"scrollY,omitempty" yaml:"scrollY,omitempty"`                           // 垂直滚动像素，正数向下，默认 0。
	Method               RequestMethod    `json:"method,omitempty" yaml:"method,omitempty"`                             // HTTP 请求方法，省略为 GET。
	Body                 string           `json:"body,omitempty" yaml:"body,omitempty"`                                 // 请求体的 JSON 文本，允许在 JSON 字符串值内引用参数。
	JSONPath             string           `json:"jsonPath,omitempty" yaml:"jsonPath,omitempty"`                         // JSON Pointer，空字符串指整个响应文档。
	ExpectedJSON         string           `json:"expectedJSON,omitempty" yaml:"expectedJSON,omitempty"`                 // 要比较的 JSON 文本，省略时只检查状态码。
	ExpectedSHA256       string           `json:"expectedSHA256,omitempty" yaml:"expectedSHA256,omitempty"`             // 下载文件的十六进制 SHA-256，省略时不比较摘要。
	ExpectedDownloadText *string          `json:"expectedDownloadText,omitempty" yaml:"expectedDownloadText,omitempty"` // 下载文件的完整 UTF-8 内容，支持参数，可断言空文件。
	Condition            *StepCondition   `json:"condition,omitempty" yaml:"condition,omitempty"`                       // if 分支两侧的精确比较，其他动作为空。
	Times                int              `json:"times,omitempty" yaml:"times,omitempty"`                               // repeat 重复次数，范围 1 至 10。
	Steps                []Step           `json:"steps,omitempty" yaml:"steps,omitempty"`                               // if 成立分支或 repeat 循环体，继承父步骤阶段。
	ElseSteps            []Step           `json:"elseSteps,omitempty" yaml:"elseSteps,omitempty"`                       // if 不成立分支，空时跳过。

}

// Member 固定流程或套件的一项引用及输入来源。
type Member struct {
	MemberID string            `json:"memberId,omitempty" yaml:"memberId,omitempty"` // V2 编排内唯一的成员身份。
	ID       string            `json:"id" yaml:"id"`                                 // 同项目中的资产 ID。
	Version  int               `json:"version" yaml:"version"`                       // 0 跟随当前定义，正数是历史版本号。
	Bindings map[string]string `json:"bindings" yaml:"bindings,omitempty"`           // 环节输入绑定，可引用前序输出。
	Purpose  string            `json:"purpose,omitempty" yaml:"purpose,omitempty"`   // 环节的业务用途，AI 无可用资产时用于人工补齐。
}

// BrowserMode 是手动运行结构化用例或编排时的本机浏览器显示方式。
type BrowserMode string

const (
	// BrowserModeHeadless 表示由后台浏览器执行，缺省的历史设置使用此方式。
	BrowserModeHeadless BrowserMode = "headless"
	// BrowserModeHeaded 表示打开本机真实浏览器窗口，并标记点击目标。
	BrowserModeHeaded BrowserMode = "headed"
)

// BrowserSelection 是结构化测试的启动策略。具体渠道只尝试对应浏览器。
type BrowserSelection string

const (
	// BrowserAuto 按 Chromium、Chrome、Edge 的顺序查找可启动的浏览器。
	BrowserAuto BrowserSelection = "auto"
	// BrowserChromium 只使用 Playwright 管理的 Chromium。
	BrowserChromium BrowserSelection = "chromium"
	// BrowserChrome 只使用本机安装的 Google Chrome。
	BrowserChrome BrowserSelection = "chrome"
	// BrowserEdge 只使用本机安装的 Microsoft Edge。
	BrowserEdge BrowserSelection = "msedge"
)

// BrowserRuntime 保存实际启动的浏览器，启动受阻和旧报告没有此信息。
type BrowserRuntime struct {
	Kind    BrowserSelection `json:"kind"`    // 实际渠道，只能是三种具体浏览器。
	Version string           `json:"version"` // Playwright 从已启动进程读回的版本号。
}

// StepDelay 是一次结构化浏览器运行在步骤结束后保留画面的时间，单位毫秒。
type StepDelay int

const (
	// StepDelayNormal 表示正常速度，步骤之间不增加演示停留。
	StepDelayNormal StepDelay = 0
	// StepDelayOneSecond 表示慢速演示，步骤结束后停留 1 秒。
	StepDelayOneSecond StepDelay = 1000
	// StepDelayTwoSeconds 表示慢速演示，步骤结束后停留 2 秒。
	StepDelayTwoSeconds StepDelay = 2000
)

// Definition 保存可独立复现的用例、流程或套件内容。
type Definition struct {
	SourceID     string            `json:"sourceId,omitempty"`    // V2 源文件身份，空表示 V1。
	Name         string            `json:"name"`                  // 资产名称。
	Goal         string            `json:"goal"`                  // 目标及验收预期。
	Module       string            `json:"module"`                // 所属业务模块。
	Dependencies []string          `json:"dependencies"`          // 用于选择受影响资产的共享依赖。
	StepDelayMS  *StepDelay        `json:"stepDelayMs,omitempty"` // 用例或编排的默认步骤停留时间，缺省为正常。
	Steps        []Step            `json:"steps"`                 // 用例步骤。
	Script       *ScriptRef        `json:"script,omitempty"`      // Playwright 清单中的脚本版本，其他资产留空。
	Members      []Member          `json:"members"`               // 流程或套件成员。
	DataSources  []DraftDataSource `json:"dataSources,omitempty"` // 服务核验的生成来源，YAML 仍保存实际步骤与绑定。
}

// Version 是资产不可变的已保存版本。
type Version struct {
	Number     int        `json:"number"`     // 从 1 递增。
	Created    time.Time  `json:"created"`    // 本地服务确认保存的 UTC 时间。
	Definition Definition `json:"definition"` // 保存时内容。
}

// CurrentDefinition 是最近一次手动保存或自动复测通过的可执行定义。
type CurrentDefinition struct {
	Revision   int        `json:"revision"`   // 来源草稿修订号，独立于之后的草稿编辑。
	Definition Definition `json:"definition"` // 保存时冻结的内容。
}

// Asset 关联可编辑草稿、当前执行定义和不可变历史版本。
type Asset struct {
	ID         string             `json:"id"`                  // 稳定资产 ID。
	ProjectID  string             `json:"projectId"`           // 项目归属。
	Kind       AssetKind          `json:"kind"`                // 资产种类。
	Revision   int                `json:"revision"`            // 草稿乐观更新版本。
	Draft      Definition         `json:"draft"`               // 可独立试跑的草稿。
	Versions   []Version          `json:"versions"`            // 历史不可变版本。
	Current    *CurrentDefinition `json:"current,omitempty"`   // 当前执行定义，旧资产回退到最近发布版本。
	DraftGaps  []CaseDraftGap     `json:"draftGaps,omitempty"` // AI 用例草稿等待确认的字段，历史资产可缺省。
	Reused     bool               `json:"reused,omitempty"`    // 本次生成响应直接推荐现有用例，持久资产不设置。
	YAMLSource string             `json:"caseYaml,omitempty"`  // 已保存的用例或编排原文；沿用旧文档键名，旧资产可为空。
}

// Batch 是浏览器执行计划内独立会话或共享会话环节。
type Batch struct {
	FlowID          string            `json:"flowId,omitempty"`          // 所属流程的本机身份，独立成员为空。
	MemberID        string            `json:"memberId,omitempty"`        // 流程内稳定身份。
	Name            string            `json:"name"`                      // 环节显示名称。
	Script          *ScriptRef        `json:"script,omitempty"`          // 此环节复用的固定脚本。
	Reset           bool              `json:"reset"`                     // 进入前是否新建隔离浏览器上下文。
	Bindings        map[string]string `json:"bindings"`                  // 应用前序输出后的本轮入参。
	Steps           []Step            `json:"steps"`                     // 执行时冻结的步骤。
	AssetID         string            `json:"assetId"`                   // 该浏览器步骤绑定的用例。
	DataSources     []DraftDataSource `json:"dataSources,omitempty"`     // 本环节实际步骤及输入的来源快照。
	Version         int               `json:"version,omitempty"`         // 本轮验收引用的正式版本，草稿时省略。
	Revision        int               `json:"revision,omitempty"`        // 本轮引用的草稿修订号。
	CurrentRevision int               `json:"currentRevision,omitempty"` // 本轮冻结的当前定义修订号。

}

// ScriptRef 是允许进入报告的脚本身份与固定版本。
type ScriptRef struct {
	ID       string `json:"id"`       // 受信本机清单中的稳定 ID。
	Revision string `json:"revision"` // 配置和测试脚本的 SHA-256 指纹，运行前核对。
}

// ScriptChoice 是浏览器可见的本机配置选项，不包含磁盘路径或秘密。
type ScriptChoice struct {
	ScriptRef
	Name string `json:"name"` // 脚本显示名称。
}

// Baseline 是某资产版本、视口、步骤的已确认 PNG 基准。
type Baseline struct {
	Batch     int     `json:"batch"`     // 环节序号，从零开始。
	Index     int     `json:"index"`     // 步骤序号，从零开始。
	RunID     string  `json:"runId"`     // 已通过的证据来源。
	Artifact  string  `json:"artifact"`  // 来源报告的 PNG 索引。
	Tolerance float64 `json:"tolerance"` // 允许的差异像素百分比，范围 0 到 100。
}

// ImageComparison 记录实际像素比较结果，图片尺寸变化时不假造差异百分比。
type ImageComparison struct {
	Percent *float64 `json:"percent"` // 微小颜色波动过滤后的差异百分比，尺寸不同时为空。
	Diff    string   `json:"diff"`    // 差异 PNG 索引，无法生成时为空。
}

// StepResult 是步骤结束时已确认的结果及证据索引。
type StepResult struct {
	Batch      int                `json:"batch"`                // 环节序号，从零开始。
	Index      int                `json:"index"`                // 环节内步骤序号，从零开始。
	Status     Outcome            `json:"status"`               // 实测结果。
	Actual     string             `json:"actual"`               // 可复核实际状态或失败原因。
	Artifact   string             `json:"artifact"`             // 已登记 PNG 文件名，无证据为空。
	CapturedAt *time.Time         `json:"capturedAt,omitempty"` // 确认证据时的 UTC 时间，旧报告可空。
	Comparison *ImageComparison   `json:"comparison,omitempty"` // 有基准时保存已实测的截图差异。
	Diagnostic *LocatorDiagnostic `json:"diagnostic,omitempty"` // 定位或断言失败的结构化原因。
	Download   *DownloadEvidence  `json:"download,omitempty"`   // 本步下载证据，未产生时省略。

}

// DownloadEvidence 持久化本轮已保存下载的索引和可显示文件名，不保存来源 URL。
type DownloadEvidence struct {
	Artifact string `json:"artifact"` // 执行器生成的证据文件索引。
	Name     string `json:"name"`     // 浏览器建议的文件名，仅用于展示和下载。
	Size     int64  `json:"size"`     // 已保存文件大小，单位字节。
}

// Start 是运行对话框提交的选择。
type Start struct {
	ProjectID       string            `json:"projectId"`                 // 所属项目。
	EnvironmentID   string            `json:"environmentId"`             // 测试环境。
	AssetID         string            `json:"assetId"`                   // 用例、流程或套件。
	Version         int               `json:"version"`                   // 历史版本号，0 由 Current 区分当前定义和草稿。
	Current         bool              `json:"current,omitempty"`         // 启动时解析当前定义。
	Viewport        Viewport          `json:"viewport"`                  // 实测视口。
	Parameters      map[string]string `json:"parameters"`                // 本轮显式输入，不包含秘密。
	Trace           bool              `json:"trace"`                     // 显式选择是否保留 Playwright 轨迹，默认关闭。
	StepDelayMS     *StepDelay        `json:"stepDelayMs,omitempty"`     // 本轮速度覆盖，空时采用顶层用例或编排 YAML 默认值。
	BrowserMode     BrowserMode       `json:"browserMode,omitempty"`     // 本轮显示方式，缺省使用后台浏览器。
	Browser         BrowserSelection  `json:"browser,omitempty"`         // 本轮选择，缺省时兼容本机部署渠道配置。
	RequestID       string            `json:"requestId,omitempty"`       // 本次启动幂等 ID，客户端未提供则由 Go 分配。
	AcceptanceToken string            `json:"acceptanceToken,omitempty"` // 任务验收预览的快照令牌，单资产运行时为空。
	RuleIDs         []string          `json:"ruleIds,omitempty"`         // 本轮选中的现行规则，空表示按完整范围执行。

}

// TraceArtifact 是一个独立浏览器上下文的 Playwright 轨迹索引。
type TraceArtifact struct {
	Batch int    `json:"batch"` // 创建该浏览器会话的环节下标。
	Name  string `json:"name"`  // 已落盘的 ZIP 标识。
}

// ExecutionUpdate 交付实际浏览器、已确认步骤或已收尾轨迹。
type ExecutionUpdate struct {
	Step              *StepResult        `json:"step"`              // 本次更新的实际步骤。
	Trace             *TraceArtifact     `json:"trace"`             // 已完成收尾的轨迹。
	Browser           *BrowserRuntime    `json:"browser,omitempty"` // 结构化步骤开始前确认一次的浏览器，可空。
	BusinessStarting  bool               `json:"-"`                 // 首个业务动作前等待服务持久确认。
	Frame             *LiveFrame         `json:"-"`                 // 即时帧，只通过内存状态传给运行详情。
	ClearFrame        bool               `json:"-"`                 // 上一页面已关闭或切换到独立脚本，清空浏览器观察。
	Manual            *ManualPrompt      `json:"-"`                 // 待人工填写的步骤，无等待时为空。
	Deliver           func(string) error `json:"-"`                 // 将当前等待步骤的一次输入交给执行器。
	LocatorCandidates []string           `json:"-"`                 // 失败现场同一范围内的有限候选，只交给修订队列。
}

// Acceptance 是当前验收启动时对某条需求的覆盖快照。
type Acceptance struct {
	Digest      string               `json:"digest,omitempty"`   // 冻结定义摘要，不包含本轮私有输入。
	Requirement Requirement          `json:"requirement"`        // 原话及本次确认的预期。
	Included    bool                 `json:"included"`           // 用例在本轮执行清单内。
	Reason      string               `json:"reason,omitempty"`   // 未纳入本轮的条件，旧报告可空。
	Evidence    []AssertionResultRef `json:"evidence,omitempty"` // 本轮必须完成的断言坐标，旧报告可空。
}

// AssertionResultRef 定位冻结执行计划中的一个必需断言。
type AssertionResultRef struct {
	Batch int `json:"batch"` // 环节下标，从零开始。
	Index int `json:"index"` // 环节内按执行顺序排列的步骤下标，从零开始。
}

// RetestedDraft 标记复测实际修订的用例，供通过后按修订号生效。
type RetestedDraft struct {
	AssetID  string `json:"assetId"`  // 被修订的用例。
	Revision int    `json:"revision"` // 本次复测的草稿修订号。
}

// Run 是持久化报告，始终保留当时的目标和快照。
type Run struct {
	ID                    string               `json:"id"`                         // 运行身份。
	RunnerKind            RunnerKind           `json:"runnerKind,omitempty"`       // 受理时冻结的执行器，旧报告缺省时为 Playwright。
	Start                 Start                `json:"start"`                      // 资产和运行输入。
	Browser               *BrowserRuntime      `json:"browser,omitempty"`          // 实际启动的浏览器，未启动或旧报告时缺省。
	BrowserFailure        *BrowserFailure      `json:"browserFailure,omitempty"`   // 浏览器故障的诊断，其他运行失败为空。
	Recovery              *BrowserRecovery     `json:"browserRecovery,omitempty"`  // 来源报告最近一次修复或检测。
	Business              BusinessExecution    `json:"business,omitempty"`         // 业务执行边界，缺省表示未知。
	StepDelayMS           StepDelay            `json:"stepDelayMs,omitempty"`      // 本轮冻结的实际停留时间，缺省表示正常速度。
	ProjectDirectory      string               `json:"projectDirectory,omitempty"` // 本轮证据目录，历史运行可空。
	RetestedDrafts        []RetestedDraft      `json:"retestedDrafts,omitempty"`   // 此次自动复测的修订草稿。
	ActivatedDrafts       []RetestedDraft      `json:"activatedDrafts,omitempty"`  // 通过后实际成为当前定义的修订。
	ObserveLocatorRepairs bool                 `json:"-"`                          // 本轮执行允许收集缺失定位的现场候选。
	LocatorRepair         *LocatorRepairReport `json:"locatorRepair,omitempty"`    // 失败后的草稿修订状态，原结论继续使用 Results。
	Name                  string               `json:"name"`                       // 当时的资产标题。
	Environment           Environment          `json:"environment"`                // 当时的部署环境。
	Deployment            *DeploymentEvidence  `json:"deployment,omitempty"`       // 任务验收读取的实际版本证据。
	Status                Outcome              `json:"status"`                     // 生命周期或终态。
	Trigger               Trigger              `json:"trigger"`                    // 触发来源。
	Created               time.Time            `json:"created"`                    // 受理 UTC 时间。
	Finished              *time.Time           `json:"finished"`                   // 未结算时为空。
	Previous              string               `json:"previous"`                   // 原运行 ID，仅用于复测。
	Error                 string               `json:"error"`                      // 容器错误或停止原因。
	Batches               []Batch              `json:"batches"`                    // 执行时冻结的计划。
	Results               []StepResult         `json:"results"`                    // 已完成步骤与证据。
	Rationale             []string             `json:"rationale"`                  // 变更选测依据，手动运行可空。
	TaskID                string               `json:"taskId"`                     // 开发任务 ID，非验收运行时为空。
	TaskRevision          int                  `json:"taskRevision"`               // 运行时冻结的需求版本。
	Baselines             []Baseline           `json:"baselines"`                  // 本轮检查采用的固定截图基准，试跑时为空。

	Traces []TraceArtifact `json:"traces"` // 已确认保存的浏览器轨迹，未启用时为空。

	Acceptance []Acceptance `json:"acceptance"` // 冻结开发任务的验收范围，与之后需求变化无关。

	Suite bool `json:"suite"` // 此运行是独立成员的回归套件，允许对失败成员单独复测。

}

// DeploymentEvidence 记录验收实际检查过的环境版本。
type DeploymentEvidence struct {
	Version   string    `json:"version"`   // 实际读回的版本，与验收目标一致。
	Path      string    `json:"path"`      // 环境同源版本端点或入口路径。
	CheckedAt time.Time `json:"checkedAt"` // 本地服务得到匹配响应的时间。
}

// Rule 保存受控的自动运行配置。
type Rule struct {
	ID       string    `json:"id"`               // 稳定规则 ID。
	Name     string    `json:"name"`             // 规则名称。
	Start    Start     `json:"start"`            // 已保存的套件及环境。
	Trigger  Trigger   `json:"trigger"`          // 定时或外部触发来源。
	Enabled  bool      `json:"enabled"`          // false 时不接受触发。
	Interval int       `json:"interval"`         // 定时分钟数，非定时为零。
	LastRun  time.Time `json:"lastRun"`          // 最近受理时间，未运行时为零值。
	TaskID   string    `json:"taskId,omitempty"` // 部署或 CI 绑定的同项目开发任务，普通回归时省略。
}

// Link 绑定开发窗口及其收集偏好，默认跟随全局。
type Link struct {
	Kind      SourceKind `json:"kind"`            // 窗口来源。
	SessionID string     `json:"sessionId"`       // 实际会话标识。
	TaskID    string     `json:"taskId"`          // 已关联的开发任务。
	Disabled  bool       `json:"disabled"`        // true 仅停收该窗口。
	Since     *time.Time `json:"since,omitempty"` // 当前关联的有效时间边界，只由 Go 更新。
}

// Coverage 表示已确认规则的用例核对结果。
type Coverage string

const (
	// CoverageClarify 等待用户确认验收预期。
	CoverageClarify Coverage = "clarify"
	// CoveragePending 已排入后台核对。
	CoveragePending Coverage = "pending"
	// CoverageUncovered 已确认，但用户尚未选择生成用例。
	CoverageUncovered Coverage = "uncovered"
	// CoverageExisting 现有的已发布用例覆盖了完全相同的预期。
	CoverageExisting Coverage = "existing"
	// CoverageDraft 生成独立建议稿，不覆盖人员编辑。
	CoverageDraft Coverage = "draft"
	// CoverageFailed 模型或核对失败，可只重试该规则。
	CoverageFailed Coverage = "failed"
)

// Requirement 是待确认或已确认的规则及来源。
type Requirement struct {
	ID               string              `json:"id"`                     // 原消息或手工补录身份。
	Kind             SourceKind          `json:"kind"`                   // 原入口。
	SessionID        string              `json:"sessionId"`              // 原会话身份。
	Source           string              `json:"source"`                 // 原文片段。
	Expected         string              `json:"expected"`               // 用户认可的业务预期，待确认时为空。
	Coverage         Coverage            `json:"coverage"`               // 用例核对的状态。
	AssetID          string              `json:"assetId"`                // 已覆盖的用例或独立建议草稿。
	PriorAssetID     string              `json:"priorAssetId"`           // 被更新的先前用例，仅引用不覆盖。
	CoverageRevision int                 `json:"coverageRevision"`       // 工作项对应的需求版本。
	Verification     *RuleVerification   `json:"verification,omitempty"` // 经人员核对的用例版本和对应断言。
	Candidates       []CoverageCandidate `json:"candidates,omitempty"`   // 语义上可能复用的同项目已发布用例。
	Attempts         []CoverageAttempt   `json:"attempts,omitempty"`     // 最新后台核对的摘要，含旧结果可追溯引用。
	History          []RuleRevision      `json:"history,omitempty"`      // 在详情中人工修订前的规则快照。

	Reference  string `json:"reference,omitempty"`  // 原窗口上下文中的可核验引用。
	Candidate  string `json:"candidate,omitempty"`  // 待确认的候选预期。
	Superseded bool   `json:"superseded,omitempty"` // 已被明确更正的历史规则。

	MaterialID           string          `json:"materialId,omitempty"`           // 来源文件快照。
	MaterialName         string          `json:"materialName,omitempty"`         // 文件相对路径。
	MaterialLine         int             `json:"materialLine,omitempty"`         // Markdown 原文起始行，图像为零。
	ConflictMaterialID   string          `json:"conflictMaterialId,omitempty"`   // 产生冲突的另一份任务资料。
	ConflictMaterialName string          `json:"conflictMaterialName,omitempty"` // 冲突来源的文件名。
	UserConfirmed        bool            `json:"userConfirmed,omitempty"`        // 人员已明确确认当前规则，资料复核保留该决定。
	ChatPointID          string          `json:"chatPointId,omitempty"`          // 需求转测试的稳定测试点；跨会话更正后继续使用。
	ChatConnection       string          `json:"chatConnection,omitempty"`       // 需求转测试指定的 AI 连接，缺省沿用工作台默认。
	ChatPreferences      *ai.Preferences `json:"chatPreferences,omitempty"`      // 需求转测试入队时指定的模型和档位，缺省沿用连接偏好。
	ChatModule           string          `json:"chatModule,omitempty"`           // 需求转测试提取的模块，空时由用例模型决定。
	CorrectedKind        SourceKind      `json:"correctedKind,omitempty"`        // 手工引用确认所在的会话类型。
	CorrectedSession     string          `json:"correctedSession,omitempty"`     // 手工引用确认所在的会话 ID。

}

// RuleRevision 记录人工修改前已经生效的规则文本和用例关联。
type RuleRevision struct {
	Revision int    `json:"revision"`          // 原预期生效时的任务需求版本。
	Expected string `json:"expected"`          // 当时确认的业务规则。
	AssetID  string `json:"assetId,omitempty"` // 当时已建立的用例引用，可空。
}

// RuleVerification 是对同一需求修订所认可的断言绑定。
type RuleVerification struct {
	MemberID     string   `json:"memberId,omitempty"`   // 已核对的流程成员，独立用例留空。
	Assertions   []string `json:"assertions,omitempty"` // 稳定断言身份，与步骤坐标一致。
	Digest       string   `json:"digest,omitempty"`     // 确认时的整个执行计划及依赖摘要。
	AssetID      string   `json:"assetId"`              // 同项目用例身份。
	Version      int      `json:"version"`              // 正式版本，草稿为零。
	Revision     int      `json:"revision"`             // 运行草稿时冻结的修订号，正式版为零。
	RuleRevision int      `json:"ruleRevision"`         // 已确认业务预期对应的修订，变化后要重新核对。
	Steps        []int    `json:"steps"`                // 归一化执行顺序中的断言下标，从零开始。
}

// CoverageCandidate 是供人员核对的可能覆盖关系，自动结果不构成验收断言。
type CoverageCandidate struct {
	AssetID string `json:"assetId"` // 已登记用例。
	Version int    `json:"version"` // 所建议的正式版本。
	Reason  string `json:"reason"`  // 可复核的推荐或修订理由。
}

// CoverageAttemptState 区分正常核对、过期建议及失败。
type CoverageAttemptState string

const (
	// CoverageAttemptReady 表示核对完成并可编辑或复用。
	CoverageAttemptReady CoverageAttemptState = "ready"
	// CoverageAttemptStale 表示规则或人工绑定变更后到达的旧结果。
	CoverageAttemptStale CoverageAttemptState = "stale"
	// CoverageAttemptFailed 表示此轮生成或核对失败。
	CoverageAttemptFailed CoverageAttemptState = "failed"
)

// CoverageAttempt 是不可改写的后台输入及建议结果，用于人工追溯和对照。
type CoverageAttempt struct {
	ID            string               `json:"id"`                      // 稳定尝试标识。
	State         CoverageAttemptState `json:"state"`                   // 此轮结算类别。
	RuleRevision  int                  `json:"ruleRevision"`            // 生成时确认的规则版本。
	Expected      string               `json:"expected"`                // 生成时认可的预期。
	PriorAssetID  string               `json:"priorAssetId,omitempty"`  // 当时使用的原资产。
	PriorRevision int                  `json:"priorRevision,omitempty"` // 读取原资产时的草稿修订。
	AssetID       string               `json:"assetId,omitempty"`       // 已有关联或新建议草稿，失败时为空。
	Finished      time.Time            `json:"finished"`                // 服务结算时间。
}

// CoverageDetail 含完整的生成快照，可与编辑后的当前稿对照。
type CoverageDetail struct {
	CoverageAttempt
	TaskID   string      `json:"taskId"`             // 所属任务，读取时校验。
	Prior    *Definition `json:"prior,omitempty"`    // 当时的原用例，只读。
	Proposal *Definition `json:"proposal,omitempty"` // 模型实际生成的提案，失败或直接复用时为空。
}

// DevelopmentTask 是跨 Bot 和 Agent 窗口共享的开发验收任务。
type DevelopmentTask struct {
	ID            string        `json:"id"`                  // 稳定任务 ID。
	ProjectID     string        `json:"projectId"`           // 测试项目。
	Name          string        `json:"name"`                // 任务名称。
	EnvironmentID string        `json:"environmentId"`       // 候选测试部署。
	Revision      int           `json:"revision"`            // 已确认规则版本，从零开始。
	Requirements  []Requirement `json:"requirements"`        // 可追溯规则和待确认来源。
	Materials     []Material    `json:"materials,omitempty"` // 用户选中的文件索引及各自的处理状态。

}

// Snapshot 是工作台刷新时接收的有界索引。
type Snapshot struct {
	DraftingProjects []string          `json:"draftingProjects,omitempty"` // 正在起草测试资产的项目。
	Projects         []Project         `json:"projects"`                   // 项目及环境。
	Assets           []Asset           `json:"assets"`                     // 当前草稿和历史。
	Runs             []Run             `json:"runs"`                       // 近期运行和快照。
	Rules            []Rule            `json:"rules"`                      // 自动运行规则。
	Tasks            []DevelopmentTask `json:"tasks"`                      // 开发任务。
	AutoCollect      bool              `json:"autoCollect"`                // 持久化全局设置，初始开启。
}
