/** AI 测试服务契约。枚举值与 Go 执行端及持久快照一致。 */
import type { TestBrowserLogin, TestLocatorDiagnostic, TestProjectKind } from './testing-recording'

/** 工作台支持的测试资产。 */
export enum AssetKind {
  /** 单条浏览器用例。 */ Case = 'case',
  /** 共享步骤输出的顺序流程。 */ Flow = 'flow',
  /** 隔离成员的回归套件。 */ Suite = 'suite',
  /** 本机登记的 Playwright 脚本。 */ Playwright = 'playwright'
}

/** 受控测试动作。 */
export enum TestAction {
  /** 打开相对路径。 */ Open = 'open',
  /** 点击唯一元素。 */ Click = 'click',
  /** 输入测试数据。 */ Fill = 'fill',
  /** 按选项值或显示文字选择原生下拉框。 */ SelectOption = 'select_option',
  /** 等待用户现场填写表单。 */ ManualInput = 'manual_input',
  /** 读取本轮输出。 */ Read = 'read',
  /** 刷新页面。 */ Reload = 'reload',
  /** 核对可见。 */ Visible = 'visible',
  /** 核对可操作，不点击。 */ Actionable = 'actionable',
  /** 核对文本相等。 */ TextEquals = 'text_equals',
  /** 保存现场截图。 */ Screenshot = 'screenshot',
  /** 核对同源接口状态。 */ HTTPStatus = 'http_status',
  /** 等待当前页跳转到预期同源地址。 */ URLEquals = 'url_equals',
  /** 在指定控件或当前标签页按键或组合键。 */ Press = 'press',
  /** 将鼠标悬停于唯一目标。 */ Hover = 'hover',
  /** 双击唯一目标。 */ DoubleClick = 'double_click',
  /** 右击唯一目标。 */ RightClick = 'right_click',
  /** 将源目标拖到同一文档内的目标。 */ Drag = 'drag',
  /** 将目标滚动到视口，或按像素滚动当前范围。 */ Scroll = 'scroll',
  /** 将单选框或复选框置为选中。 */ Check = 'check',
  /** 将复选框置为未选中。 */ Uncheck = 'uncheck',
  /** 将项目夹具文件填入文件输入框。 */ Upload = 'upload',
  /** 点击触发器并保存本轮下载证据。 */ Download = 'download',
  /** 等待目标隐藏或从页面消失。 */ Hidden = 'hidden',
  /** 检查表单当前值。 */ ValueEquals = 'value_equals',
  /** 检查元素指定属性的值。 */ AttributeEquals = 'attribute_equals',
  /** 检查匹配元素的数量。 */ CountEquals = 'count_equals',
  /** 检查控件已选中。 */ Checked = 'checked',
  /** 检查控件未选中。 */ Unchecked = 'unchecked',
  /** 检查控件已禁用。 */ Disabled = 'disabled',
  /** 发送同源 HTTP 请求并核对状态和可选 JSON。 */ HTTPRequest = 'http_request',
  /** 依据本轮参数或输出选择一个分支执行。 */ If = 'if',
  /** 顺序执行有固定次数上限的步骤块。 */ Repeat = 'repeat'
}

/** YAML 同源请求可用的方法，省略时使用 GET。 */
export enum TestRequestMethod {
  /** 读取资源。 */ Get = 'GET',
  /** 读取响应头。 */ Head = 'HEAD',
  /** 创建资源或发起业务操作。 */ Post = 'POST',
  /** 替换资源。 */ Put = 'PUT',
  /** 更新资源的部分字段。 */ Patch = 'PATCH',
  /** 删除资源。 */ Delete = 'DELETE'
}

/** 测试目标的定位策略。 */
export enum TestLocator {
  /** 使用稳定 data-testid，旧步骤使用此策略。 */ TestID = 'test_id',
  /** 匹配输入框完整占位文字。 */ Placeholder = 'placeholder',
  /** 匹配控件可见的完整文字。 */ Text = 'text',
  /** 匹配可访问角色与完整名称。 */ Role = 'role',
  /** 匹配表单关联的完整标签。 */ Label = 'label',
  /** 当前范围内的 CSS 原生选择器。 */ CSS = 'css',
  /** 当前范围内的 XPath 原生选择器。 */ XPath = 'xpath'
}

/** 原生下拉框选项的精确匹配方式，缺省为值匹配。 */
export enum TestOptionMatch {
  /** 匹配 option.value，允许空字符串。 */ Value = 'value',
  /** 匹配 option.label，即选项的显示文字。 */ Label = 'label'
}

/** 一条用例的业务阶段。 */
export enum TestPhase {
  /** 准备本轮测试数据。 */ Prepare = 'prepare',
  /** 验证业务行为，默认。 */ Verify = 'verify',
  /** 处理可明确归属的本轮数据。 */ Cleanup = 'cleanup'
}

/** 本轮状态，包括进入队列、执行和持久化结论。 */
export enum TestOutcome {
  /** 等待执行。 */ Queued = 'queued',
  /** 正在运行。 */ Running = 'running',
  /** 等待资源释放。 */ Stopping = 'stopping',
  /** 实测通过。 */ Passed = 'passed',
  /** 实测未通过。 */ Failed = 'failed',
  /** 前置未满足。 */ Blocked = 'blocked',
  /** 用户主动取消。 */ Canceled = 'canceled',
  /** 服务或执行器中止。 */ Interrupted = 'interrupted'
}

/** Chromium 运行视口。 */
export enum TestViewport {
  /** 桌面 1440 × 900。 */ Desktop = 'desktop',
  /** 手机 390 × 844。 */ Mobile = 'mobile'
}

/** 自动化与手动触发来源。 */
export enum TestTrigger {
  /** 用户启动。 */ Manual = 'manual',
  /** 部署触发。 */ Deployment = 'deployment',
  /** 本机 CI。 */ CI = 'ci',
  /** 定期触发。 */ Schedule = 'schedule',
  /** 定位修订保存后的单次草稿复测。 */ LocatorRetest = 'locator_retest'
}

/** 可关联开发任务的工作台会话。 */
export enum TestSource {
  /** Bot 对话。 */ Bot = 'bot',
  /** Agent 聊天。 */ Agent = 'agent',
  /** 终端会话，非结构化内容须补录。 */ Terminal = 'terminal',
  /** 导入的需求资料。 */ Material = 'material',
  /** 需求会话中的共享规则。 */ RequirementChat = 'requirement_chat'
}

