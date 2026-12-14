import type {
  TestAsset,
  TestCaseDraftAnswer,
  TestDraftJob,
  TestDraftPage
} from '@/services/testing-types'

/** 一轮 AI 生成提交时使用的表单快照。 */
export interface DraftOptions {
  /** 已去除首尾空白的测试目标。 */
  goal: string
  /** 用户指定的模块名称，空字符串由服务选择。 */
  module: string
  /** 连接键，空字符串使用工作台默认连接。 */
  connectionId: string
  /** 本轮读取定位的可选同源页面。 */
  page?: TestDraftPage
  /** 待补环节的独立输入，按原环节下标读取。 */
  supplements?: Record<number, DraftSupplement>
  /** 对单条用例原缺项提交的补填内容。 */
  caseAnswers?: TestCaseDraftAnswer[]
  /** 仅本轮跳过项目关联源码。 */
  skipSource?: boolean
  /** 允许参考已有用例，首次生成默认开启。 */
  useExisting?: boolean
  /** 只参考此测试环境允许的文件夹具。 */
  fixtureEnvironmentId?: string
}

/** 用户确认的待补环节信息。 */
export interface DraftSupplement {
  /** 被测页面的站内路径，可引用本轮参数。 */
  path: string
  /** 控件的精确文案或稳定标识。 */
  control: string
  /** 用户期待的可观察结果。 */
  expected: string
}

/** Web 观察到的请求状态，服务端内部阶段不在此枚举中。 */
export enum DraftStatus {
  /** 从已保存结果进入补填表单。 */
  Editing = 'editing',
  /** 已发起请求，等待服务返回。 */
  Waiting = 'waiting',
  /** 传输中断，需检查服务是否仍在生成。 */
  Unconfirmed = 'unconfirmed',
  /** 服务已返回拒绝，或索引已确认项目没有正在生成的请求。 */
  Failed = 'failed',
  /** 服务已返回已保存的草稿。 */
  Saved = 'saved'
}

/** 草稿生命周期内不随面板关闭而丢失的请求上下文。 */
interface DraftAttempt {
  /** 本轮用户明确提交的选项。 */
  options: DraftOptions
  /** 开始前已可引用的用例，用于对照模型的新增结果。 */
  knownCases?: ReadonlySet<string>
  /** 本轮启动时钟，Unix 毫秒。 */
  started: number
  /** 同源 Go 进度查询身份，补填表单尚未提交时缺省。 */
  requestId?: string
  /** 已确认的阶段列表及更新时间，尚未受理时缺省。 */
  job?: TestDraftJob
  /** 补齐使用的已保存用例或编排，首次起草时缺省。 */
  prior?: TestAsset
}

/** 正在等待、待确认、可重试或已收到保存结果。 */
export type DraftGeneration = DraftAttempt &
  (
    | { /** 正在补填或等待生成请求。 */ status: DraftStatus.Editing | DraftStatus.Waiting }
    | {
        /** 本轮失败或连接状态未确认。 */ status: DraftStatus.Failed | DraftStatus.Unconfirmed
        /** 可公开展示的原始错误或恢复说明。 */ message: string
      }
    | {
        /** 草稿写入已确认。 */ status: DraftStatus.Saved
        /** 本轮实际写入的资产。 */ asset: TestAsset
      }
  )
