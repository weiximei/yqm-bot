/**
 * AI 测试工作台同源服务适配器。复用本机请求超时及 AbortSignal，不维护共享状态。
 * 调用方负责取消过时请求。结构异常与未知业务枚举统一拒绝。
 * @example
 * import { testing } from '@/services/testing'
 * const snapshot = await testing.snapshot(new AbortController().signal)
 */
import { Method, object, request } from './local-request'
import {
  TestBrowserIssue,
  TestBrowserRecoveryAction,
  TestBrowserRecoveryPhase,
  TestBusinessExecution,
  type TestBrowserRecovery,
  type TestBrowserRecoveryAdvice
} from './testing-browser-recovery'
import {
  AssetKind,
  HandoffPhase,
  type HandoffCommand,
  type HandoffRecord,
  TestAction,
  TestCaseDraftField,
  TestDraftJobStatus,
  TestDraftStage,
  type TestDraftJob,
  TestDraftDataKind,
  TestFailureCategory,
  type TestFailureGroup,
  type TestCaseDraftAnswer,
  TestCoverage,
  TestCoverageAttemptState,
  TestLocator,
  TestLocatorRepairState,
  TestOutcome,
  TestPhase,
  TestFlowIssueKind,
  TestSource,
  TestTrigger,
  TestViewport,
  TestStepDelay,
  TestBrowserMode,
  TestBrowserSelection,
  TestMaterialKind,
  TestMaterialState,
  type TestScriptChoice,
  type TestMaterialUpload,
  type TestMaterialDirectory,
  type TestMaterialDirectorySelection,
  type TestLiveView,
  type FlowAssertion,
  type DefinitionPreview,
  type ElementSource,
  type TestAsset,
  type TestAssetYAMLEdit,
  type TestAssetYAMLForm,
  type TestAssetYAMLPreview,
  type TestAssetYAMLSource,
  type TestBaseline,
  type TestConversationLink,
  TestProposalState,
  type TestConversationRun,
  type TestConversationRunProgress,
  type TestConversationView,
  type TestCoverageDetail,
  type TestDevelopmentTask,
  type TestDraftPage,
  type TestFlowDraftSource,
  type TestFlowInspection,
  type TestMember,
  type TestRunSelection,
  type TestProject,
  type TestResult,
  type TestRule,
  type TestRuleVerification,
  type TestRun,
  type TestStart,
  type TestTaskAcceptance,
  type TestingSnapshot
} from './testing-types'
import {
  TestBrowserLogin,
  TestLocatorIssue,
  TestProjectKind,
  TestRecordingState,
  type TestRecording,
  type TestRecordingControl,
  type TestRecordingRequest
} from './testing-recording'

/** 本机接口固定前缀。 */
const path = '/api/v1/testing'

/** 字段检查函数，解析前检验不受信 API 数据。 */
type Check = (value: unknown) => boolean

/** 校验 JSON 字符串。
 * @param value 未信任字段。
 * @returns 字符串判定。
 */
export const string: Check = (value) => typeof value === 'string'
/** 校验 JSON 布尔。
 * @param value 未信任字段。
 * @returns 布尔判定。
 */
const bool: Check = (value) => typeof value === 'boolean'
/** 校验安全整数。
 * @param value 未信任字段。
 * @returns 非负安全整数判定。
 */
export const integer: Check = (value) =>
  typeof value === 'number' && Number.isSafeInteger(value) && value >= 0

/** 构造字段校验器。
 * @param shape 字段名到校验函数。
 * @returns 对象字段检查函数。
 */
export const record =
  (shape: Record<string, Check>): Check =>
  (value) => {
    const input = object(value)
    return !!input && Object.entries(shape).every(([name, check]) => check(input[name]))
  }

/** 构造列表校验器。
 * @param check 元素校验。
 * @returns 列表校验。
 */
export const array =
  (check: Check): Check =>
  (value) =>
    Array.isArray(value) && value.every(check)

/** 构造枚举值白名单。
 * @param choices 枚举定义。
 * @returns 字符串成员校验，不匹配即失败。
 */
export const choice = (choices: Record<string, string>): Check => {
  const allowed = new Set(Object.values(choices))
  return (value) => typeof value === 'string' && allowed.has(value)
}

/** 输入和环节绑定仅包含字段到测试文本。 */
const dictionary: Check = (value) => {
  const input = object(value)
  return !!input && Object.values(input).every(string)
}
/** 脚本冻结身份的 JSON 字段。 */
const scriptFields = { id: string, revision: string }
/** 脚本冻结引用校验。 */
const script = record(scriptFields)
/** 可选脚本名称及冻结引用校验。 */
const scriptChoice = record({ ...scriptFields, name: string })
/** 任务资料索引校验。 */
const material = record({
  id: string,
  name: string,
  kind: choice(TestMaterialKind),
  state: choice(TestMaterialState),
  digest: string,
  error: string,
  connection: string
})
/** 环境 JSON 结构。 */
const environment = record({
  id: string,
  name: string,
  url: string,
  version: string,
  versionPath: (value) => value === undefined || string(value),
  account: string,
  conditions: string,
  credentialRef: (value) => value === undefined || string(value),
  login: (value) => value === undefined || choice(TestBrowserLogin)(value),
  viewport: (value) => value === undefined || choice(TestViewport)(value)
})
/** 项目 JSON 结构。 */
const project = record({
  id: string,
  revision: integer,
  name: string,
  description: string,
  directory: (value) => value === undefined || string(value),
  workspaceId: (value) => value === undefined || string(value),
  kind: (value) => value === undefined || choice(TestProjectKind)(value),
  environments: array(environment)
})
/** 关联目录的一层结果及后续请求所用的公共登记修订。 */
const materialDirectory = record({
  path: string,
  parent: string,
  directories: array(record({ name: string, path: string })),
  workspaceName: string,
  workspaceVersion: integer,
  truncated: bool
})
/** 浏览器步骤 JSON 结构。 */
const step = record({
  id: (value) => value === undefined || string(value),
  name: string,
  action: choice(TestAction),
  phase: choice(TestPhase),
  target: string,
  scope: string,
  value: string,
  output: string,
  locator: (value) => value === undefined || choice(TestLocator)(value),
  role: (value) => value === undefined || string(value),
  scopeLocator: (value) => value === undefined || choice(TestLocator)(value),
  scopeRole: (value) => value === undefined || string(value),
  frames: (value) => value === undefined || array(string)(value),
  pagePath: (value) => value === undefined || string(value),
  expectedStatus: (value) => value === undefined || integer(value)
})
/** 允许 Go 零值 slice 和 map 返回 null。 */
const optional =
  (check: Check): Check =>
  (value) =>
    value === null || check(value)
/** 新增字段可以省略，存在时严格检查类型。
 * @param check 字段校验器。
 * @returns 旧协议缺省或字段有效时通过。
 */