/** 项目方提供的测试部署。 */
export interface TestEnvironment {
  /** 稳定标识，新建前为空。 */ id: string
  /** 环境展示名称。 */ name: string
  /** 实际测试入口。 */ url: string
  /** 当前部署版本。 */ version: string
  /** 同源部署版本接口，空时读取入口响应头。 */ versionPath?: string
  /** 测试账号的引用说明，不是密码。 */ account: string
  /** 运行前要检查的业务基础条件。 */ conditions: string
  /** 本机凭据别名，空时为匿名环境。 */ credentialRef?: string
  /** 浏览器登录方式。 */ login?: TestBrowserLogin
  /** 默认浏览器视口。 */ viewport?: TestViewport
}

/** 一组自研项目测试配置。 */
export interface TestProject {
  /** 持久化项目标识。 */ id: string
  /** 并发写入版本，创建前为 0。 */ revision: number
  /** 项目名称。 */ name: string
  /** 项目说明，可空。 */ description: string
  /** data-dir/test 中的项目目录名，旧项目可空。 */ directory?: string
  /** 公共工作空间 ID，省略兼容旧项目，提交空字符串可解除关联。 */ workspaceId?: string
  /** 可用于执行的环境。 */ environments: TestEnvironment[]
  /** 接入方式，旧项目为自研 Web。 */ kind?: TestProjectKind
}

/** 已浏览并由用户确认的公共工作空间子目录。 */
export interface TestMaterialDirectorySelection {
  /** 预期的项目关联 ID。 */ workspaceId: string
  /** 浏览时返回的登记修订，首次浏览根目录用 0。 */ workspaceVersion: number
  /** 工作空间内的斜杠路径，浏览根目录时为空。 */ path: string
}

/** 任务资料选择器从 Go 读取的一层目录。 */
export interface TestMaterialDirectory {
  /** 当前相对目录，空串表示工作空间根。 */ path: string
  /** 上一级相对目录，根和直接子目录返回空串。 */ parent: string
  /** 可进入的直接子目录。 */ directories: {
    /** 目录显示名。 */ name: string
    /** 相对于工作空间根的斜杠路径。 */ path: string
  }[]
  /** 公共登记显示名。 */ workspaceName: string
  /** 关联登记修订，用于后续核验。 */ workspaceVersion: number
  /** 达到单层目录扫描或结果上限。 */ truncated: boolean
}

/** 固定白名单中的一项浏览器操作。 */
export interface TestStep {
  /** V2 稳定身份，旧格式留空。 */ id?: string
  /** 用户可读的步骤名称。 */ name: string
  /** 准备、验证或收尾。 */ phase: TestPhase
  /** 有限浏览器动作。 */ action: TestAction
  /** 在当前策略下唯一的目标文本或标识。 */ target: string
  /** 父区域 data-testid，空值即全页。 */ scope: string
  /** 路径、预期、输入或下拉选项，支持参数。选择选项时空值匹配空字符串。 */ value: string
  /** 仅用于原生下拉选项，省略时匹配 option.value。 */ optionBy?: TestOptionMatch
  /** 读取后保存到本轮的具名输出。 */ output: string
  /** 浏览器定位策略，旧步骤没有时为 data-testid。 */ locator?: TestLocator
  /** 角色名称策略的 ARIA 角色。 */ role?: string
  /** 父区域的定位策略。 */ scopeLocator?: TestLocator
  /** 父区域策略的 ARIA 角色。 */ scopeRole?: string
  /** 目标标签页的同源站内路径。 */ pagePath?: string
  /** 从主文档进入的同源框架路径链。 */ frames?: string[]
  /** HTTP 预期状态码，空为 200。 */ expectedStatus?: number
  /** 拖拽的目的控件，沿用源控件的定位策略和范围。 */ destination?: string
  /** 预期的 HTML 属性名。 */ attribute?: string
  /** 数量断言的元素个数，省略表示未设置，允许零。 */ count?: number
  /** 横向滚动像素，正数向右。 */ scrollX?: number
  /** 纵向滚动像素，正数向下。 */ scrollY?: number
  /** HTTP 请求方法，省略为 GET。 */ method?: TestRequestMethod
  /** 可包含参数引用的请求体 JSON 文本。 */ body?: string
  /** 响应断言的 JSON Pointer，空字符串指整个响应。 */ jsonPath?: string
  /** 响应中要精确比较的 JSON 文本，空值表示只核对状态。 */ expectedJSON?: string
  /** 下载文件的十六进制 SHA-256，省略时不比较摘要。 */ expectedSHA256?: string
  /** 下载的完整 UTF-8 文本，支持参数，空字符串断言空文件。 */ expectedDownloadText?: string
  /** 条件分支完整比较的两个字符串，均可引用参数。 */ condition?: TestStepCondition
  /** 固定循环次数，范围 1 至 10。 */ times?: number
  /** 成立分支或循环体，按声明顺序执行。 */ steps?: TestNestedStep[]
  /** 条件不成立时执行的分支，省略则跳过。 */ elseSteps?: TestNestedStep[]
}

/** 条件分支比较的字符串，空值仍参与精确匹配。 */
export interface TestStepCondition {
  /** 左侧内容，支持本轮参数和前序输出。 */ left: string
  /** 右侧内容，支持本轮参数和前序输出。 */ right: string
}

/** 条件或循环内的步骤，无独立阶段时沿用父步骤阶段。 */
export type TestNestedStep = Omit<TestStep, 'phase'> & {
  /** 子步骤声明的阶段如存在，必须与父步骤一致。 */ phase?: TestPhase | ''
}

/** 编排环节或回归套件内的版本引用。 */
export interface TestMember {
  /** V2 稳定身份，旧格式留空。 */ memberId?: string
  /** 同项目资产 ID。 */ id: string
  /** 历史版本号，0 跟随当前定义。 */ version: number
  /** 输入值或已有输出引用。 */ bindings: Record<string, string>
  /** AI 尚缺资产时显示的业务用途。 */ purpose?: string
}

/** 对已登记 Playwright 脚本版本的公开引用。 */
export interface TestScriptRef {
  /** 清单脚本 ID。 */ id: string
  /** 固定内容指纹。 */ revision: string
}

/** 浏览器可选择的本机回归脚本。 */
export interface TestScriptChoice extends TestScriptRef {
  /** 脚本名称。 */ name: string
}

