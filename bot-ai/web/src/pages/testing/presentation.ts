/** AI 测试页共享的视图枚举、空草稿与字典。没有 I/O 或跨页状态。 */
import {
  AssetKind,
  TestAction,
  TestBrowserSelection,
  TestCoverage,
  TestOutcome,
  TestPhase,
  TestTrigger,
  TestViewport,
  type TestAsset,
  type TestDefinition,
  type TestEnvironment,
  type TestStep,
  type TestingSnapshot
} from '@/services/testing-types'

/** AI 测试页的内部视图及 URL 标识。 */
export enum TestingView {
  /** 全局工作台。 */ Dashboard = 'dashboard',
  /** 项目级概览。 */ Overview = 'overview',
  /** 测试项目和环境。 */ Projects = 'projects',
  /** 测试用例。 */ Library = 'library',
  /** 测试编排列表。 */ Flows = 'flows',
  /** 用例或流程编辑器。 */ Editor = 'editor',
  /** 回归套件。 */ Suites = 'suites',
  /** 自动运行。 */ Automation = 'automation',
  /** 运行历史。 */ History = 'history',
  /** 运行详情和报告。 */ Report = 'report',
  /** 需求与开发验收。 */ Task = 'task',
  /** 项目内的需求转测试会话。 */ Requirements = 'requirements'
}

/** URL 和工作台之间的可恢复步骤。空 ID 表示无目标。 */
export interface TestingLocation {
  /** 内部视图。 */ view: TestingView
  /** 当前项目。 */ projectId: string
  /** 报告、开发任务或需求会话 ID，按视图解释。 */ detailId: string
}

/** 页面标签与设计稿导航一致。 */
export const viewLabel: Record<TestingView, string> = {
  [TestingView.Dashboard]: 'AI 测试工作台',
  [TestingView.Overview]: '项目概览',
  [TestingView.Projects]: '项目与环境',
  [TestingView.Library]: '用例库',
  [TestingView.Flows]: '测试编排',
  [TestingView.Editor]: '编辑器',
  [TestingView.Suites]: '回归套件',
  [TestingView.Automation]: '自动运行',
  [TestingView.History]: '运行历史',
  [TestingView.Report]: '运行详情与报告',
  [TestingView.Task]: '开发任务',
  [TestingView.Requirements]: '需求转测试'
}

/** 资产类型在列表、编辑和启动入口中的统一名称。 */
export const assetLabel: Record<AssetKind, string> = {
  [AssetKind.Case]: '测试用例',
  [AssetKind.Flow]: '测试流程',
  [AssetKind.Suite]: '回归套件',
  [AssetKind.Playwright]: 'Playwright 脚本'
}

/** 运行设置和报告共用的浏览器渠道名称。 */
export const browserLabel: Record<TestBrowserSelection, string> = {
  [TestBrowserSelection.Auto]: '自动选择',
  [TestBrowserSelection.Chromium]: 'Playwright Chromium',
  [TestBrowserSelection.Chrome]: 'Google Chrome',
  [TestBrowserSelection.Edge]: 'Microsoft Edge'
}

/** 运行状态名称，和颜色独立。 */
export const outcomeLabel: Record<TestOutcome, string> = {
  [TestOutcome.Queued]: '等待运行',
  [TestOutcome.Running]: '正在运行',
  [TestOutcome.Stopping]: '正在停止',
  [TestOutcome.Passed]: '通过',
  [TestOutcome.Failed]: '未通过',
  [TestOutcome.Blocked]: '受阻',
  [TestOutcome.Canceled]: '已取消',
  [TestOutcome.Interrupted]: '已中断'
}

/** 执行阶段名称。 */
export const phaseLabel: Record<TestPhase, string> = {
  [TestPhase.Prepare]: '准备',
  [TestPhase.Verify]: '验证',
  [TestPhase.Cleanup]: '收尾'
}

/** 用户选取的步骤策略名称。 */
export const actionLabel: Record<TestAction, string> = {
  [TestAction.Open]: '打开页面',
  [TestAction.Click]: '点击',
  [TestAction.Fill]: '输入',
  [TestAction.SelectOption]: '选择下拉选项',
  [TestAction.ManualInput]: '等待人工输入',
  [TestAction.Read]: '读取并保存',
  [TestAction.Reload]: '刷新',
  [TestAction.Visible]: '检查可见',
  [TestAction.Actionable]: '检查可操作',
  [TestAction.TextEquals]: '文本相等',
  [TestAction.Screenshot]: '保存截图',
  [TestAction.HTTPStatus]: 'HTTP 状态核对',
  [TestAction.URLEquals]: '页面地址相等',
  [TestAction.Press]: '按键',
  [TestAction.Hover]: '悬停',
  [TestAction.DoubleClick]: '双击',
  [TestAction.RightClick]: '右键点击',
  [TestAction.Drag]: '拖拽',
  [TestAction.Scroll]: '滚动',
  [TestAction.Check]: '勾选',
  [TestAction.Uncheck]: '取消勾选',
  [TestAction.Upload]: '上传文件',
  [TestAction.Download]: '下载文件',
  [TestAction.Hidden]: '检查隐藏或消失',
  [TestAction.ValueEquals]: '表单值相等',
  [TestAction.AttributeEquals]: '属性相等',
  [TestAction.CountEquals]: '元素数量相等',
  [TestAction.Checked]: '检查已勾选',
  [TestAction.Unchecked]: '检查未勾选',
  [TestAction.Disabled]: '检查已禁用',
  [TestAction.HTTPRequest]: 'HTTP 请求与 JSON 核对',
  [TestAction.If]: '条件分支',
  [TestAction.Repeat]: '循环'
}