const omitted =
  (check: Check): Check =>
  (value) =>
    value === undefined || check(value)
/** 步间停留必须是约定的三个毫秒值，旧快照允许缺省。 */
const stepDelay: Check = (value) =>
  value === undefined ||
  value === TestStepDelay.Normal ||
  value === TestStepDelay.OneSecond ||
  value === TestStepDelay.TwoSeconds
/** 可选的已核验草稿数据来源。 */
const draftDataSources = array(
  record({
    kind: choice(TestDraftDataKind),
    step: (value) => value === undefined || integer(value),
    member: (value) => value === undefined || integer(value),
    assetId: (value) => value === undefined || string(value),
    revision: (value) => value === undefined || integer(value),
    version: (value) => value === undefined || integer(value),
    name: (value) => value === undefined || string(value),
    output: (value) => value === undefined || string(value),
    environmentId: (value) => value === undefined || string(value)
  })
)

/** 完整测试内容。 */
const definition = record({
  sourceId: omitted(string),
  name: string,
  goal: string,
  module: string,
  dependencies: optional(array(string)),
  stepDelayMs: stepDelay,
  steps: optional(array(step)),
  members: optional(
    array(
      record({
        id: string,
        version: integer,
        memberId: omitted(string),
        bindings: optional(dictionary),
        purpose: (value) => value === undefined || string(value)
      })
    )
  ),
  script: (value) => value === undefined || script(value),
  dataSources: (value) => value === undefined || draftDataSources(value)
})
/** 原文读取结果校验，语法错误由编辑器交给预览接口处理。 */
const assetYAMLSource = record({
  text: string,
  fingerprint: string,
  revision: integer,
  changed: bool,
  path: string
})
/** 原文转换结果校验，与结构化用例执行字段一致。 */
const assetYAMLPreview = record({ text: string, draft: definition })
/** 已保存资产及版本。 */
const asset = record({
  id: string,
  projectId: string,
  revision: integer,
  kind: choice(AssetKind),
  draft: definition,
  reused: (value) => value === undefined || bool(value),
  draftGaps: (value) =>
    value === undefined ||
    array(record({ step: integer, field: choice(TestCaseDraftField) }))(value),
  current: (value) => value === undefined || record({ revision: integer, definition })(value),
  versions: array(record({ number: integer, created: string, definition }))
})
/** 同一人工生成请求已实际进入的阶段及终态。 */
const draftJob = record({
  id: string,
  projectId: string,
  kind: choice(AssetKind),
  status: choice(TestDraftJobStatus),
  stages: array(record({ stage: choice(TestDraftStage), at: string })),
  updatedAt: string,
  asset: (value) => value === undefined || asset(value),
  error: (value) => value === undefined || string(value)
})
/** 启动请求和报告快照。 */
const start = record({
  projectId: string,
  environmentId: string,
  assetId: string,
  version: integer,
  current: (value) => value === undefined || bool(value),
  viewport: choice(TestViewport),
  parameters: optional(dictionary),
  trace: (value) => value === undefined || bool(value),
  stepDelayMs: stepDelay,
  browserMode: (value) => value === undefined || choice(TestBrowserMode)(value),
  browser: (value) => value === undefined || choice(TestBrowserSelection)(value),
  requestId: (value) => value === undefined || string(value),
  acceptanceToken: (value) => value === undefined || string(value),
  ruleIds: (value) => value === undefined || array(string)(value)
})
/** 百分比检查，排除非数值与边界越界。 */
const percent: Check = (value) => typeof value === 'number' && value >= 0 && value <= 100
/** 已核验基准证据引用。 */
const baseline = record({
  batch: integer,
  index: integer,
  runId: string,
  artifact: string,
  tolerance: percent
})
/** 截图比较响应。 */
const comparison = record({ percent: optional(percent), diff: string })
/** 当前定位或断言诊断。 */
const diagnostic = record({
  issue: (value) => value === undefined || choice(TestLocatorIssue)(value),
  count: integer,
  actionable: bool
})
/** 步骤报告 JSON 结构。 */
const result = record({
  batch: integer,
  index: integer,
  status: choice(TestOutcome),
  actual: string,
  artifact: string,
  capturedAt: (value) => value === undefined || string(value),
  comparison: (value) => value === undefined || comparison(value),
  diagnostic: (value) => value === undefined || diagnostic(value)
})
/** 规则断言绑定同时校验规则版本、用例身份及有序步骤下标。 */
const verification = record({
  memberId: omitted(string),
  digest: omitted(string),
  assertions: omitted(array(string)),
  assetId: string,
  version: integer,
  revision: integer,
  ruleRevision: integer,
  steps: array(integer)
})
/** 后台生成的状态、引用及版本证据。 */
const attemptFields = {
  id: string,
  state: choice(TestCoverageAttemptState),
  ruleRevision: integer,
  expected: string,
  finished: string,
  assetId: (value: unknown) => value === undefined || string(value),
  priorAssetId: (value: unknown) => value === undefined || string(value),
  priorRevision: (value: unknown) => value === undefined || integer(value)
}
/** 有权限的任务查看完整只读提案。 */
const coverageDetail = record({
  ...attemptFields,
  taskId: string,
  prior: (value) => value === undefined || definition(value),
  proposal: (value) => value === undefined || definition(value)
})
/** 可核验的需求规则与来源。 */
const requirement = record({
  id: string,
  kind: choice(TestSource),
  sessionId: string,
  source: string,
  expected: string,
  coverage: choice(TestCoverage),
  assetId: string,
  priorAssetId: string,
  coverageRevision: integer,
  verification: (value) => value === undefined || verification(value),
  candidates: (value) =>
    value === undefined ||
    array(record({ assetId: string, version: integer, reason: string }))(value),
  attempts: (value) => value === undefined || array(record(attemptFields))(value),
  history: (value) =>
    value === undefined ||
    array(
      record({
        revision: integer,
        expected: string,
        assetId: (item) => item === undefined || string(item)
      })
    )(value),
  candidate: (value) => value === undefined || string(value),
  reference: (value) => value === undefined || string(value),
  superseded: (value) => value === undefined || bool(value),
  materialId: (value) => value === undefined || string(value),
  materialName: (value) => value === undefined || string(value),
  materialLine: (value) => value === undefined || integer(value),
  conflictMaterialId: (value) => value === undefined || string(value),
  conflictMaterialName: (value) => value === undefined || string(value),
  userConfirmed: (value) => value === undefined || bool(value),
  chatPointId: (value) => value === undefined || string(value)
})

/** 预览和报告共用的规则归属与候补原因。 */
const acceptanceFields = {
  requirement,
  included: bool,
  evidence: (value: unknown) =>
    value === undefined || array(record({ batch: integer, index: integer }))(value),
  reason: (value: unknown) => value === undefined || string(value)
}