/** 一次手动运行结构化用例或编排时的浏览器显示方式。 */
export enum TestBrowserMode {
  /** 后台执行，工作台可以查看浏览器预览。 */ Headless = 'headless',
  /** 打开本机浏览器窗口，并显示脚本的点击标记。 */ Headed = 'headed'
}

/** 手动运行结构化用例或编排时，可自动选择或固定本机浏览器。 */
export enum TestBrowserSelection {
  /** 默认依次尝试 Playwright Chromium、Chrome 和 Edge。 */ Auto = 'auto',
  /** 仅用 Playwright 自带 Chromium。 */ Chromium = 'chromium',
  /** 仅用本机 Google Chrome。 */ Chrome = 'chrome',
  /** 仅用本机 Microsoft Edge。 */ Edge = 'msedge'
}

/** 运行报告记录的实际浏览器，未启动与旧报告可省略。 */
export interface TestBrowserRuntime {
  /** 实际启动的具体浏览器。 */ kind: Exclude<TestBrowserSelection, TestBrowserSelection.Auto>
  /** 从浏览器进程读取的版本号，例如 159.0.4402.55。 */ version: string
}

/** 结构化浏览器步骤结束后的演示停留时间，单位毫秒。 */
export enum TestStepDelay {
  /** 不额外停留。 */ Normal = 0,
  /** 慢速演示默认停留 1 秒。 */ OneSecond = 1000,
  /** 慢速演示停留 2 秒。 */ TwoSeconds = 2000
}

/** 生成服务为草稿和运行快照核验的数据来源。 */
export enum TestDraftDataKind {
  /** 已保存用例或其准备步骤。 */ Case = 'case',
  /** 项目登记的上传文件。 */ Fixture = 'fixture',
  /** 在运行时读取的前序输出。 */ Output = 'output',
  /** 自由文本示例。 */ Sample = 'sample',
  /** 运行前待填参数。 */ Input = 'input'
}

/** 数据发现结果对应的用例、步骤或编排坐标，不含实际业务输入。 */
export interface TestDraftDataSource {
  /** 服务核验出的来源类型。 */ kind: TestDraftDataKind
  /** 从 1 开始的 YAML 步骤号。 */ step?: number
  /** 从 1 开始的编排环节号。 */ member?: number
  /** 原用例 ID，其他来源省略。 */ assetId?: string
  /** 原用例核对时的修订。 */ revision?: number
  /** 原用例历史版本，当前定义省略。 */ version?: number
  /** 用例名、文件名或输入名。 */ name?: string
  /** 运行时从前序步骤读取的输出名。 */ output?: string
  /** 只适用的项目环境身份，通用文件省略。 */ environmentId?: string
}

/** 可以试跑和版本化的测试内容。 */
export interface TestDefinition {
  /** V2 稳定身份，旧格式留空。 */ sourceId?: string
  /** 资产名称。 */ name: string
  /** 业务目标和预期，可空。 */ goal: string
  /** 受影响的业务模块。 */ module: string
  /** 供按变更选测的共享依赖。 */ dependencies: string[]
  /** 用例或编排的默认步间停留，缺省为正常速度。 */ stepDelayMs?: TestStepDelay
  /** 用例的有序操作。 */ steps: TestStep[]
  /** 流程或套件的有序成员。 */ members: TestMember[]
  /** Playwright 脚本冻结引用。 */ script?: TestScriptRef
  /** 服务随定义记录的生成来源，手工和历史定义可省略。 */ dataSources?: TestDraftDataSource[]
}

/** 历史中不可修改的资产版本。 */
export interface TestVersion {
  /** 从 1 开始的版本号。 */ number: number
  /** Go 完成保存的时间。 */ created: string
  /** 版本化的测试内容。 */ definition: TestDefinition
}

/** AI 用例生成允许从用户确认后填入的字段。 */
export enum TestCaseDraftField {
  /** 全部步骤尚未描述。 */ Steps = 'steps',
  /** 步骤名称。 */ Name = 'name',
  /** 导航或断言使用的站内路径。 */ Path = 'path',
  /** 当前策略的定位值。 */ Target = 'target',
  /** 文本断言的预期结果。 */ Expected = 'expected_text',
  /** 读取步骤的输出变量。 */ Output = 'output',
  /** 上传需要的项目夹具文件名。 */ Fixture = 'fixture'
}

/** 当前修订的待补位置。 */
export interface TestCaseDraftGap {
  /** 单个步骤从 1 开始，整份步骤未生成时为 0。 */ step: number
  /** 已知缺少的字段。 */ field: TestCaseDraftField
}

/** 用户明确补填的单项内容。 */
export interface TestCaseDraftAnswer extends TestCaseDraftGap {
  /** 用户确认的内容，整份步骤未生成时为操作和预期描述。 */ value: string
}

/** Go 真正进入的生成阶段，按实际时间记录。 */
export enum TestDraftStage {
  /** 已接受请求并取得项目生成名额。 */ Accepted = 'accepted',
  /** 读取所选参考及候选。 */ References = 'references',
  /** 等待公用额度、解析登记连接。 */ WaitingModel = 'waiting_model',
  /** 已发起模型调用。 */ Generating = 'generating',
  /** 检查模型响应、资产及参数。 */ Validating = 'validating',
  /** 正在写入草稿及相关文件。 */ Saving = 'saving'
}

/** 请求的服务生命周期，草稿待补也属于已保存。 */
export enum TestDraftJobStatus {
  /** 尚未结算。 */ Running = 'running',
  /** 草稿写入后结算。 */ Saved = 'saved',
  /** 生成已结束，未写入草稿。 */ Failed = 'failed'
}

/** 可恢复的本机生成进度。进程重启后从资产列表读取已保存草稿。 */
export interface TestDraftJob {
  /** Web 提交的查询 ID。 */ id: string
  /** 请求所属项目。 */ projectId: string
  /** 本轮生成的类别。 */ kind: AssetKind
  /** 本轮服务端状态。 */ status: TestDraftJobStatus
  /** 每个实际阶段及其 ISO 时间，末项是当前阶段或失败阶段。 */ stages: {
    /** 已进入的阶段。 */ stage: TestDraftStage
    /** Go 的 UTC 时间。 */ at: string
  }[]
  /** 最近进展或完成的 ISO 时间。 */ updatedAt: string
  /** 保存成功时的轻量资产结果，完整记录可从索引读取。 */ asset?: TestAsset
  /** 失败时可公开的原因。 */ error?: string
}

