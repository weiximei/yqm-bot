/** Web 用量报表的同源读取边界，校验 Go 返回的计量和分组。不保存页面状态。
 * @example
 * import { readUsageReport, UsageWindow } from '@/services/usage'
 * const report = await readUsageReport(
 *   { days: UsageWindow.Month, source: '', cli: '', page: 1 },
 *   new AbortController().signal
 * )
 */
import { AiProvider } from '@/pages/bot/types'
import { UsageSource } from './agent'
import { DirectoryAgent } from './ai-agent-directory'
import { Method, object, request } from './local-request'

/** 可选择的当地日历日窗口，均包含今天。 */
export enum UsageWindow {
  /** 最近 7 天。 */ Week = '7',
  /** 最近 30 天，默认窗口。 */ Month = '30'
}

/** 报表 CLI 为既有品牌或外部工具目录的明确身份。 */
export type UsageCLI = AiProvider | DirectoryAgent

/** 用量接口的筛选与会话分页。 */
export interface UsageQuery {
  /** 包含今天的日历天数。 */ days: UsageWindow
  /** 选定工作台，空值包含两端。 */ source: UsageSource | ''
  /** 选定 CLI，空值包含全部工具。 */ cli: UsageCLI | ''
  /** 从 1 开始的会话页码。 */ page: number
}

/** 一组已上报的计量。金额以百万分之一美元计量，null 表示未知。 */
export interface UsageTotals {
  /** 调用总数内的回执表达次数，旧服务或零次时省略。 */ ack?: number
  /** 调用总数内的阶段表达次数，旧服务或零次时省略。 */ milestone?: number
  /** 区间内的实际请求数。 */ runs: number
  /** 已上报输入，含工具确认的缓存。 */ inputTokens: number | null
  /** 已上报输出。 */ outputTokens: number | null
  /** 已上报缓存读取。 */ cachedTokens: number | null
  /** 工具已上报金额的合计。 */ costMicroUsd: number | null
  /** 至少上报一项 Token 的请求数。 */ tokenReports: number
  /** 上报金额的请求数，包括零金额。 */ costReports: number
}

/** CLI 分组计量。 */
export interface UsageProviderTotal extends UsageTotals {
  /** 固定工具身份。 */ cli: UsageCLI
}

/** 当地日期分组及其中的 CLI 计量，空白日也在序列中。 */
export interface UsageDay extends UsageTotals {
  /** ISO 日历日期 YYYY-MM-DD。 */ date: string
  /** 实际产生调用的工具分段。 */ clis: UsageProviderTotal[]
}

/** 当前过滤条件下的去重会话汇总。 */
export interface UsageSession extends UsageTotals {
  /** 服务端稳定会话身份。 */ id: string
  /** 会话标题或项目名称。 */ title: string
  /** Bot 或 Agent。 */ source: UsageSource
  /** 期间使用的工具。 */ clis: UsageCLI[]
}

/** 服务在同一快照中生成的总览、趋势与会话明细。 */
export interface UsageReport extends UsageTotals {
  /** 去重会话数。 */ sessions: number
  /** Bot 会话数。 */ botSessions: number
  /** Agent 会话数。 */ agentSessions: number
  /** 至少一笔费用已知的会话数。 */ costSessions: number
  /** 当前入口和日期范围内的可选工具。 */ clis: UsageCLI[]
  /** 过滤后的各工具合计。 */ providers: UsageProviderTotal[]
  /** 升序的连续日历日。 */ dates: UsageDay[]
  /** 当前页的会话。 */ rows: UsageSession[]
  /** 实际页码，超出后返回最后一页。 */ page: number
  /** 每页最大会话行数。 */ pageSize: number
}

/** 由正式品牌枚举和目录枚举组成的白名单。 */
const knownCLIs = new Set<string>([...Object.values(AiProvider), ...Object.values(DirectoryAgent)])

/** 匹配实际可登记的用量工具。
 * @param value 未验证的 CLI 值。
 * @returns 白名单中的值返回 true。
 */
export function isUsageCLI(value: unknown): value is UsageCLI {
  return typeof value === 'string' && knownCLIs.has(value)
}

/** 校验 JSON 对象结构。
 * @param raw 未验证的数据。
 * @returns 可读取字段的对象。
 * @throws 数据不是对象。
 */
function record(raw: unknown): Record<string, unknown> {
  const value = object(raw)
  if (!value) throw new Error('用量报表格式无效')
  return value
}

/** 读取有效的非负安全整数。
 * @param raw 未验证的计数。
 * @returns 可用于展示和计算的整数。
 * @throws 数据不是非负安全整数。
 */
