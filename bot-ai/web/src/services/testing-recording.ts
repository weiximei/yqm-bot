/** 受控浏览器录制和定位修订的公开传输类型。登录状态只在本地 Go 与 Chromium 间传递。 */
import type { TestAsset, TestLiveView, TestStep, TestViewport } from './testing-types'

/** Web 项目接入方式，旧项目默认使用自研方式。 */
export enum TestProjectKind {
  /** 自研站点可维护测试标识。 */ Managed = 'managed_web',
  /** 仅有浏览器接入授权。 */ External = 'external_web'
}

/** 浏览器的登录方式。 */
export enum TestBrowserLogin {
  /** 直接打开环境。 */ None = 'none',
  /** 人员正常操作登录。 */ Manual = 'manual',
  /** 可从同源账号引用填写，再按正常流程登录。 */ Credential = 'credential'
}

/** 录制和只核对定位属于不同用途的同一浏览器流程。 */
export enum TestRecordingMode {
  /** 保留正常操作和确认后的断言。 */ Case = 'record',
  /** 只点选、检验和应用定位。 */ Locator = 'locator'
}

/** 平台内 Chromium 录制状态。 */
export enum TestRecordingState {
  /** 连接站点及初始化窗口。 */ Opening = 'opening',
  /** 等待人员正常登录。 */ Login = 'awaiting_login',
  /** 正在录制或可点选。 */ Active = 'recording',
  /** 暂停收集，仍可操作现场。 */ Paused = 'paused',
  /** 已打开草稿或完成点选。 */ Complete = 'completed',
  /** 打开失败或已超时。 */ Failed = 'failed'
}

/** 由固定浏览器控制适配器执行的动作。 */
export enum TestRecordingAction {
  /** 打开站内路径。 */ Navigate = 'navigate',
  /** 点击页面坐标。 */ Click = 'click',
  /** 填写已选中的页面控件。 */ Input = 'input',
  /** 在视口内滚动。 */ Scroll = 'scroll',
  /** 扫描当前视口。 */ Scan = 'scan',
  /** 点选定位，不点击页面目标。 */ Pick = 'pick',
  /** 检查所选定位。 */ Inspect = 'inspect',
  /** 保存人工确认的断言。 */ Assert = 'assert',
  /** 暂停收集。 */ Pause = 'pause',
  /** 继续收集。 */ Resume = 'resume',
  /** 使用同源账号引用填写。 */ Credential = 'credential',
  /** 人员确认登录已完成。 */ Login = 'confirm_login',
  /** 结束录制并保存草稿。 */ Finish = 'finish'
}

/** 可供人复查的定位失败类型。 */
export enum TestLocatorIssue {
  /** 没有匹配目标。 */ Missing = 'not_found',
  /** 命中多个目标。 */ Multiple = 'multiple',
  /** 唯一元素被遮挡或不能操作。 */ Unusable = 'not_actionable',
  /** 页面结果与确认断言不同。 */ Mismatch = 'assertion_failed',
  /** 登录会话缺失或已失效。 */ Login = 'login_required'
}

/** 定位核验的真实结果。 */
export interface TestLocatorDiagnostic {
  /** 失败类型，成功时省略。 */ issue?: TestLocatorIssue
  /** 定位范围内的匹配数量。 */ count: number
  /** 目标是否可以执行步骤。 */ actionable: boolean
}

/** 候选目标的定义及当前视口中的诊断。 */
export interface TestRecordingTarget {
  /** 候选定位字段及核验动作。 */ step: TestStep
  /** 验证结果。 */ diagnostic: TestLocatorDiagnostic
}

/** 启动已登记环境的浏览器。 */
export interface TestRecordingRequest {
  /** 外部 Web 项目标识。 */ projectId: string
  /** 选定的环境。 */ environmentId: string
  /** 浏览器视口，可由环境默认。 */ viewport?: TestViewport
  /** 录用例或只核对定位。 */ mode: TestRecordingMode
  /** 从开发任务进入时提供。 */ taskId?: string
  /** 已核对的验收规则，可空。 */ ruleId?: string
}

/** 单次用户操作，仅在本机请求和执行时处理现场输入。 */
export interface TestRecordingControl {
  /** 固定控制类型。 */ action: TestRecordingAction
  /** 视口坐标横向 CSS 像素。 */ x?: number
  /** 视口坐标纵向 CSS 像素。 */ y?: number
  /** 纵向滚动量，单位 CSS 像素。 */ delta?: number
  /** 一次性现场填写或同源相对路径。 */ text?: string
  /** 待检查定位或人工断言。 */ step?: TestStep
}

/** 工作台可读取的现场快照，没有持久 Cookie 或表单值。 */
export interface TestRecording extends Required<
  Pick<TestRecordingRequest, 'projectId' | 'environmentId' | 'viewport'>
> {
  /** 会话身份。 */ id: string
  /** 可操作的当前阶段。 */ state: TestRecordingState
  /** 当前站内路径，无查询里的现场秘密。 */ path: string
  /** 有更新时返回瞬时浏览器帧。 */ frame?: NonNullable<TestLiveView['frame']>
  /** 已记录的业务步骤。 */ steps: TestStep[]
  /** 选定位置的可用定位。 */ targets: TestRecordingTarget[]
  /** 站点或操作诊断。 */ error?: string
  /** 结束时保存的结构化草稿。 */ asset?: TestAsset
}

/** 可绑定到旧步骤副本上的语义定位。 */
export type TestLocatorFields = Pick<
  TestStep,
  'target' | 'scope' | 'locator' | 'role' | 'scopeLocator' | 'scopeRole' | 'pagePath' | 'frames'
>