/** 工作台保存的用例、流程或回归套件。 */
export interface TestAsset {
  /** 资产身份，新建前为空。 */ id: string
  /** 所属项目。 */ projectId: string
  /** 资产种类。 */ kind: AssetKind
  /** 草稿并发版本。 */ revision: number
  /** 可独立试跑的修订草稿。 */ draft: TestDefinition
  /** AI 草稿需先处理的缺项，历史资产可缺省。 */ draftGaps?: TestCaseDraftGap[]
  /** 生成结果直接推荐已保存用例。 */ reused?: boolean
  /** 已确认的历史版本。 */ versions: TestVersion[]
  /** 当前执行定义，旧资产可回退到最近的历史版本。 */ current?: {
    /** 生效的草稿修订号。 */ revision: number
    /** 保存时冻结的内容。 */ definition: TestDefinition
  }
}

/** 用例或编排 YAML 编辑器读取的源文件及并发令牌。 */
export interface TestAssetYAMLSource {
  /** 当前 UTF-8 原文，可包含需要修复的无效内容。 */ text: string
  /** 读取时源内容的 SHA-256。 */ fingerprint: string
  /** 测试资产草稿的乐观版本。 */ revision: number
  /** 文件内容与当前已保存的草稿不同。 */ changed: boolean
  /** 相对工作台数据根的路径，尚未分配目录时为空。 */ path: string
}

/** 将表单改动同步到原 YAML 源的请求。 */
export interface TestAssetYAMLEdit {
  /** 用户应用过的 YAML，省略时服务读取已保存原文。 */ text?: string
  /** 源文件读取令牌，空值表示按已保存定义比较外部修改。 */ fingerprint?: string
  /** 当前步骤或环节对应的原下标，-1 表示新条目。 */ stepOrder: number[]
}

/** 原文和表单之间的转换请求。 */
export interface TestAssetYAMLForm {
  /** 当前编辑的 YAML 资产类别。 */ kind: AssetKind.Case | AssetKind.Flow
  /** 源文件原文，新建时允许空串。 */ text: string
  /** 有定义时同步到 YAML，否则校验和解析原文。 */ draft?: TestDefinition
  /** 当前步骤或环节对应的原下标，-1 表示新条目。 */ stepOrder?: number[]
}

/** 经本机服务校验后的 YAML 和同一份草稿定义。 */
export interface TestAssetYAMLPreview {
  /** 保留注释的源码。 */ text: string
  /** 编辑器可以展示的结构化定义。 */ draft: TestDefinition
}

/** 启动用例时明确选择的运行条件。 */
export interface TestStart {
  /** 测试项目。 */ projectId: string
  /** 目标环境。 */ environmentId: string
  /** 用例、流程或套件身份。 */ assetId: string
  /** 历史版本，0 由 current 区分当前定义和草稿试跑。 */ version: number
  /** 本轮在启动时解析当前定义。 */ current?: boolean
  /** 实测视口。 */ viewport: TestViewport
  /** 当前运行参数，不写入密码。 */ parameters: Record<string, string>
  /** 是否采集 Playwright 轨迹，缺省关闭。 */ trace?: boolean
  /** 本轮选择的停留时间，缺省时采用所选定义的 YAML 值。 */ stepDelayMs?: TestStepDelay
  /** 本轮浏览器显示方式，缺省为后台。 */ browserMode?: TestBrowserMode
  /** 本轮浏览器选择，旧请求缺省时兼容服务端渠道配置。 */ browser?: TestBrowserSelection
  /** 同一启动尝试的请求 ID，无值由 Go 分配。 */ requestId?: string
  /** 任务验收预览令牌，单资产运行时省略。 */ acceptanceToken?: string
  /** 选中的当前规则，缺省表示验收所有可运行规则。 */ ruleIds?: string[]
}

/** 运行开始时固定的步骤与环节名称。 */
export interface TestBatch {
  /** 环节名称。 */ name: string
  /** 是否新建隔离的浏览器上下文。 */ reset: boolean
  /** 来自用户或前序步骤的环节输入。 */ bindings: Record<string, string> | null
  /** 该环节的浏览器操作。 */ steps: TestStep[]
  /** 该环节所属用例。 */ assetId?: string
  /** 验收冻结的正式版本。 */ version?: number
  /** 冻结的草稿修订号。 */ revision?: number
  /** 冻结的当前定义修订号。 */ currentRevision?: number
  /** Playwright 脚本冻结引用。 */ script?: TestScriptRef
  /** 本轮冻结的准备步骤与绑定来源。 */ dataSources?: TestDraftDataSource[]
}

/** 同资产版本、视口和步骤的截图基准。 */
export interface TestBaseline {
  /** 环节下标，从零开始。 */ batch: number
  /** 步骤下标，从零开始。 */ index: number
  /** 作为基准的历史报告。 */ runId: string
  /** 已保存基准 PNG 文件。 */ artifact: string
  /** 容差百分比，0 至 100。 */ tolerance: number
}
/** 运行确认保存后可见的单步报告。 */
export interface TestResult {
  /** 环节下标，从 0 开始。 */ batch: number
  /** 步骤下标，从 0 开始。 */ index: number
  /** 单步结论。 */ status: TestOutcome
  /** 实际检查结果。 */ actual: string
  /** 截图文件名，空时无截图。 */ artifact: string
  /** 采集现场截图的时间，旧报告可空。 */ capturedAt?: string
  /** 结构化的定位或断言失败原因。 */ diagnostic?: TestLocatorDiagnostic
  /** 经本机服务登记的下载证据，仅下载步骤成功时可用。 */ download?: TestDownloadEvidence
  /** PNG 比较结论，尺寸不同时 percent 为空。 */ comparison?: {
    /** 差异像素百分比。 */ percent: number | null
    /** 生成的差异图索引。 */ diff: string
  }
}

/** 下载证据的报告索引。 */
export interface TestDownloadEvidence {
  /** 与报告 ID 配合使用的文件索引。 */ artifact: string
  /** 建议保存的原文件名。 */ name: string
  /** 文件大小，单位字节。 */ size: number
}

