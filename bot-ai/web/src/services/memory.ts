/** 同源记忆服务，按请求校验返回内容，无跨页缓存。调用方退出时取消读取。
 * @example
 * import { memoryRead, OverviewSchema } from '@/services/memory'
 * const view = await memoryRead('memory/settings', OverviewSchema, new AbortController().signal)
 */
import { z } from 'zod'
import { Method, request } from './local-request'
/** 记忆动作，自动采纳和自动暂停只用于读取服务端结果。 */
export enum Action {
  /** 达到回执门槛。 */ AutoSave = 'auto_save',
  /** 证据或授权变化。 */ AutoPause = 'auto_pause',
  /** 独立保存。 */ Create = 'create',
  /** 纠正内容。 */ Correct = 'correct',
  /** 优先提供。 */ Pin = 'pin',
  /** 取消固定。 */ Unpin = 'unpin',
  /** 暂停使用。 */ Pause = 'pause',
  /** 恢复使用。 */ Resume = 'resume',
  /** 彻底遗忘。 */ Forget = 'forget',
  /** 调整授权。 */ Configure = 'configure'
}
/** 服务端解析的共享范围。 */
export enum ScopeKind {
  /** 同一本机资料的个人对话。 */ Personal = 'user',
  /** 已登记项目。 */ Project = 'workspace',
  /** 独立助手私聊。 */ Private = 'bot',
  /** 同一成员集合的群聊。 */ Shared = 'group',
  /** 指定会话。 */ Session = 'session'
}
/** 校验服务端提供的可选身份。 */
export const OptionSchema = z.object({
  /** 标识，不允许手填路径。 */
  id: z.string(),
  /** 显示名称。 */
  label: z.string()
})
/** 服务端提供的可选身份。 */
export type Option = z.infer<typeof OptionSchema>
/** 校验有效记忆范围。 */
export const ScopeSchema = z.object({
  /** 本机资料内的授权键。 */
  id: z.string(),
  /** 当前名称。 */
  label: z.string(),
  /** 共享类型。 */
  kind: z.nativeEnum(ScopeKind)
})
/** 有效记忆范围。 */
export type Scope = z.infer<typeof ScopeSchema>
/** 校验本机记忆读取授权。 */
export const PolicySchema = z.object({
  /** 乐观锁版本，未保存为零。 */
  version: z.number().int(),
  /** 默认关闭读取。 */
  enabled: z.boolean(),
  /** 临时模式禁用读写和原生续接。 */
  temporary: z.boolean(),
  /** 暂停提供的范围，其他范围仍按各自规则读取。 */
  muted: z.array(z.string()),
  /** 显式授权的连接，默认空。 */
  connections: z.array(z.string())
})
/** 本机记忆读取授权。 */
export type Policy = z.infer<typeof PolicySchema>
/** 校验记忆的一个不可变版本。 */
export const EntrySchema = z.object({
  /** 系统管理的采纳复盘标识，人工维护时缺省。 */ adoption: z.string().optional(),
  /** 稳定身份。 */
  id: z.string(),
  /** 来源范围键。 */
  scope: z.string(),
  /** 范围内唯一的规则名。 */
  title: z.string(),
  /** 完整陈述，含适用条件。 */
  statement: z.string(),
  /** 从一递增的修订。 */
  version: z.number().int(),
  /** 是否优先提供。 */
  pinned: z.boolean(),
  /** 是否暂停。 */
  paused: z.boolean(),
  /** 可选来源消息引用。 */
  origin: z.string(),
  /** 变更时间，毫秒。 */
  updated: z.number().int(),
  /** 触发此次修订的操作。 */
  action: z.nativeEnum(Action)
})
/** 记忆的一个不可变版本。 */
export type Entry = z.infer<typeof EntrySchema>
/** 实际选入原因，未知值拒绝显示为成功。 */
export enum Reason {
  /** 用户固定。 */ Pinned = 'pinned',
  /** 匹配当前请求。 */ Keyword = 'keyword'
}
/** 校验记忆提供记录。 */
export const UsageSchema = z.object({
  /** 原始轮次或回复身份。 */
  turn: z.string(),
  /** 实际连接。 */
  connection: z.string(),
  /** 提供时的版本。 */
  version: z.number().int(),
  /** 命中原因。 */
  reason: z.nativeEnum(Reason),
  /** 是否已确认成功发送。 */
  sent: z.boolean(),
  /** 请求时间，毫秒。 */
  at: z.number().int()
})
/** 记忆提供记录。 */
export type Usage = z.infer<typeof UsageSchema>
/** 校验条目的历史与提供记录。 */
export const EvidenceSchema = z.object({
  /** 按版本倒序。 */
  versions: z.array(EntrySchema),
  /** 最近一百次提供记录。 */
  uses: z.array(UsageSchema),
  /** 仍可见的来源摘录。 */
  source: z.string()
})
/** 条目的历史与提供记录。 */
export type Evidence = z.infer<typeof EvidenceSchema>
/** 校验设置页目录与当前授权。 */
export const OverviewSchema = z.object({
  /** 是否使用全文索引，关闭时仅在最近的候选中匹配。 */
  indexed: z.boolean(),
  /** 允许管理的范围。 */
  scopes: z.array(ScopeSchema),
  /** 可选模型连接。 */
  connections: z.array(OptionSchema),
  /** 已提交的读取策略。 */
  policy: PolicySchema
})
/** 设置页目录与当前授权。 */
export type Overview = z.infer<typeof OverviewSchema>
/** 校验单范围分页结果。 */
export const PageSchema = z.object({
  /** 当前页，最多五十条。 */
  items: z.array(EntrySchema),
  /** 下一页游标，末页为空。 */
  next: z.string()
})
/** 单范围分页结果。 */
export type Page = z.infer<typeof PageSchema>
/** 校验当前数据目录与可复用空间预览。 */
export const SpaceSchema = z.object({
  /** 本机数据目录。 */
  root: z.string(),
  /** 可用字节，未知为负一。 */
  available: z.number().int(),
  /** 数据库文件字节。 */
  database: z.number().int(),
  /** 库内可复用字节。 */
  reusable: z.number().int(),
  /** 记忆正文和版本估算字节。 */
  memory: z.number().int(),
  /** 附件总字节，已计入数据库。 */
  attachments: z.number().int(),
  /** 过期未绑定上传的预计库内字节。 */
  expired: z.number().int(),
  /** 过期未绑定的上传数量。 */
  count: z.number().int(),
  /** 聊天正文估算字节。 */
  chat: z.number().int(),
  /** 独立备份文件字节。 */
  backups: z.number().int(),
  /** 日志目录文件字节。 */
  logs: z.number().int(),
  /** 缓存目录文件字节。 */
  cache: z.number().int(),
  /** 模型目录文件字节。 */
  models: z.number().int(),
  /** 全文索引估算字节，缺失为零。 */
  index: z.number().int(),
  /** 其余普通文件字节。 */
  files: z.number().int(),
  /** 有跳过项时为真。 */
  partial: z.boolean(),
  /** 低于警戒线。 */
  low: z.boolean(),
  /** 暂停非必要写入。 */
  critical: z.boolean(),
  /** 统计时间，毫秒。 */
  at: z.number().int()
})
/** 当前数据目录与可复用空间预览。 */
export type Space = z.infer<typeof SpaceSchema>
/** 校验成功提交的引用。 */
export const ResultSchema = z.object({
  /** 已提交身份。 */
  id: z.string(),
  /** 本次提交版本。 */
  version: z.number().int()
})
/** 成功提交的引用。 */
export type Result = z.infer<typeof ResultSchema>
/** 最近可选的已结算发言，仅按需读取。 */
export const SourcesSchema = z.array(OptionSchema)
/** 一次显式写入，只在调用者确认后提交。 */
export interface Change {
  /** 当前条目，创建或修改设置时省略。 */ entry?: Entry
  /** 服务端核对的动作。 */ action: Action
  /** 设置页选择的连接和临时模式。 */ policy?: Policy
  /** 新条目的可见范围。 */ scope?: string
  /** 规则名称。 */ title?: string
  /** 完整陈述。 */ statement?: string
  /** 引用的发言，空值表示手填。 */ origin?: string
}
/** 读取已授权的本机数据，校验失败保留错误。
 * @param path 相对 v1 接口路径。
 * @param schema 当前资源的响应结构。
 * @param signal 调用方控制的取消信号。
 * @returns 校验成功的数据。
 * @throws 取消、超时、接口或结构无效时拒绝。
 */
export async function memoryRead<T>(
  path: string,
  schema: z.ZodType<T>,
  signal: AbortSignal
): Promise<T> {
  const value = schema.safeParse(await request('/api/v1/' + path, Method.Get, signal))
  if (!value.success) throw new Error('记忆数据格式已变化，请刷新')
  return value.data
}
/** 提交短事务，离开页面不撤回已受理的写入。
 * @param change 用户明确确认的动作与预期版本。
 * @param requestId 本次操作标识，相同输入重试复用。
 * @returns 服务端已提交的身份和版本。
 * @throws 冲突、超时、校验或存储失败时拒绝。
 */
export async function memoryWrite(change: Change, requestId: string): Promise<Result> {
  const { entry, ...fields } = change
  const path = change.policy
    ? 'memory/settings'
    : entry
      ? 'memories/' + encodeURIComponent(entry.id) + '/actions'
      : 'memories'
  return ResultSchema.parse(
    await request(
      '/api/v1/' + path,
      change.policy ? Method.Put : Method.Post,
      new AbortController().signal,
      { ...fields, requestId, version: entry?.version ?? change.policy?.version ?? 0 }
    )
  )
}
