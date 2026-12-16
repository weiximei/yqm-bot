/** 项目提醒、关系和评价的本机契约。组件按视图取消读取，写入以请求 ID 去重。
 * @example
 * import { readInsights } from '@/services/insights'
 * const result=await readInsights('',{scope},controller.signal)
 */
import { z } from 'zod'
import { ReviewSchema } from './learning'
import { EntrySchema, Reason, ResultSchema } from './memory'
import { Method, request } from './local-request'
/** Action 限定用户可以写入的动作。 */
export enum Action {
  /** 配置项目提醒。 */ Configure = 'configure',
  /** 暂缓至明天。 */ Snooze = 'snooze',
  /** 忽略当前证据。 */ Dismiss = 'dismiss',
  /** 撤销暂缓或忽略。 */ Reset = 'reset',
  /** 创建关联。 */ Link = 'link',
  /** 确认新的内容。 */ Reconfirm = 'reconfirm',
  /** 解除关系。 */ Unlink = 'unlink',
  /** 更新使用反馈。 */ Rate = 'rate',
  /** 撤销评价。 */ Clear = 'clear_rating'
}
/** Rating 按使用记录保存当前评价，空为未评价。 */
export enum Rating {
  /** 本次有帮助。 */ Helpful = 'helpful',
  /** 本次不适用。 */ Negative = 'not_applicable'
}
/** Kind 两种待办的稳定身份。 */
export enum Kind {
  /** 已暂停的项目检查。 */ Dispute = 'check_disputed',
  /** 待审核流程。 */ Skill = 'skill_ready'
}
/** Relation 项目内人工关联，例外有方向。 */
export enum Relation {
  /** 相关。 */ Related = 'related',
  /** 例外指向通则。 */ Exception = 'exception_of'
}
/** Metric 周报明细筛选。 */
export enum Metric {
  /** 全部使用。 */ All = 'all',
  /** 已评价。 */ Rated = 'rated',
  /** 确认有用。 */ Useful = 'helpful',
  /** 未评价。 */ Unrated = 'unrated',
  /** 不适用。 */ Unsuitable = 'unsuitable'
}
/** InsightSession 只允许普通 Bot 和 Agent 文字会话。 */
export enum InsightSession {
  /** Agent 对话。 */ AgentSession = 'agent',
  /** 普通私聊。 */ BotSession = 'bot'
}
/** Edge 单跳知识关联，只在两端可见时返回。 */
export const EdgeSchema = z.object({
  /** 无序记忆对摘要。 */ id: z.string(),
  /** 来源 ID。 */ source: z.string(),
  /** 目标 ID。 */ target: z.string(),
  /** 确认时来源版本。 */ from: z.number().int(),
  /** 确认时目标版本。 */ to: z.number().int(),
  /** 业务方向。 */ relation: z.nativeEnum(Relation),
  /** 关系独立版本。 */ version: z.number().int(),
  /** 对端当前标题。 */ title: z.string(),
  /** 当前规则，只有可见的关联返回。 */ statement: z.string(),
  /** 需复核时返回确认时两端陈述。 */ previous: z.array(z.string()).optional(),
  /** 对端最新版本。 */ other: z.number().int(),
  /** 内容纠正后需要复核。 */ stale: z.boolean()
})
/** 已核验的Edge 单跳知识关联，只在两端可见时返回。 */
export type Edge = z.infer<typeof EdgeSchema>
/** Use 还原一次确认发送和精确版本。 */
export const UseSchema = z.object({
  /** 使用记录 ID。 */ id: z.string(),
  /** 记忆 ID。 */ memory: z.string(),
  /** 发送时名称。 */ title: z.string(),
  /** 发送时正文。 */ statement: z.string(),
  /** 原任务引用。 */ origin: z.string(),
  /** 安全任务摘录。 */ text: z.string(),
  /** 登记毫秒。 */ at: z.number().int(),
  /** 命中原因。 */ reason: z.nativeEnum(Reason),
  /** 发送时记忆版本。 */ revision: z.number().int(),
  /** 最新评价。 */ rating: z.nativeEnum(Rating).or(z.literal('')),
  /** 评价修订。 */ version: z.number().int()
})
/** 已核验的Use 还原一次确认发送和精确版本。 */
export type Use = z.infer<typeof UseSchema>
/** Totals 同一项目同一周可见提供的统计。 */
export const TotalsSchema = z.object({
  /** ISO 周。 */ week: z.string(),
  /** 收到记忆的任务数。 */ tasks: z.number().int(),
  /** 提供数。 */ count: z.number().int(),
  /** 有评价数。 */ rated: z.number().int(),
  /** 有帮助数。 */ useful: z.number().int()
})
/** 已核验的Totals 同一项目同一周可见提供的统计。 */
export type Totals = z.infer<typeof TotalsSchema>
/** Check 按检查和原任务核验的明细。 */
export const CheckSchema = z.object({
  /** 原始任务。 */ origin: z.string(),
  /** 完整检查名。 */ name: z.string(),
  /** 有真实失败。 */ failed: z.boolean(),
  /** 用户质疑成功回执。 */ questioned: z.boolean(),
  /** 证据登记毫秒。 */ at: z.number().int()
})
/** 已核验的Check 按检查和原任务核验的明细。 */
export type Check = z.infer<typeof CheckSchema>
/** Reminder 每种检查或流程一条待办。 */
export const ReminderSchema = z.object({
  /** 事项 ID。 */ id: z.string(),
  /** 待复核详情中返回的项目记忆。 */ entry: EntrySchema.optional(),
  /** 记忆或流程 ID。 */ owner: z.string(),
  /** 待办分类。 */ kind: z.nativeEnum(Kind),
  /** 摘要。 */ title: z.string(),
  /** 最新证据毫秒。 */ at: z.number().int(),
  /** 暂缓或忽略修订。 */ version: z.number().int(),
  /** 当前对话内隐藏。 */ hidden: z.boolean(),
  /** 来源集合与版本摘要。 */ evidence: z.string(),
  /** 已核验原始证据。 */ reviews: z
    .array(ReviewSchema)
    .nullable()
    .transform((v) => v ?? [])
})
/** 已核验的Reminder 每种检查或流程一条待办。 */
export type Reminder = z.infer<typeof ReminderSchema>
/** InsightView 按需返回同一授权快照的明细。 */
export const InsightViewSchema = z.object({
  /** 服务端确认的项目键。 */ scope: z.string(),
  /** 对话提示开关。 */ enabled: z.boolean(),
  /** 项目偏好版本。 */ version: z.number().int(),
  /** 下一页游标。 */ next: z.string(),
  /** 待办。 */ items: z
    .array(ReminderSchema)
    .nullable()
    .transform((v) => v ?? []),
  /** 单跳关联。 */ edges: z
    .array(EdgeSchema)
    .nullable()
    .transform((v) => v ?? []),
  /** 当前记忆可见佐证。 */ evidence: z
    .array(ReviewSchema)
    .nullable()
    .transform((v) => v ?? []),
  /** 本页已核验原轮次的提供数。 */ counts: z
    .record(z.string(), z.number().int().positive())
    .optional(),
  /** 提供明细。 */ uses: z
    .array(UseSchema)
    .nullable()
    .transform((v) => v ?? []),
  /** 与翻页无关的整周检查统计。 */ checkTotals: z
    .array(
      z.object({
        /** 检查名。 */ name: z.string(),
        /** 有效回执数。 */ total: z.number().int(),
        /** 失败数。 */ failed: z.number().int(),
        /** 人工质疑数。 */ questioned: z.number().int()
      })
    )
    .nullable()
    .transform((v) => v ?? []),
  /** 本周回执。 */ checks: z
    .array(CheckSchema)
    .nullable()
    .transform((v) => v ?? []),
  /** 本周计数。 */ totals: TotalsSchema,
  /** 上周计数。 */ previous: TotalsSchema,
  /** 当前本地周。 */ current: z.string(),
  /** 数据截止毫秒。 */ at: z.number().int()
})
/** 已核验的InsightView 按需返回同一授权快照的明细。 */
export type InsightView = z.infer<typeof InsightViewSchema>
/** Command 所有写入附预期修订和请求标识。 */
export const CommandSchema = z.object({
  /** UUID v4。 */ requestId: z.string(),
  /** 项目键。 */ scope: z.string(),
  /** 用户操作。 */ action: z.nativeEnum(Action),
  /** 目标使用、待办或关联 ID。 */ id: z.string(),
  /** 预期版本，初次为零。 */ version: z.number().int(),
  /** 项目提醒开关。 */ enabled: z.boolean(),
  /** 本次评价。 */ rating: z.nativeEnum(Rating).or(z.literal('')),
  /** 新建关联类型。 */ relation: z.nativeEnum(Relation),
  /** 来源记忆 ID。 */ source: z.string(),
  /** 目标记忆 ID。 */ target: z.string(),
  /** 来源预期版本。 */ from: z.number().int(),
  /** 目标预期版本。 */ to: z.number().int(),
  /** 处理时的可见证据修订。 */ evidence: z.string()
})
/** 已核验的Command 所有写入附预期修订和请求标识。 */
export type Command = z.infer<typeof CommandSchema>