/** 一个真实浏览器上下文的轨迹证据。 */
export interface TestTrace {
  /** 建立浏览器上下文的环节下标。 */ batch: number
  /** 经 Go 验证并索引的 ZIP 文件。 */ name: string
}

/** 本轮验收冻结的规则和覆盖条件。 */
export interface TestAcceptance {
  /** 本轮规则快照。 */ requirement: TestRequirement
  /** 该规则关联的资产在本轮计划内。 */ included: boolean
  /** 暂时无法验收的原因。 */ reason?: string
  /** 本轮必需断言的坐标，旧报告缺省。 */ evidence?: Pick<TestResult, 'batch' | 'index'>[]
}

/** 人员已核对的规则与用例断言绑定，仅对指定版本生效。 */
export interface TestRuleVerification {
  /** 编排内的成员身份。 */ memberId?: string
  /** 绑定时核对的计划摘要。 */ digest?: string
  /** 服务端核对的稳定断言身份。 */ assertions?: string[]
  /** 同项目用例。 */ assetId: string
  /** 正式版本，草稿为零。 */ version: number
  /** 已审核的草稿修订，正式版本为零。 */ revision: number
  /** 当前规则的业务预期修订。 */ ruleRevision: number
  /** 按执行顺序排列的断言下标。 */ steps: number[]
}

/** 任务验收中的规则、覆盖用例和本轮所需输入名称。 */
export interface TestAcceptanceItem extends TestAcceptance {
  /** 有效部署下的最近结果，空为待测。 */ outcome?: TestOutcome
  /** 对应报告号。 */ lastRun?: string
  /** 覆盖用例名称，尚未关联时为空。 */ name: string
  /** 已保存的正式版本，草稿为 0。 */ version: number
  /** 待运行草稿的当前修订号，正式版本为 0。 */ revision: number
  /** 需要用户提供的参数名称，按首次使用排序。 */ parameters: string[]
}

/** 继续生成同一用例或编排的保存令牌，修订不一致时服务拒绝写入。 */
export interface TestFlowDraftSource {
  /** 当前项目的用例或编排 ID。 */ id: string
  /** 最近保存的草稿修订。 */ revision: number
}

/** 起草前用户选择的已登记 QA 页面，空值时按文字起草。 */
export interface TestDraftPage {
  /** 所选测试环境 ID。 */ environmentId: string
  /** 同源相对路径，可包含单页应用锚点。 */ path: string
}

/** 本地 Go 服务从任务规则、用例和环境计算出的待确认运行快照。 */
export interface TestTaskAcceptance {
  /** 逐条合并，不受局部补测范围影响。 */ summary?: EvidenceSummary
  /** 冻结范围校验令牌。 */ token: string
  /** 当前需求版本。 */ revision: number
  /** 当前任务选择的环境。 */ environment: TestEnvironment
  /** 可执行和待覆盖的所有现行规则。 */ items: TestAcceptanceItem[]
}

/** 原消息下的测试提案。受理后按同一身份返回运行报告。 */
export enum TestProposalState {
  /** 需要用户提交。 */ Waiting = 'awaiting_confirmation',
  /** 已受理，读取报告。 */ Accepted = 'accepted',
  /** 已失效，需刷新。 */ Expired = 'expired',
  /** 用户放弃。 */ Rejected = 'rejected'
}
/** 消息下的受控测试提案，旧短句没有系统包状态。 */
export interface TestConversationRun {
  /** 当前仍关联任务的最新验收计数，不改动历史报告。 */ summary?: EvidenceSummary
  /** 仅系统工具预览使用。 */ state?: TestProposalState
  /** 实际测试项目。 */ projectName?: string
  /** 允许缩小规则范围。 */ selectable?: boolean
  /** 本轮公开操作和收尾摘要。 */ effects?: string[]
  /** 旧预览默认桌面。 */ viewport?: TestViewport
  /** 复测来源。 */ previous?: string
  /** Go 保存的提案标识。 */ id: string
  /** 原用户消息的稳定标识。 */ messageId: string
  /** 受限模型仍在判定时为 true。 */ checking: boolean
  /** 需要关联任务、调整配置或重新发送时的说明。 */ issue?: string
  /** 当前关联的任务名称。 */ taskName?: string
  /** 用户确认前的实际验收范围。 */ preview?: TestTaskAcceptance
  /** 受理后刷新同一运行的状态及公开报告。 */ run?: TestConversationRunProgress
}

/** 会话内的公开运行报告，不含参数、现场值和证据。 */
export interface TestConversationRunProgress {
  /** 需要在工作台现场填写。 */ waiting?: boolean
  /** 完整报告运行号。 */ id: string
  /** 同一运行的工作台报告相对路径。 */ reportPath: string
  /** 已确认的运行状态。 */ status: TestOutcome
  /** 已记录的结果步数。 */ completed: number
  /** 冻结计划的总步数。 */ total: number
  /** 当前用例名，空表示尚无运行中的用例。 */ current: string
  /** 只显示冻结步骤名与实际状态，按结果到达顺序。 */ steps: TestConversationRunStep[]
}

/** 报告中一个已完成的公开步骤。 */
export interface TestConversationRunStep {
  /** 用例和步骤显示名称。 */ name: string
  /** 已记录的步骤状态。 */ status: TestOutcome
}

/** 失败定位的自动修订进度，与原运行结论独立。 */
export enum TestLocatorRepairState {
  /** 已收集失败定位，后台正在核对。 */ Pending = 'pending',
  /** 修订草稿已保存。 */ Applied = 'applied',
  /** 候选不明确或旧草稿过期，等待人工核对。 */ Unresolved = 'unresolved'
}

/** 运行报告上的自动修订记录。 */
export interface TestLocatorRepair {
  /** 当前修订状态。 */ state: TestLocatorRepairState
  /** 已受理的自动复测报告 ID，尚无复测时为空。 */ retestRunId?: string
  /** 修订保存后暂无法自动复测的提示。 */ retestIssue?: string
  /** 已保存的变更，后台未完成时可空。 */ changes?: {
    /** 已修改的草稿资产。 */ assetId: string
    /** 原报告的环节下标，从零开始。 */ batch: number
    /** 原报告的步骤下标，从零开始。 */ index: number
    /** 原失败定位。 */ before: string
    /** 新的定位候选。 */ after: string
  }[]
}

/** 自定位自动复测生成的用例和修订关联。 */
export interface TestRetestedDraft {
  /** 被修订的用例。 */ assetId: string
  /** 本次运行验证的草稿修订号。 */ revision: number
}