/** 用例核对进度与实际匹配结果。 */
export const coverageLabel: Record<TestCoverage, string> = {
  [TestCoverage.Clarify]: '待确认',
  [TestCoverage.Pending]: '正在检查用例',
  [TestCoverage.Uncovered]: '已确认，待生成',
  [TestCoverage.Existing]: '已有用例覆盖',
  [TestCoverage.Draft]: '建议稿已生成',
  [TestCoverage.Failed]: '生成失败'
}

/** 报告和自动规则共享触发标签。 */
export const triggerLabel: Record<TestTrigger, string> = {
  [TestTrigger.Manual]: '手动',
  [TestTrigger.CI]: 'CI',
  [TestTrigger.Deployment]: '部署',
  [TestTrigger.Schedule]: '定时',
  [TestTrigger.LocatorRetest]: '定位修订后自动复测'
}

/** 标准视口尺寸，包含设备提示。 */
export const viewportLabel: Record<TestViewport, string> = {
  [TestViewport.Desktop]: '桌面 · 1440 × 900',
  [TestViewport.Mobile]: '手机 · 390 × 844'
}

/** 工作台初始索引，不伪造项目和历史。 */
export const emptySnapshot: TestingSnapshot = {
  projects: [],
  assets: [],
  runs: [],
  rules: [],
  tasks: [],
  autoCollect: false
}

/** 创建未提交的环境副本。
 * @returns 空环境，标识由 Go 写入。
 */
export function newEnvironment(): TestEnvironment {
  return { id: '', name: '', url: '', version: '', account: '', conditions: '' }
}

/** 创建未提交资产草稿。
 * @param projectId 新资产的项目。
 * @param kind 资产类型。
 * @returns 默认草稿和空历史。
 */
export function newAsset(projectId: string, kind: AssetKind): TestAsset {
  return {
    id: '',
    projectId,
    kind,
    revision: 0,
    draft: { name: '', goal: '', module: '', dependencies: [], steps: [], members: [] },
    versions: []
  }
}

/** 创建一个等待补充定位的默认步骤。
 * @returns 验证阶段的打开页面操作。
 */
export function newStep(): TestStep {
  return {
    name: '',
    action: TestAction.Open,
    phase: TestPhase.Verify,
    target: '',
    scope: '',
    value: '/',
    output: ''
  }
}

/** 判断报告是否仍需轮询。
 * @param status 已确认的运行状态。
 * @returns 是否未结算。
 */
export function activeRun(status: TestOutcome): boolean {
  return (
    status === TestOutcome.Queued ||
    status === TestOutcome.Running ||
    status === TestOutcome.Stopping
  )
}

/** 获取用户最近保存的版本。
 * @param asset 当前资产。
 * @returns 资产版本号，无保存版本时为 0。
 */
export function lastVersion(asset: TestAsset): number {
  return asset.versions.at(-1)?.number ?? 0
}

/** 从资产读取实际用于日常运行的定义，兼容旧项目最近的发布版本。
 * @param asset 资产，可为空。
 * @returns 当前定义，没有可运行内容时为空。
 * @example
 * const name = currentDefinition(asset)?.name ?? asset.draft.name
 */
export function currentDefinition(asset?: TestAsset): TestDefinition | undefined {
  return asset?.current?.definition ?? asset?.versions.at(-1)?.definition
}

/** 使用浏览器本地时间展示服务保存日期。
 * @param iso ISO 日期，可为空或零值。
 * @returns 可读本地时间或空位文案。
 */
export function testDate(iso: string | null): string {
  if (!iso || iso.startsWith('0001-')) return '—'
  const date = new Date(iso)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString('zh-CN', { hour12: false })
}

/** 解析编辑对话框的每行一个键值，并拒绝重复或非法名称。
 * @param text 用户输入文本，可空。
 * @returns 测试参数或绑定。
 * @throws 存在不符合 name=value 的行。
 */
export function readBindings(text: string): Record<string, string> {
  const values = new Map<string, string>()
  for (const line of text.split('\n')) {
    if (!line.trim()) continue
    const position = line.indexOf('=')
    const name = line.slice(0, position).trim()
    if (position < 1 || !/^[A-Za-z_][\w.-]{0,63}$/.test(name) || values.has(name))
      throw new Error('请输入不重复的 name=value，每行一项。')
    values.set(name, line.slice(position + 1))
  }
  return Object.fromEntries(values)
}

/** 恢复工作台 URL，未知入口回到总览。
 * @param params 当前浏览器查询参数。
 * @returns 可安全恢复的内部位置。
 */
export function testingLocation(params: URLSearchParams): TestingLocation {
  const requested = Object.values(TestingView).find((item) => item === params.get('section'))
  const view = requested && requested !== TestingView.Editor ? requested : TestingView.Dashboard
  return { view, projectId: params.get('project') ?? '', detailId: params.get('detail') ?? '' }
}