/** 服务端只接受每个动作实际需要的字段。 */
export type Mutation = Pick<Command, 'action' | 'version'> &
  Partial<Omit<Command, 'rating' | 'requestId' | 'scope'>> & {
    /** 提供评价时必须有明确选择。 */ rating?: Rating
  }
/** 读取一页可见项目数据。
 * @param suffix 视图子路径。
 * @param query 已确认的范围和筛选。
 * @param signal 页面取消信号。
 * @returns 核验后的结果。
 * @throws 读取失败或数据格式错误。
 */
export async function readInsights(
  suffix: string,
  query: Record<string, string>,
  signal: AbortSignal
): Promise<InsightView> {
  return InsightViewSchema.parse(
    await request(
      '/api/v1/memory/insights' + suffix + '?' + new URLSearchParams(query),
      Method.Get,
      signal
    )
  )
}
/** 提交一项反馈或关联变更。
 * @param scope 当前项目。
 * @param change 动作与预期版本。
 * @param requestId 稳定重试标识。
 * @param signal 组件取消信号。
 * @returns 已保存引用。
 * @throws 写入失败或修订冲突。
 */
export async function writeInsight(
  scope: string,
  change: Mutation,
  requestId: string,
  signal: AbortSignal
) {
  return ResultSchema.parse(
    await request('/api/v1/memory/insights/actions', Method.Post, signal, {
      ...change,
      scope,
      requestId
    })
  )
}