/** 运行报告，编辑用例不会影响其冻结快照。 */
export interface TestRun {
  /** 运行身份。 */ id: string
  /** 发起时所选参数。 */ start: TestStart
  /** 结构化步骤实际使用的浏览器，尚未启动与旧报告缺省。 */ browser?: TestBrowserRuntime
  /** 浏览器故障公开诊断，正常结果及其他失败场景缺省。 */ browserFailure?: import('./testing-browser-recovery').TestBrowserFailure
  /** 本轮报告最近一次修复或重新检测进度。 */ browserRecovery?: import('./testing-browser-recovery').TestBrowserRecovery
  /** 业务步骤是否明确开始，历史数据和未知状态缺省。 */ business?: import('./testing-browser-recovery').TestBusinessExecution
  /** 本轮执行时实际停留的毫秒数，旧报告缺省表示正常速度。 */ stepDelayMs?: TestStepDelay
  /** 运行标题。 */ name: string
  /** 运行时的部署快照。 */ environment: TestEnvironment
  /** 本轮读回的版本证据，旧运行可空。 */ deployment?: TestDeploymentEvidence
  /** 当前状态或最终结论。 */ status: TestOutcome
  /** 自动定位修订状态，未触发时可空。 */ locatorRepair?: TestLocatorRepair
  /** 自动复测覆盖的修订草稿。 */ retestedDrafts?: TestRetestedDraft[]
  /** 复测通过后实际生效的草稿。 */ activatedDrafts?: TestRetestedDraft[]
  /** 实际触发来源。 */ trigger: TestTrigger
  /** 受理日期，RFC 3339。 */ created: string
  /** 完成日期，运行中为空。 */ finished: string | null
  /** 原报告身份，仅重跑存在。 */ previous: string
  /** 无法执行或中断时显示的错误。 */ error: string
  /** 确认执行时的操作快照。 */ batches: TestBatch[]
  /** 进度及最终步骤明细。 */ results: TestResult[]
  /** 自动运行的选测依据。 */ rationale: string[]
  /** 关联开发任务，常规运行为空。 */ taskId: string
  /** 发起时的需求版本。 */ taskRevision: number
  /** 运行确认时冻结的截图基准。 */ baselines: TestBaseline[] | null
  /** 可下载的 Playwright 轨迹。 */ traces: TestTrace[] | null
  /** 需求快照；无关联开发任务时为空。 */ acceptance: TestAcceptance[] | null
  /** 是否为可单独复测成员的套件。 */ suite: boolean
}

/** 运行报告可用于分享和聚合的失败分类。 */
export enum TestFailureCategory {
  /** 无具体诊断的步骤故障。 */ Operation = 'operation',
  /** 业务或界面断言不符。 */ Assertion = 'assertion',
  /** 目标不存在、重复或不能操作。 */ Target = 'target',
  /** 站点要求测试账号登录。 */ Login = 'login',
  /** 前置条件或执行过程受阻。 */ Blocked = 'blocked',
  /** 浏览器启动或运行故障。 */ Browser = 'browser'
}

/** 一轮参与失败聚合或验证的报告。 */
export interface TestFailureOccurrence {
  /** 本机报告 ID。 */ runId: string
  /** 终态或受理时间，RFC 3339。 */ at: string
  /** 当轮被测版本。 */ version: string
}

/** 同项目、环境及步骤中的同类失败，覆盖有限历史。 */
export interface TestFailureGroup {
  /** 按稳定故障坐标计算的聚合身份。 */ id: string
  /** 打开报告使用的项目。 */ projectId: string
  /** 最近发生时的环境名称。 */ environment: string
  /** 用例或环节名称。 */ case: string
  /** 冻结的步骤名称，运行级受阻为空。 */ step: string
  /** 服务确认的故障分类。 */ category: TestFailureCategory
  /** 每轮一项，按发生时间倒序。 */ occurrences: TestFailureOccurrence[]
  /** 通过关联复测覆盖失败后提供。 */ resolved?: TestFailureOccurrence
}

/** 环境确认的实际部署版本。 */
export interface TestDeploymentEvidence {
  /** 目标环境读回的版本。 */ version: string
  /** 取得版本证据的同源路径。 */ path: string
  /** 读回时间。 */ checkedAt: string
}

/** 顺序编排中的缺口类别。 */
export enum TestFlowIssueKind {
  /** 可编辑草稿尚缺用例引用。 */ MissingMember = 'missing_member',
  /** 引用属于较晚的环节。 */ ForwardOutput = 'forward_output',
  /** 开始前需要提供的输入。 */ RunInput = 'run_input'
}

/** 一个环节的参数、可绑定输出和缺口。 */
export interface TestFlowMemberInspection {
  /** 此用例会使用的变量。 */ inputs: string[]
  /** 本环节提供的变量。 */ outputs: string[]
  /** 在此环节前已就绪的输出。 */ upstream: string[]
  /** 环节内可以操作的缺口。 */ issues: { kind: TestFlowIssueKind; message: string }[]
}

/** 有序草稿的入参和静态校验结果。 */
export interface TestFlowInspection {
  /** 按编辑器顺序映射的环节。 */ members: TestFlowMemberInspection[]
  /** 运行前要填写的变量。 */ inputs: string[]
}

/** 规则所用固定套件及变更依据的实际执行清单。 */
export interface TestRunSelection {
  /** 是否回退至完整套件。 */ full: boolean
  /** 保存进报告的选测原因。 */ reasons: string[]
  /** 选中的套件成员及其版本。 */ items: {
    id: string
    version: number
    name: string
    reason: string
  }[]
}

/** 自动运行使用已保存的回归套件和测试环境。 */
export interface TestRule {
  /** 规则身份，新规则为空。 */ id: string
  /** 显示名称。 */ name: string
  /** 启用状态。 */ enabled: boolean
  /** 支持的规则触发类型。 */ trigger: Exclude<
    TestTrigger,
    TestTrigger.Manual | TestTrigger.LocatorRetest
  >
  /** 周期分钟数，非定时为零。 */ interval: number
  /** 选中的套件和测试环境。 */ start: TestStart
  /** 最近一次触发时间。 */ lastRun: string
  /** 部署或 CI 关联的开发任务，常规回归时为空。 */ taskId?: string
}