/** 任务预览和已运行消息都使用当前部署的逐规则计数。 */
const evidenceSummary = record({
  total: integer,
  covered: integer,
  ready: integer,
  passed: integer,
  excluded: integer
})
/** 任务验收预览索引与冻结令牌。 */
const taskAcceptance = record({
  summary: omitted(evidenceSummary),
  token: string,
  revision: integer,
  environment,
  items: array(
    record({
      ...acceptanceFields,
      outcome: omitted(choice(TestOutcome)),
      lastRun: omitted(string),
      name: string,
      version: integer,
      revision: integer,
      parameters: array(string)
    })
  )
})

/** 会话报告仅接收可公开字段，运行和步骤使用相同的状态枚举。 */
const conversationRunProgress = record({
  waiting: (v) => v === undefined || bool(v),
  id: string,
  reportPath: (value) => typeof value === 'string' && value.startsWith('/?'),
  status: choice(TestOutcome),
  completed: integer,
  total: integer,
  current: string,
  steps: array(record({ name: string, status: choice(TestOutcome) }))
})

/** 会话提案可处于识别中、待确认、有阻塞或已提交。 */
const conversationRun = record({
  summary: omitted(evidenceSummary),
  state: (v) => v === undefined || choice(TestProposalState)(v),
  projectName: (v) => v === undefined || string(v),
  selectable: (v) => v === undefined || bool(v),
  effects: (value) => value === undefined || array(string)(value),
  previous: (value) => value === undefined || string(value),
  viewport: (value) => value === undefined || choice(TestViewport)(value),
  id: string,
  messageId: string,
  checking: bool,
  issue: (value) => value === undefined || string(value),
  taskName: (value) => value === undefined || string(value),
  preview: (value) => value === undefined || taskAcceptance(value),
  run: (value) => value === undefined || conversationRunProgress(value)
})

/** 有序流程缺口及后端可验证的参数来源。 */
const flowInspection = record({
  inputs: array(string),
  members: array(
    record({
      inputs: array(string),
      outputs: array(string),
      upstream: array(string),
      issues: array(record({ kind: choice(TestFlowIssueKind), message: string }))
    })
  )
})
/** 可只读预览的实际选测清单。 */
const runSelection = record({
  full: bool,
  reasons: array(string),
  items: array(record({ id: string, version: integer, name: string, reason: string }))
})
/** 本轮实际部署版本的回读证据。 */
const deployment = record({ version: string, path: string, checkedAt: string })

/** 校验实际渠道，自动选择只能用于请求。 */
const browserKind: Check = (value) =>
  value === TestBrowserSelection.Chromium ||
  value === TestBrowserSelection.Chrome ||
  value === TestBrowserSelection.Edge

/** 已启动浏览器的具体渠道和有限版本号。 */
const browserRuntime = record({
  kind: browserKind,
  version: (value) => typeof value === 'string' && value.length > 0 && value.length <= 40
})

/** 对外公开的故障分类、说明和候选尝试。 */
const browserFailure = record({
  issue: choice(TestBrowserIssue),
  message: string,
  attempts: (value) =>
    value === undefined ||
    array(record({ kind: browserKind, issue: choice(TestBrowserIssue) }))(value)
})

/** 维护操作的持久进度，带实际空白页验证结果。 */
const browserRecovery = record({
  id: string,
  taskId: (value) => value === undefined || string(value),
  action: choice(TestBrowserRecoveryAction),
  phase: choice(TestBrowserRecoveryPhase),
  selection: (value) => value === undefined || choice(TestBrowserSelection)(value),
  mode: (value) => value === undefined || choice(TestBrowserMode)(value),
  browser: (value) => value === undefined || browserRuntime(value),
  failure: (value) => value === undefined || browserFailure(value),
  confirm: bool
})

/** 可安全展示为纯文本的模型诊断输出。 */
const recoveryAdvice = record({ explanation: string, suggestions: array(string) })

/** 持久运行报告结构。 */
const run = record({
  id: string,
  start,
  browser: (value) => value === undefined || browserRuntime(value),
  browserFailure: (value) => value === undefined || browserFailure(value),
  browserRecovery: (value) => value === undefined || browserRecovery(value),
  business: (value) => value === undefined || choice(TestBusinessExecution)(value),
  stepDelayMs: stepDelay,
  environment,
  deployment: (value) => value === undefined || deployment(value),
  name: string,
  status: choice(TestOutcome),
  locatorRepair: (value) =>
    value === undefined ||
    record({
      state: choice(TestLocatorRepairState),
      retestRunId: (id) => id === undefined || string(id),
      retestIssue: (issue) => issue === undefined || string(issue),
      changes: (items) =>
        items === undefined ||
        array(
          record({
            assetId: string,
            batch: integer,
            index: integer,
            before: string,
            after: string
          })
        )(items)
    })(value),
  retestedDrafts: (value) =>
    value === undefined || array(record({ assetId: string, revision: integer }))(value),
  activatedDrafts: (value) =>
    value === undefined || array(record({ assetId: string, revision: integer }))(value),
  trigger: choice(TestTrigger),
  created: string,
  finished: optional(string),
  previous: string,
  error: string,
  batches: array(
    record({
      name: string,
      reset: bool,
      bindings: optional(dictionary),
      steps: array(step),
      dataSources: (value) => value === undefined || draftDataSources(value),
      version: (value) => value === undefined || integer(value),
      revision: (value) => value === undefined || integer(value),
      currentRevision: (value) => value === undefined || integer(value)
    })
  ),
  results: array(result),
  rationale: optional(array(string)),
  taskId: string,
  taskRevision: integer,
  baselines: (value) => value === undefined || optional(array(baseline))(value),
  traces: (value) =>
    value === undefined || optional(array(record({ batch: integer, name: string })))(value),
  suite: (value) => value === undefined || bool(value),
  acceptance: (value) => value === undefined || optional(array(record(acceptanceFields)))(value)
})
/** 定时与外部触发规则结构。 */
const rule = record({
  id: string,
  name: string,
  trigger: (value) =>
    value === TestTrigger.Schedule || value === TestTrigger.Deployment || value === TestTrigger.CI,
  start,
  enabled: bool,
  interval: integer,
  lastRun: string,
  taskId: (value) => value === undefined || string(value)
})
/** 联动任务及需求来源结构。 */
const task = record({
  id: string,
  name: string,
  projectId: string,
  environmentId: string,
  revision: integer,
  requirements: array(requirement),
  materials: (value) => value === undefined || array(material)(value)
})
/** 当前共享窗口关联结构。 */
const link = record({ kind: choice(TestSource), sessionId: string, taskId: string, disabled: bool })
/** 无大体积用例和运行记录的会话侧栏数据。 */
const conversation = record({
  link,
  projects: array(project),
  tasks: array(task),
  autoCollect: bool
})
/** 此运行的即时画面合约，后端在未变化时省略画面。 */
const liveFrame = record({
  batch: integer,
  index: integer,
  width: integer,
  height: integer,
  jpeg: string,
  number: integer,
  captured: string
})
/** 等待用户输入的环节与步骤。 */
const manualPrompt = record({ id: string, batch: integer, index: integer })
/** 即时状态的运行时校验。 */
const liveView = record({
  active: bool,
  frameVersion: integer,
  frame: (value) => value === undefined || liveFrame(value),
  manual: (value) => value === undefined || manualPrompt(value)
})