function count(raw: unknown): number {
  if (typeof raw !== 'number' || !Number.isSafeInteger(raw) || raw < 0)
    throw new Error('用量报表计量无效')
  return raw
}

/** 读取可空的计量。
 * @param raw 未验证计量。
 * @returns 合法计量或明确空值。
 * @throws 存在未声明或格式错误的值。
 */
function nullable(raw: unknown): number | null {
  return raw === null ? null : count(raw)
}

/** 校验 JSON 数组。
 * @param raw 未验证列表。
 * @returns 等待逐项处理的数组。
 * @throws 数据不是数组。
 */
function list(raw: unknown): unknown[] {
  if (!Array.isArray(raw)) throw new Error('用量报表列表无效')
  return raw
}

/** 解码可选工具与分组身份。
 * @param raw 未验证 CLI 标识。
 * @returns 有效 CLI 枚举值。
 * @throws 工具标识未知。
 */
function cli(raw: unknown): UsageCLI {
  if (!isUsageCLI(raw)) throw new Error('用量报表工具无效')
  return raw
}

/** 解码用量合计共有字段。
 * @param data 已验证对象。
 * @returns 类型化非负或可空的计量。
 * @throws 计量格式无效。
 */
function totals(data: Record<string, unknown>): UsageTotals {
  return {
    runs: count(data.runs),
    ack: data.ack === undefined ? 0 : count(data.ack),
    milestone: data.milestone === undefined ? 0 : count(data.milestone),
    inputTokens: nullable(data.inputTokens),
    outputTokens: nullable(data.outputTokens),
    cachedTokens: nullable(data.cachedTokens),
    costMicroUsd: nullable(data.costMicroUsd),
    tokenReports: count(data.tokenReports),
    costReports: count(data.costReports)
  }
}

/** 解码 CLI 分组。
 * @param raw Go 的工具分组对象。
 * @returns 已校验的标识与计量。
 * @throws 分组或计量格式无效。
 */
function provider(raw: unknown): UsageProviderTotal {
  const data = record(raw)
  return { cli: cli(data.cli), ...totals(data) }
}

/** 解码日期分组。
 * @param raw Go 的日期分组对象。
 * @returns 已校验的日期与工具计量。
 * @throws 日期或计量格式无效。
 */
function day(raw: unknown): UsageDay {
  const data = record(raw)
  if (typeof data.date !== 'string' || !/^\d{4}-\d{2}-\d{2}$/.test(data.date))
    throw new Error('用量报表日期无效')
  return { date: data.date, clis: list(data.clis).map(provider), ...totals(data) }
}

/** 解码会话分组。
 * @param raw Go 的会话明细对象。
 * @returns 已校验的会话、来源及计量。
 * @throws 身份、来源或计量格式无效。
 */
function session(raw: unknown): UsageSession {
  const data = record(raw)
  if (
    typeof data.id !== 'string' ||
    typeof data.title !== 'string' ||
    (data.source !== UsageSource.Bot && data.source !== UsageSource.Agent)
  )
    throw new Error('用量报表会话无效')
  return {
    id: data.id,
    title: data.title,
    source: data.source,
    clis: list(data.clis).map(cli),
    ...totals(data)
  }
}

/** 从 Go 获取同一快照中的本机用量。
 * @param query 日期范围、入口、工具及会话分页。
 * @param signal 页面隐藏或更改筛选时取消的信号。
 * @returns 校验后的计量、日期序列和会话明细。
 * @throws 服务不可用、查询取消或返回格式无效。
 */
export async function readUsageReport(
  query: UsageQuery,
  signal: AbortSignal
): Promise<UsageReport> {
  const params = new URLSearchParams({
    days: query.days,
    tz: Intl.DateTimeFormat().resolvedOptions().timeZone,
    source: query.source,
    cli: query.cli,
    page: String(query.page)
  })
  const data = record(
    await request('/api/v1/usage/report?' + params, Method.Get, signal, undefined, 9000)
  )
  const dates = list(data.dates).map(day)
  const page = count(data.page)
  const pageSize = count(data.pageSize)
  if (dates.length !== Number(query.days) || page < 1 || pageSize < 1)
    throw new Error('用量报表范围无效')
  return {
    ...totals(data),
    sessions: count(data.sessions),
    botSessions: count(data.botSessions),
    agentSessions: count(data.agentSessions),
    costSessions: count(data.costSessions),
    clis: list(data.clis).map(cli),
    providers: list(data.providers).map(provider),
    dates,
    rows: list(data.rows).map(session),
    page,
    pageSize
  }
}