/** 可关联开发测试任务的持久化窗口。 */
export interface TestConversationLink {
  /** 来源工作台。 */ kind: TestSource
  /** 持久化窗口身份。 */ sessionId: string
  /** 已关联任务标识，空时未关联。 */ taskId: string
  /** 当前窗口停收。 */ disabled: boolean
}

/** 已确认规则的用例核对状态。 */
export enum TestCoverage {
  /** 等待确认预期。 */ Clarify = 'clarify',
  /** 等待后台核对。 */ Pending = 'pending',
  /** 已确认，等待发起生成。 */ Uncovered = 'uncovered',
  /** 已有版本准确覆盖。 */ Existing = 'existing',
  /** 已生成独立建议稿。 */ Draft = 'draft',
  /** 单条生成失败，可重试。 */ Failed = 'failed'
}
/** 带原话和明确业务预期的验收规则。 */
export interface TestRequirement {
  /** 来源消息键或补录键。 */ id: string
  /** 原工作台。 */ kind: TestSource
  /** 原窗口身份。 */ sessionId: string
  /** 用户原话。 */ source: string
  /** 已确认的预期，未确认时为空。 */ expected: string
  /** 当前用例核对状态。 */ coverage: TestCoverage
  /** 已有关联用例或新建议稿 ID，未生成时为空。 */ assetId: string
  /** 修订前的用例关联，可空。 */ priorAssetId: string
  /** 核对时所用需求版本。 */ coverageRevision: number
  /** 本规则已确认的断言绑定，尚未核对时为空。 */ verification?: TestRuleVerification
  /** 供人工确认的可能覆盖。 */ candidates?: TestCoverageCandidate[]
  /** 后台尝试摘要及不可变提案身份。 */ attempts?: TestCoverageAttempt[]
  /** 人工编辑前已经生效的规则及用例引用。 */ history?: {
    revision: number
    expected: string
    assetId?: string
  }[]
  /** 待确认的可测试预期。 */ candidate?: string
  /** 之前对话的对应原文。 */ reference?: string
  /** 已有更正时标记为历史。 */ superseded?: boolean
  /** 来源资料 ID。 */ materialId?: string
  /** 来源文件相对路径。 */ materialName?: string
  /** Markdown 中从一开始的行号。 */ materialLine?: number
  /** 图文冲突的另一份资料。 */ conflictMaterialId?: string
  /** 冲突另一侧的相对文件名。 */ conflictMaterialName?: string
  /** 用户已明确核对当前预期。 */ userConfirmed?: boolean
  /** 跨会话更正时保留的测试点身份。 */ chatPointId?: string
}

/** 合法项目用例的可能覆盖关系。 */
export interface TestCoverageCandidate {
  /** 候选用例身份。 */ assetId: string
  /** 建议的已发布版本。 */ version: number
  /** 推荐原因。 */ reason: string
}

/** 单次后台确认核对的结算状态。 */
export enum TestCoverageAttemptState {
  /** 正常结算，可进入编辑。 */ Ready = 'ready',
  /** 生成或核对期间规则或手工内容已变。 */ Stale = 'stale',
  /** 单项失败，可按当前规则重试。 */ Failed = 'failed'
}

/** 后台生成记录的轻量版本摘要。 */
export interface TestCoverageAttempt {
  /** 冻结快照的身份。 */ id: string
  /** 此次工作结论。 */ state: TestCoverageAttemptState
  /** 生成时的业务预期版本。 */ ruleRevision: number
  /** 生成用的规则。 */ expected: string
  /** 写入结算时间。 */ finished: string
  /** 保存建议的资产，过期和失败时可空。 */ assetId?: string
  /** 当时读取的原资产，初次起草时可空。 */ priorAssetId?: string
  /** 当时读取的原草稿修订。 */ priorRevision?: number
}

/** 用于对照人工稿和建议的只读生成证据。 */
export interface TestCoverageDetail extends TestCoverageAttempt {
  /** 所属开发任务。 */ taskId: string
  /** 模型使用的修改前快照。 */ prior?: TestDefinition
  /** 实际生成的建议。 */ proposal?: TestDefinition
}

/** 浏览器提交的数据来源。 */
export enum TestMaterialKind {
  /** 文本需求。 */ Markdown = 'markdown',
  /** 原型图片。 */ Prototype = 'prototype'
}

/** 单个文件的后台状态。 */
export enum TestMaterialState {
  /** 等待分析。 */ Pending = 'pending',
  /** 已完成分析。 */ Ready = 'ready',
  /** 读取或模型分析发生错误。 */ Failed = 'failed'
}

/** 需求文件的公开索引。 */
export interface TestMaterial {
  /** 文件快照 ID。 */ id: string
  /** 目录内文件名。 */ name: string
  /** 文件类型。 */ kind: TestMaterialKind
  /** 当前处理状态。 */ state: TestMaterialState
  /** SHA-256，读取失败时为空。 */ digest: string
  /** 失败详情，正常时为空。 */ error: string
  /** 命名模型连接 ID，空沿用默认。 */ connection: string
}

/** 用户明确选中的文件上传。 */
export interface TestMaterialUpload {
  /** 目录内文件名。 */ name: string
  /** Base64 文件内容。 */ data: string
  /** 文件读取失败，Go 保留诊断记录。 */ unreadable: boolean
}

/** 多个开发窗口共享的验收任务。 */
export interface TestDevelopmentTask {
  /** 同一任务的稳定标识。 */ id: string
  /** 测试项目。 */ projectId: string
  /** 用户填写的任务名称。 */ name: string
  /** 默认验收环境。 */ environmentId: string
  /** 已确认规则版本，初始 0。 */ revision: number
  /** 可追溯的需求及待确认项。 */ requirements: TestRequirement[]
  /** 资料索引，旧任务未导入时为空。 */ materials?: TestMaterial[]
}

/** Go 的工作台索引快照，运行详情可独立刷新。 */
export interface TestingSnapshot {
  /** 正在生成测试草稿的项目，空值表示没有进行中的人工起草。 */ draftingProjects?: string[]
  /** 测试项目及环境。 */ projects: TestProject[]
  /** 用例、流程和套件。 */ assets: TestAsset[]
  /** 最近的运行记录。 */ runs: TestRun[]
  /** 自动规则。 */ rules: TestRule[]
  /** 开发任务。 */ tasks: TestDevelopmentTask[]
  /** 是否开启开发需求自动收集。 */ autoCollect: boolean
}