/** 即时录制快照结构，刷新时可只接收新版帧。 */
const recording = record({
  id: string,
  state: choice(TestRecordingState),
  projectId: string,
  environmentId: string,
  viewport: choice(TestViewport),
  path: string,
  steps: array(step),
  targets: array(record({ step, diagnostic })),
  error: (value) => value === undefined || string(value),
  frame: (value) => value === undefined || liveFrame(value),
  asset: (value) => value === undefined || asset(value)
})
/** 全局收集配置。 */
const settings = record({ autoCollect: bool })
/** 工作台索引。 */
const snapshot = record({
  draftingProjects: (value) => value === undefined || array(string)(value),
  projects: array(project),
  assets: array(asset),
  runs: array(run),
  rules: array(rule),
  tasks: array(task),
  autoCollect: bool
})

/** 读取 API 并应用对应形状校验。
 * @param url 相对于测试 API 的路径。
 * @param method 请求方法。
 * @param signal 生命周期取消。
 * @param check 返回值校验。
 * @param data 可选请求体。
 * @param timeout 可选请求预算，单位毫秒。
 * @returns 已检查的响应。
 * @throws 请求失败、取消、超时或响应不符合契约。
 */
async function call<T>(
  url: string,
  method: Method,
  signal: AbortSignal,
  check: Check,
  data?: object,
  timeout?: number
): Promise<T> {
  const value = await request(path + url, method, signal, data, timeout)
  if (!check(value)) throw new Error('本机测试服务返回了无法识别的数据。')
  return value as T
}

/** 聚合和恢复证据只返回报告索引及结构化分类。 */
const failureOccurrence = record({ runId: string, at: string, version: string })
/** 本机失败聚合返回的单组结果。 */
const failureGroup = record({
  id: string,
  projectId: string,
  environment: string,
  case: string,
  step: string,
  category: choice(TestFailureCategory),
  occurrences: array(failureOccurrence),
  resolved: (value) => value === undefined || failureOccurrence(value)
})

/** 生成安全的接口路径段。 */
const segment = encodeURIComponent