/** 开发会话侧栏的轻量索引，不下载运行和完整用例版本。 */
export interface TestConversationView {
  /** 当前窗口的关联和设置。 */ link: TestConversationLink
  /** 可选测试项目和环境。 */ projects: TestProject[]
  /** 可关联任务和用例核对情况。 */ tasks: TestDevelopmentTask[]
  /** 全局收集开关。 */ autoCollect: boolean
}

/** 即时浏览器画面，仅在本机运行期间有效。 */
export interface TestLiveFrame {
  /** 当前环节，从零开始。 */ batch: number
  /** 当前步骤，从零开始。 */ index: number
  /** 视口宽度，CSS 像素。 */ width: number
  /** 视口高度，CSS 像素。 */ height: number
  /** 遮挡可编辑字段后的 JPEG，Base64。 */ jpeg: string
  /** 本轮画面序号。 */ number: number
  /** 后端采集时间，ISO 时间。 */ captured: string
}

/** 当前等待的人工输入步骤，绑定准确的运行和步骤。 */
export interface TestManualPrompt {
  /** 当前唯一请求标识。 */ id: string
  /** 等待输入的环节，从零开始。 */ batch: number
  /** 等待输入的步骤，从零开始。 */ index: number
}

/** 本机服务提供的即时状态，不包含用户输入。 */
export interface TestLiveView {
  /** 当前运行是否可观察。 */ active: boolean
  /** 画面更新或清空后的序号。 */ frameVersion: number
  /** 自上次查询以来的画面，可为空。 */ frame?: TestLiveFrame
  /** 当前待输入步骤，可为空。 */ manual?: TestManualPrompt
}

/** 项目内独立元素文件，草稿和生效原文分开。 */
export interface ElementSource {
  /** 页面 ID，不含扩展名。 */ id: string
  /** 所属项目。 */ projectId: string
  /** 当前编辑原文。 */ text: string
  /** 生效原文，尚未发布时为空。 */ current: string
  /** 已读取的磁盘指纹。 */ fingerprint: string
  /** 已保存修订，首次为零。 */ revision: number
  /** 磁盘是否存在外部修改。 */ changed: boolean
  /** 直接或间接影响的资产。 */ references: string[]
  /** 重扫建议和冲突。 */ comparison?: string[]
  /** 上次扫描基线。 */ observed?: string
}

/** 同一环境和部署下的有效规则统计。 */
export interface EvidenceSummary {
  /** 当前总数。 */ total: number
  /** 已绑定有效断言。 */ covered: number
  /** 可执行数。 */ ready: number
  /** 有证据通过数。 */ passed: number
  /** 上轮不在范围内。 */ excluded: number
}
/** 服务端按实际执行顺序返回的可选成员断言。 */
export interface FlowAssertion {
  /** 稳定成员身份。 */ memberId: string
  /** 用例名称。 */ memberName: string
  /** V2 步骤身份。 */ assertionId: string
  /** 断言名称。 */ name: string
  /** 实际下标。 */ index: number
  /** 本次核对依据。 */ digest: string
}

/** 可移植 YAML 的预检或确认结果，不含本机权限。 */
export interface DefinitionPreview {
  /** 交换原文。 */ text: string
  /** 目标和原文的校验摘要，导出时为空。 */ token: string
  /** 已校验的各相对路径。 */ paths: string[]
  /** 写入成功时为真。 */ imported: boolean
}

/** 主 Bot 群验收状态，准备和验收分开结算。 */
export enum HandoffPhase {
  /** 尚未发起。 */ Idle = 'idle',
  /** 等待两个主任务。 */ Preparing = 'preparing',
  /** 等待用户确认。 */ Ready = 'ready',
  /** 等待真实报告。 */ Running = 'running',
  /** 等待缺陷分享。 */ Defect = 'defect',
  /** 等待修复交付。 */ Repairing = 'repairing',
  /** 全部验收通过。 */ Passed = 'passed',
  /** 需要人工处理。 */ Blocked = 'blocked',
  /** 正在核对停止。 */ Stopping = 'stopping',
  /** 不再派发。 */ Stopped = 'stopped'
}
/** 仅工作台可以提交的交接操作。 */
export enum HandoffAction {
  /** 读取当前状态。 */ Read = 'read',
  /** 确认分享需求。 */ Begin = 'begin',
  /** 确认单次运行。 */ Confirm = 'confirm',
  /** 批准本次修复。 */ Repair = 'repair',
  /** 停止或拒绝。 */ Stop = 'stop'
}
/** 绑定当前群、原会话及测试任务的指令。 */
export interface HandoffCommand {
  /** 本次操作。 */ action: HandoffAction
  /** 群身份。 */ groupId: string
  /** 会话身份。 */ conversationId: string
  /** 已关联任务。 */ testTaskId: string
  /** 当前协作修订号。 */ revision: number
  /** 开发成员。 */ developerId?: string
  /** 测试成员。 */ testerId?: string
  /** 明确分享的内容。 */ brief?: string
  /** 自动分享授权。 */ auto?: boolean
  /** 1 至 2 次。 */ limit?: number
  /** 1 至 30 分钟。 */ minutes?: number
  /** 当前验收预览。 */ token?: string
  /** 非敏感运行输入。 */ parameters?: Record<string, string>
}
/** 仅展示当前协作引用，运行证据在原报告内读取。 */
export interface HandoffRecord {
  /** 仅供本机用户核对，不随成员任务发送。 */ detail?: string
  /** 正在提交主对话摘要。 */ receiptPending?: boolean
  /** 当前阶段。 */ phase: HandoffPhase
  /** 服务端截止时间，ISO 8601，仅在协作期间展示。 */ deadline: string
  /** 已批准的修复总次数。 */ limit: number
  /** 本次是否已批准自动分享失败位置。 */ auto: boolean
  /** 乐观锁。 */ revision: number
  /** 等待或终止原因。 */ note: string
  /** 可分享内容。 */ share: string
  /** 任务版本。 */ requirementRevision: number
  /** 上次部署。 */ deploymentVersion: string
  /** 当前运行。 */ testRunId: string
  /** 经核对的原消息身份和接收人。 */ jobs: {
    /** 主 Bot 任务号。 */ taskId: string
    /** 群成员。 */ memberId: string
    /** Graph 运行号，尚未领取时为空。 */ graphRunId: string
  }[]
}