/** 统一测试 API。所有方法均由调用方传入取消信号，失败通过 Promise 拒绝。 */
export const testing = {
  /** 读取或推进主 Bot 群内交接。服务端负责权限及终态。
   * @param command 用户确认的动作及修订。
   * @param signal 离开时取消等待。
   * @returns 最新状态，过期或无权时拒绝。
   * @example
   * import { testing } from '@/services/testing'
   * import { HandoffAction } from '@/services/testing-types'
   * const controller = new AbortController()
   * await testing.handoff({action: HandoffAction.Read, groupId, conversationId, testTaskId, revision: 0}, controller.signal)
   * // 离开页面时调用 controller.abort()，不会停止服务端任务。
   */
  handoff: (command: HandoffCommand, signal: AbortSignal) =>
    call<HandoffRecord>(
      '/handoffs',
      Method.Post,
      signal,
      record({
        phase: choice(HandoffPhase),
        deadline: string,
        limit: integer,
        auto: bool,
        detail: omitted(string),
        receiptPending: omitted(bool),
        revision: integer,
        note: string,
        share: string,
        requirementRevision: integer,
        deploymentVersion: string,
        testRunId: string,
        jobs: array(record({ taskId: string, memberId: string, graphRunId: string }))
      }),
      command,
      20000
    ),
  /** 读取近期同类失败与已核验的复测结果。
   * @param projectId 已选项目，空字符串读取全局。
   * @param signal 离开列表时取消查询。
   * @returns 按最近一次失败排序的组。
   */
  failureGroups: (projectId: string, signal: AbortSignal) =>
    call<TestFailureGroup[]>(
      '/failure-groups?project=' + segment(projectId),
      Method.Get,
      signal,
      array(failureGroup)
    ),
  /**读取可交给研发的脱敏文本。
   * @param id 持久报告身份。
   * @param signal 关闭预览时取消读取。
   * @param step 原报告中的具体结果坐标，省略时读取首个实际失败。
   * @returns 与复制内容一致的纯文本对象。
   */
  defectSummary: (id: string, signal: AbortSignal, step?: Pick<TestResult, 'batch' | 'index'>) => {
    const query = step
      ? '?' + new URLSearchParams({ batch: String(step.batch), index: String(step.index) })
      : ''
    return call<{ text: string; reportPath: string }>(
      `/runs/${segment(id)}/defect-summary${query}`,
      Method.Get,
      signal,
      record({ text: string, reportPath: string })
    )
  },
  /** 打开受控浏览器。
   * @param value 已登记环境与录制用途。
   * @param signal 调用取消。
   * @returns 初始化会话。
   */
  startRecording: (value: TestRecordingRequest, signal: AbortSignal) =>
    call<TestRecording>('/recordings', Method.Post, signal, recording, value),
  /** 获取会话状态和新版帧。
   * @param id 会话身份。
   * @param after 已显示的帧序号。
   * @param signal 调用取消。
   * @returns 当前快照。
   */
  recording: (id: string, after: number, signal: AbortSignal) =>
    call<TestRecording>(`/recordings/${segment(id)}?after=${after}`, Method.Get, signal, recording),
  /** 发送一次正常浏览器操作。
   * @param id 会话身份。
   * @param value 有界操作。
   * @param signal 调用取消。
   * @returns 操作后的实际快照。
   */
  controlRecording: (id: string, value: TestRecordingControl, signal: AbortSignal) =>
    call<TestRecording>(
      `/recordings/${segment(id)}/control`,
      Method.Post,
      signal,
      recording,
      value,
      30000
    ),
  /** 离开流程时回收浏览器。
   * @param id 会话身份。
   * @param signal 调用取消。
   * @returns 受理停止后的空响应。
   */
  stopRecording: (id: string, signal: AbortSignal) =>
    call<unknown>(`/recordings/${segment(id)}/stop`, Method.Post, signal, record({}), {}),
  /** 将已通过试跑且尚无变化的草稿保存为当前用例。
   * @param id 试跑报告。
   * @param signal 调用取消。
   * @returns 当前可执行的用例。
   */
  saveTested: (id: string, signal: AbortSignal) =>
    call<TestAsset>(`/runs/${segment(id)}/save-tested`, Method.Post, signal, asset, {}),
  /** 使用原输入运行刚保存的当前用例。
   * @param id 原报告。
   * @param revision 刚保存的当前定义修订。
   * @param signal 调用取消。
   * @returns 保留原运行引用的新报告。
   */
  retestRevision: (id: string, revision: number, signal: AbortSignal) =>
    call<TestRun>(`/runs/${segment(id)}/revision-retest`, Method.Post, signal, run, { revision }),
  /** 查询环境地址对应的凭据别名。
   * @param address 测试环境的 HTTP(S) 地址。
   * @param signal 生命周期取消。
   * @returns 可选的引用名称，不包含实际凭据。
   */
  credentialRefs: (address: string, signal: AbortSignal) =>
    call<string[]>(
      `/credential-refs?address=${segment(address)}`,
      Method.Get,
      signal,
      array(string)
    ),

  /** 加载本机登记的正式脚本。
   * @param signal 请求的取消信号。
   * @returns 校验过的版本选项。
   */
  scripts: (signal: AbortSignal) =>
    call<TestScriptChoice[]>('/scripts', Method.Get, signal, array(scriptChoice)),
  /** 导入明确选择的目录资料。
   * @param id 所属任务。
   * @param files 有界文件内容和失败索引。
   * @param connection 分析连接 ID。
   * @param signal 请求的取消信号。
   * @returns 含资料进度的更新后任务。
   */
  importMaterials: (
    id: string,
    files: TestMaterialUpload[],
    connection: string,
    signal: AbortSignal
  ) =>
    call<TestDevelopmentTask>(
      `/tasks/${segment(id)}/materials`,
      Method.Post,
      signal,
      task,
      { files, connection },
      30_000
    ),
  /** 浏览任务项目关联的工作空间，只返回一层目录。
   * @param id 所属开发任务。
   * @param selection 预期关联、相对路径及已确认的登记修订。
   * @param signal 关闭或离开任务时取消请求。
   * @returns 已校验的目录层级，失败时拒绝。
   */
  materialDirectories: (
    id: string,
    selection: TestMaterialDirectorySelection,
    signal: AbortSignal
  ) =>
    call<TestMaterialDirectory>(
      `/tasks/${segment(id)}/materials/directories`,
      Method.Post,
      signal,
      materialDirectory,
      selection
    ),
  /** 导入关联工作空间内已确认的子目录。
   * @param id 所属开发任务。
   * @param selection 用户确认的相对目录和登记修订。
   * @param connection 分析连接，空值沿用默认。
   * @param signal 离开任务或关闭弹窗时取消请求。
   * @returns 受理后的任务，校验或读取失败时拒绝。
   */
  importMaterialDirectory: (
    id: string,
    selection: TestMaterialDirectorySelection,
    connection: string,
    signal: AbortSignal
  ) =>
    call<TestDevelopmentTask>(
      `/tasks/${segment(id)}/materials/import-directory`,
      Method.Post,
      signal,
      task,
      { ...selection, connection },
      30_000
    ),
  /** 重新分析已导入文件。
   * @param id 所属任务。
   * @param materialId 文件快照 ID。
   * @param connection 可选的分析连接。
   * @param signal 请求的取消信号。
   * @returns 已重新排队的任务。
   */
  retryMaterial: (id: string, materialId: string, connection: string, signal: AbortSignal) =>
    call<TestDevelopmentTask>(
      `/tasks/${segment(id)}/materials/${segment(materialId)}/retry`,
      Method.Post,
      signal,
      task,
      { connection }
    ),
  /** 生成受所属任务约束的资料预览地址。
   * @param id 所属任务。
   * @param materialId 文件 ID。
   * @returns 同源预览链接。
   */
  materialURL: (id: string, materialId: string) =>
    `/api/v1/testing/tasks/${segment(id)}/materials/${segment(materialId)}`,

  /** 读取工作台数据。
   * @param signal 生命周期取消。
   * @returns 已校验索引。
   */
  snapshot: (signal: AbortSignal) =>
    call<TestingSnapshot>('/snapshot', Method.Get, signal, snapshot),
  /** 读取活动运行的待输入项与人工填写时的现场静帧。
   * @param id 当前运行。
   * @param after 已收到的画面序号，用于增量读取。
   * @param signal 页面生命周期取消信号。
   * @returns 本机即时状态，无历史画面。
   */
  live: (id: string, after: number, signal: AbortSignal) =>
    call<TestLiveView>(
      `/runs/${segment(id)}/live?after=${after}`,
      Method.Get,
      signal,
      liveView,
      undefined,
      4000
    ),
  /** 订阅同源实时画面。网络中断由 EventSource 重连，终态或清理后释放订阅。
   * @param id 当前运行 ID。
   * @param onView 接收校验过的画面、清空和终态。
   * @param onError 通知连接异常，供页面显示反馈。
   * @returns 关闭订阅的函数，重复调用安全。
   */
  observeFrames: (
    id: string,
    onView: (value: TestLiveView) => void,
    onError: () => void
  ): (() => void) => {
    const source = new EventSource(`${path}/runs/${segment(id)}/live/frames`)
    source.onmessage = (event: MessageEvent<string>) => {
      try {
        const value: unknown = JSON.parse(event.data)
        if (!liveView(value)) {
          source.close()
          onError()
          return
        }
        const view = value as TestLiveView
        if (!view.active) source.close()
        onView(view)
      } catch {
        source.close()
        onError()
      }
    }
    source.onerror = onError
    return () => source.close()
  },
  /** 投递用户现场填写的短文本，不向报告保存。
   * @param runId 当前运行 ID。
   * @param promptId 待输入步骤 ID。
   * @param value 用户手动填写的文本。
   * @param signal 请求取消信号。
   * @returns 本机执行器已接收为准，实际结果由运行状态反映。
   */
  submitManual: (runId: string, promptId: string, value: string, signal: AbortSignal) =>
    call<Record<string, never>>(`/runs/${segment(runId)}/manual`, Method.Post, signal, record({}), {
      id: promptId,
      value
    }),
  /** 保存项目及其环境。
   * @param value 用户编辑草稿。
   * @param signal 取消信号。
   * @returns 已持久化的项目。
   */
  saveProject: (value: TestProject, signal: AbortSignal) =>
    call<TestProject>('/projects', Method.Put, signal, project, value),
  /** 用 Chromium 检查环境。
   * @param projectId 项目 ID。
   * @param environmentId 环境 ID。
   * @param signal 取消信号。
   * @returns 实际连接结果。
   */
  checkEnvironment: (projectId: string, environmentId: string, signal: AbortSignal) =>
    call<TestResult>(
      `/projects/${segment(projectId)}/environments/${segment(environmentId)}/check`,
      Method.Post,
      signal,
      result,
      {},
      30000
    ),
  /** 写入草稿，供编辑和试跑。
   * @param value 资产的当前编辑态。
   * @param signal 取消信号。
   * @param yaml 可选的用例原文修订与步骤位置。
   * @returns 已保存草稿的资产。
   */
  saveDraft: (value: TestAsset, signal: AbortSignal, yaml?: TestAssetYAMLEdit) =>
    call<TestAsset>('/assets', Method.Put, signal, asset, { asset: value, yaml }),
  /** 校验完整定义并保存为后续运行所用的当前脚本。
   * @param value 资产草稿和并发修订号。
   * @param signal 取消信号。
   * @param yaml 可选的用例原文修订与步骤位置。
   * @returns 已生效的资产，历史版本仍可读。
   */
  saveCurrentAsset: (value: TestAsset, signal: AbortSignal, yaml?: TestAssetYAMLEdit) =>
    call<TestAsset>('/assets', Method.Put, signal, asset, { asset: value, activate: true, yaml }),
  /** 按项目和用例身份读取可继续修复的 YAML 原文。
   * @param projectId 用例的项目 ID。
   * @param id 已保存用例 ID。
   * @param signal 取消信号。
   * @returns 原文、外部修改标记和并发令牌。
   */
  readAssetYAML: (projectId: string, id: string, signal: AbortSignal) =>
    call<TestAssetYAMLSource>(
      `/projects/${segment(projectId)}/assets/${segment(id)}/yaml`,
      Method.Get,
      signal,
      assetYAMLSource
    ),
  /** 本地项目定义导出及导入。
   * @param projectId 当前项目。
   * @param environmentId 本机目标环境。
   * @param text 导入原文，空表示导出。
   * @param token 明确确认的预览令牌。
   * @param signal 取消信号。
   * @returns 已核验结果，文件冲突、校验或持久化失败时拒绝。
   */
  definitions: (
    projectId: string,
    environmentId: string,
    text: string,
    token: string | undefined,
    signal: AbortSignal
  ) =>
    call<DefinitionPreview>(
      '/definitions',
      Method.Post,
      signal,
      record({ text: string, token: string, paths: array(string), imported: bool }),
      { projectId, environmentId, text, token }
    ),
  /** 请求正式编排的可选断言。
   * @param value 同项目编排资产。
   * @param signal 切换时取消。
   * @returns 已核对的坐标，依赖变化或未激活时拒绝。
   */
  flowAssertions: (value: TestAsset, signal: AbortSignal) =>
    call<FlowAssertion[]>(
      '/flow-assertions',
      Method.Post,
      signal,
      array(
        record({
          memberId: string,
          memberName: string,
          assertionId: string,
          name: string,
          index: integer,
          digest: string
        })
      ),
      { projectId: value.projectId, id: value.id }
    ),
  /** 读取或修改当前项目元素库，未明确保存时仅比较。
   * @param value 文件身份、修订及可选录制会话。
   * @param signal 组件生命周期。
   * @returns 最新文件，冲突或校验失败时拒绝。
   */
  elements: (
    value: Pick<ElementSource, 'id' | 'projectId'> &
      Partial<ElementSource> & {
        /** 受控扫描来源。 */ recordingId?: string
        /** 允许写入。 */ save?: boolean
        /** 激活当前稿。 */ activate?: boolean
      },
    signal: AbortSignal
  ) =>
    call<ElementSource>(
      '/elements',
      Method.Post,
      signal,
      record({
        id: string,
        projectId: string,
        text: string,
        current: string,
        fingerprint: string,
        revision: integer,
        changed: bool,
        references: array(string),
        comparison: omitted(array(string)),
        observed: omitted(string)
      }),
      value
    ),
  /** 校验输入原文，或把表单字段同步进原 YAML，不提交变更。
   * @param value 原文和可选的表单定义。
   * @param signal 取消信号。
   * @returns 校验后的原文和可编辑字段，语法或业务校验失败时请求拒绝。
   */
  previewAssetYAML: (value: TestAssetYAMLForm, signal: AbortSignal) =>
    call<TestAssetYAMLPreview>('/asset-yaml/preview', Method.Post, signal, assetYAMLPreview, value),
  /** 用已选 AI 连接起草资产，编排可一并生成缺失的用例。
   * @param value 项目与起草目标。
   * @param signal 取消信号。
   * @returns 可继续编辑的资产。
   */
  draft: (
    value: {
      projectId: string
      kind: AssetKind
      goal: string
      module: string
      connectionId: string
      page?: TestDraftPage
      /** 本轮请求和服务进度共用的身份。 */ requestId: string
      /** 继续补齐已保存资产，省略时新建。 */ resume?: TestFlowDraftSource
      /** 本轮单用例用户选择补齐的字段。 */ caseAnswers?: TestCaseDraftAnswer[]
      /** 本轮跳过关联源码，省略时自动按项目关联解析。 */ skipSource?: boolean
      /** 是否参考已有用例，缺省开启。 */ useExisting?: boolean
      /** 仅参考该环境允许的登记夹具。 */ fixtureEnvironmentId?: string
    },
    signal: AbortSignal
  ) => call<TestAsset>('/drafts', Method.Post, signal, asset, value, 125000),
  /** 读取指定项目的真实生成阶段，终态可恢复最近的结果。
   * @param projectId 原项目的身份。
   * @param requestId 本轮提交的查询 ID。
   * @param signal 关闭进度区块时停止读取。
   * @returns 已校验的服务进度，未知请求会拒绝。
   */
  draftProgress: (projectId: string, requestId: string, signal: AbortSignal) =>
    call<TestDraftJob>(
      `/projects/${segment(projectId)}/drafts/${segment(requestId)}`,
      Method.Get,
      signal,
      draftJob
    ),
  /** 核对顺序流程的参数与固定环境依赖。
   * @param projectId 当前项目。
   * @param members 当前编辑副本中的顺序引用。
   * @param signal 顺序修改或卸载时取消旧的核对。
   * @returns 可直接显示在对应环节的缺口和前序输出。
   */
  inspectFlow: (projectId: string, members: TestMember[], signal: AbortSignal) =>
    call<TestFlowInspection>('/flows/inspection', Method.Post, signal, flowInspection, {
      projectId,
      members
    }),
  /** 提交受控运行。
   * @param value 测试运行快照配置。
   * @param taskId 可选开发任务。
   * @param signal 取消等待，不取消已受理的运行。
   * @returns 已入队报告。
   */
  start: (value: TestStart, taskId: string, signal: AbortSignal) =>
    call<TestRun>('/runs', Method.Post, signal, run, { start: value, taskId }),
  /** 读取当前开发任务可运行的规则及环境。
   * @param id 开发任务 ID。
   * @param signal 任务切换或组件卸载时的取消信号。
   * @returns 服务器计算的验收范围，附后续提交用的令牌。
   */
  taskAcceptance: (id: string, signal: AbortSignal) =>
    call<TestTaskAcceptance>(
      `/tasks/${segment(id)}/acceptance`,
      Method.Get,
      signal,
      taskAcceptance
    ),
  /** 读取持久运行进度。
   * @param id 报告 ID。
   * @param signal 取消信号。
   * @returns 已确认的步骤快照。
   */
  run: (id: string, signal: AbortSignal) =>
    call<TestRun>(`/runs/${segment(id)}`, Method.Get, signal, run),
  /** 按当前会话读取可恢复的运行提案和公开步骤结果。
   * @param kind 当前对话来源，仅 Bot 或 Agent 可发起。
   * @param sessionId 已保存的会话。
   * @param signal 切换或隐藏对话时取消读取。
   * @returns 按最新提案优先排列的会话运行列表。
   */
  conversationRuns: (kind: TestSource, sessionId: string, signal: AbortSignal) =>
    call<TestConversationRun[]>(
      `/conversations/${kind}/${segment(sessionId)}/run-previews`,
      Method.Get,
      signal,
      array(conversationRun)
    ),
  /** 在同源卡片刷新快照或放弃提案，成功后由订阅重新读取。
   * @param kind 真实会话类别。
   * @param sessionId 当前会话。
   * @param id 服务器分配的提案。
   * @param body 所见令牌与调整范围或放弃意图。
   * @param signal 组件生命周期。
   * @returns 持久化状态，冲突或撤权时拒绝。
   */
  reviseProposal: (
    kind: TestSource,
    sessionId: string,
    id: string,
    body: {
      /** 所见版本。 */ token: string
      /** 用户拒绝。 */ reject: boolean
      /** 收窄的范围。 */ ruleIds?: string[]
    },
    signal: AbortSignal
  ) =>
    call<TestProposalState>(
      `/conversations/${kind}/${segment(sessionId)}/run-previews/${segment(id)}/revise`,
      Method.Post,
      signal,
      choice(TestProposalState),
      body
    ),
  /** 由确认卡提交任务验收。相同提案重试时读回同一次运行。
   * @param kind 当前对话来源。
   * @param sessionId 提案所属会话。
   * @param id 确认所针对的提案。
   * @param token 当前预览令牌。
   * @param parameters 用户明确填写的本轮参数。
   * @param signal 取消当前界面等待，服务受理后继续运行。
   * @returns 已确认的运行号和初始状态，提交失败会拒绝。
   */
  confirmConversationRun: (
    kind: TestSource,
    sessionId: string,
    id: string,
    token: string,
    parameters: Record<string, string>,
    signal: AbortSignal
  ) =>
    call<TestConversationRunProgress>(
      `/conversations/${kind}/${segment(sessionId)}/run-previews/${segment(id)}/confirm`,
      Method.Post,
      signal,
      conversationRunProgress,
      { token, parameters }
    ),
  /** 查询环境检测与报告共用的最近 Chromium 任务。
   * @param signal 关闭设置时取消读取。
   * @returns 本机任务快照，服务从未受理时为空。
   * @throws 服务不可达或响应无效。
   * @example
   * const task = await testing.browserEnvironment(new AbortController().signal)
   */
  browserEnvironment: (signal: AbortSignal) =>
    call<TestBrowserRecovery | null>(
      '/browser-environment',
      Method.Get,
      signal,
      (value) => value === null || browserRecovery(value)
    ),
  /** 请求后台空白页检测或已明确选择的 Chromium 修复。
   * @param action 检测或安装。
   * @param signal 当前页面的等待取消信号。
   * @returns 服务受理的任务，包括已在进行的同一安装。
   * @throws 请求失败或响应无效。
   */
  startBrowserEnvironment: (action: TestBrowserRecoveryAction, signal: AbortSignal) =>
    call<TestBrowserRecovery>('/browser-environment', Method.Post, signal, browserRecovery, {
      action
    }),
  /** 受理报告里的浏览器安装或空白页检测，关闭页面后的进度由服务保存。
   * @param id 来源报告 ID。
   * @param action 用户确认的维护动作。
   * @param background 是否使用后台模式检测。
   * @param signal 取消受理请求的等待。
   * @returns 持久化的维护阶段和尝试身份。
   */
  startBrowserRecovery: (
    id: string,
    action: TestBrowserRecoveryAction,
    background: boolean,
    signal: AbortSignal
  ) =>
    call<TestBrowserRecovery>(
      `/runs/${segment(id)}/browser-recovery`,
      Method.Post,
      signal,
      browserRecovery,
      { action, background }
    ),
  /** 按已通过探测的原快照发起幂等复测。
   * @param id 来源报告 ID。
   * @param attempt 已通过检测的维护身份。
   * @param confirmed 用户是否明确确认业务重跑或浏览器设置变化。
   * @param signal 取消等待，不撤销已入队的运行。
   * @returns 新的运行报告。
   */
  retryBrowserRecovery: (id: string, attempt: string, confirmed: boolean, signal: AbortSignal) =>
    call<TestRun>(`/runs/${segment(id)}/browser-recovery/retry`, Method.Post, signal, run, {
      attempt,
      confirmed
    }),
  /** 向工作台默认 AI 连接索取限定范围的解释及建议。
   * @param id 来源报告 ID。
   * @param signal 取消本轮诊断请求。
   * @returns 可直接展示的纯文本诊断，连接不可用时拒绝。
   */
  explainBrowserRecovery: (id: string, signal: AbortSignal) =>
    call<TestBrowserRecoveryAdvice>(
      `/runs/${segment(id)}/browser-recovery/advice`,
      Method.Post,
      signal,
      recoveryAdvice,
      {},
      60_000
    ),
  /** 请求停止。
   * @param id 报告 ID。
   * @param signal 取消信号。
   * @returns 已受理的取消通知。
   */
  cancel: (id: string, signal: AbortSignal) =>
    call<object>(
      `/runs/${segment(id)}/cancel`,
      Method.Post,
      signal,
      (value) => !!object(value),
      {}
    ),
  /** 按旧版本生成新的运行快照。
   * @param id 报告 ID。
   * @param signal 取消信号。
   * @returns 已受理的新报告。
   */
  retry: (id: string, signal: AbortSignal) =>
    call<TestRun>(`/runs/${segment(id)}/retry`, Method.Post, signal, run, {}),
  /** 按旧套件快照独立复测失败成员。
   * @param id 原套件报告 ID。
   * @param batch 成员的初始环节下标。
   * @param signal 取消信号。
   * @returns 新的成员运行。
   */
  retryMember: (id: string, batch: number, signal: AbortSignal) =>
    call<TestRun>(`/runs/${segment(id)}/retry-member`, Method.Post, signal, run, { batch }),
  /** 生成服务端受控的证据 URL。
   * @param id 报告 ID。
   * @param name 服务返回的 PNG 文件名。
   * @returns 同源图片路径。
   */
  artifact: (id: string, name: string) => `${path}/runs/${segment(id)}/artifacts/${segment(name)}`,
  /** 以一个真实截图为固定版本和视口登记基准。
   * @param id 来源报告 ID。
   * @param batch 环节下标。
   * @param index 步骤下标。
   * @param tolerance 容差百分比。
   * @param signal 取消信号。
   * @returns Go 已确认的基准。
   */
  baseline: (id: string, batch: number, index: number, tolerance: number, signal: AbortSignal) =>
    call<TestBaseline>(`/runs/${segment(id)}/baseline`, Method.Put, signal, baseline, {
      batch,
      index,
      tolerance
    }),
  /** 保存自动规则。
   * @param value 自动运行规则。
   * @param signal 取消信号。
   * @returns 已保存的规则。
   */
  saveRule: (value: TestRule, signal: AbortSignal) =>
    call<TestRule>('/rules', Method.Put, signal, rule, value),
  /** 预览固定规则的变更选测，无执行副作用。
   * @param id 已保存自动规则。
   * @param changes 用户提供的模块或文件路径。
   * @param signal 关闭时停止等待。
   * @returns 本轮建议的成员及原因。
   */
  previewSelection: (id: string, changes: string[], signal: AbortSignal) =>
    call<TestRunSelection>(
      `/rules/${segment(id)}/selection`,
      Method.Post,
      signal,
      runSelection,
      { changes },
      16000
    ),
  /** 读取全局收集开关。
   * @param signal 取消信号。
   * @returns Go 已保存的全局状态。
   */
  settings: (signal: AbortSignal) =>
    call<{ autoCollect: boolean }>('/settings', Method.Get, signal, settings),
  /** 更新全局收集开关。
   * @param autoCollect 目标状态。
   * @param signal 取消信号。
   * @returns Go 已保存的全局状态。
   */
  saveSettings: (autoCollect: boolean, signal: AbortSignal) =>
    call<{ autoCollect: boolean }>('/settings', Method.Put, signal, settings, { autoCollect }),
  /** 写入开发任务。
   * @param value 任务配置。
   * @param signal 取消信号。
   * @returns 已保存的任务。
   */
  saveTask: (value: TestDevelopmentTask, signal: AbortSignal) =>
    call<TestDevelopmentTask>('/tasks', Method.Put, signal, task, value),
  /** 读取每个会话的轻量测试数据。
   * @param kind 来源工作台。
   * @param id 会话 ID。
   * @param signal 生命周期取消。
   * @returns 已校验索引和关联。
   */
  conversation: (kind: TestSource, id: string, signal: AbortSignal) =>
    call<TestConversationView>(
      `/conversation/${segment(kind)}/${segment(id)}`,
      Method.Get,
      signal,
      conversation
    ),
  /** 读取持久会话关联。
   * @param kind 开发工作台来源。
   * @param id 会话 ID。
   * @param signal 取消信号。
   * @returns 为空任务的未关联记录，或现有关系。
   */
  link: (kind: TestSource, id: string, signal: AbortSignal) =>
    call<TestConversationLink>(`/links/${segment(kind)}/${segment(id)}`, Method.Get, signal, link),
  /** 更新任务或本窗口收集状态。
   * @param value 会话关联。
   * @param signal 取消信号。
   * @returns 已保存的关系。
   */
  saveLink: (value: TestConversationLink, signal: AbortSignal) =>
    call<TestConversationLink>('/links', Method.Put, signal, link, value),
  /** 读取归属当前项目的单项资产。
   * @param project 项目身份。
   * @param id 现有资产身份。
   * @param signal 取消信号。
   * @returns 已保存资产。服务错误时拒绝。
   */
  projectAsset: (project: string, id: string, signal: AbortSignal) =>
    call<TestAsset>(
      `/projects/${segment(project)}/assets/${segment(id)}`,
      Method.Get,
      signal,
      asset
    ),
  /** 在已关联的 Bot 或 Agent 会话中明确提交共享需求规则的变更。
   * @param value 当前会话、规则版本、确认原话及预期。
   * @param signal 取消信号。
   * @returns 更新后的任务。并发规则变更时拒绝。
   */
  correctRequirement: (
    value: {
      /** 来源工作台。 */ kind: TestSource
      /** 原窗口。 */ sessionId: string
      /** 被引用的稳定规则。 */ ruleId: string
      /** 用户核对时所见的规则版本。 */ revision: number
      /** 用户确认原话。 */ source: string
      /** 明确的新预期。 */ expected: string
    },
    signal: AbortSignal
  ) =>
    call<TestDevelopmentTask>('/links/requirement-confirmation', Method.Post, signal, task, value),
  /** 手工补充原话及已确认预期。
   * @param id 关联任务 ID。
   * @param value 原窗口、原话与预期。
   * @param signal 取消信号。
   * @returns 已更新的任务。
   */
  addRequirement: (
    id: string,
    value: { kind: TestSource; sessionId: string; source: string; expected: string },
    signal: AbortSignal
  ) =>
    call<TestDevelopmentTask>(
      `/tasks/${segment(id)}/requirements`,
      Method.Post,
      signal,
      task,
      value
    ),
  /** 在原有待确认项上确认业务预期。
   * @param id 关联任务 ID。
   * @param requirement 条目 ID。
   * @param expected 明确预期。
   * @param signal 取消信号。
   * @returns 已更新的任务。
   */
  confirmRequirement: (id: string, requirement: string, expected: string, signal: AbortSignal) =>
    call<TestDevelopmentTask>(
      `/tasks/${segment(id)}/requirements/${segment(requirement)}`,
      Method.Put,
      signal,
      task,
      { expected }
    ),
  /** 确认实际覆盖该规则的用例版本和验证步骤。
   * @param id 开发任务 ID。
   * @param requirement 规则 ID。
   * @param value 对应版本和断言步骤。
   * @param signal 关闭任务时取消等待。
   * @returns 已保存的任务快照。
   */
  bindVerification: (
    id: string,
    requirement: string,
    value: TestRuleVerification,
    signal: AbortSignal
  ) =>
    call<TestDevelopmentTask>(
      `/tasks/${segment(id)}/requirements/${segment(requirement)}/verification`,
      Method.Put,
      signal,
      task,
      value
    ),
  /** 读取所选后台生成的不可变快照。
   * @param id 开发任务身份。
   * @param attempt 后台尝试身份。
   * @param signal 切换比较或卸载时取消。
   * @returns 生成前及生成后的用例定义。
   */
  coverageDetail: (id: string, attempt: string, signal: AbortSignal) =>
    call<TestCoverageDetail>(
      `/tasks/${segment(id)}/coverage/${segment(attempt)}`,
      Method.Get,
      signal,
      coverageDetail
    ),
  /** 重新核对单条失败的规则。
   * @param id 任务 ID。
   * @param requirement 失败的来源。
   * @param signal 取消信号。
   * @returns 已更新的任务。
   */
  retryCoverage: (id: string, requirement: string, signal: AbortSignal) =>
    call<TestDevelopmentTask>(
      `/tasks/${segment(id)}/requirements/${segment(requirement)}/retry`,
      Method.Post,
      signal,
      task,
      {}
    )
}
