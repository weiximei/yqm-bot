import { AiProvider, BotHistoryRole, type BotTurnState } from '@/pages/bot/types'
import { isAttachment, type AgentAttachment } from './agent-attachments'
import { Method, object, request } from './local-request'

/** 历史抽屉的数据范围，与 Go 请求值一致。 */
export enum HistoryScope {
  /** 本地保存的全部 Bot 对话。 */ All = 'all',
  /** 本窗口明确访问的对话。 */ Window = 'window',
  /** 当前 Bot 保存了相同项目目录的对话。 */ Project = 'project'
}

/** 历史时间或窗口访问顺序。 */
export enum HistoryOrder {
  /** 从最近到最早。 */ Recent = 'recent',
  /** 从最早到最近。 */ Oldest = 'oldest'
}

/** 历史分页位置由 Go 提供，筛选不变时才继续使用。 */
export interface HistoryCursor {
  /** Unix 毫秒或非正窗口访问序号。 */ rank: number
  /** 当前排序位置的会话 ID。 */ id: string
}

/** 历史抽屉的查询条件。 */
export interface HistoryQuery {
  /** 搜索词，至多 100 个 UTF-16 单元。 */ query: string
  /** 历史范围。 */ scope: HistoryScope
  /** 排序方向。 */ order: HistoryOrder
  /** 工具过滤，省略时为全部。 */ provider?: AiProvider
  /** 当前工作台 Bot ID，项目范围使用。 */ projectBotId?: string
  /** Agent 已登记项目 ID，范围为当前项目时查询同目录 Bot。 */ projectWorkspaceId?: string
  /** 最近优先的窗口访问 ID，最多 600 个。 */ visitedIds?: readonly string[]
  /** 继续分页的位置，首批省略。 */ after?: HistoryCursor
}

/** 历史列表的一条保存记录。 */
export interface HistoryEntry {
  /** 会话 ID。 */ id: string
  /** 原 Bot 或群聊 ID。 */ botId: string
  /** 当前保存的归属名。 */ botName: string
  /** 当前记录的工具。 */ provider: AiProvider
  /** 首条用户正文摘要或会话编号。 */ title: string
  /** 最近公开正文的短摘要。 */ summary: string
  /** 最近活动的 Unix 毫秒。 */ updatedAt: number
  /** 已保存正文的数量。 */ messageCount: number
  /** 服务允许尝试定位原 Bot。 */ canLocate: boolean
}

/** 一批历史会话及续读提示。 */
export interface HistoryList {
  /** 本批匹配结果。 */ items: HistoryEntry[]
  /** 还有匹配时提供位置。 */ next?: HistoryCursor
  /** 当前工作台还没有保存项目目录。 */ noProject: boolean
}

/** 预览中的有界公开正文。 */
interface HistoryPreviewMessage {
  /** 稳定消息地址。 */ id: string
  /** 保存角色。 */ role: BotHistoryRole
  /** 原显示名，未知时为空。 */ speaker: string
  /** 最多 20,000 个字符。 */ body: string
  /** 是否存在超出预览范围的正文。 */ truncated: boolean
  /** 随消息保存的原文件目录。 */ attachments?: AgentAttachment[]
  /** 终端已提交但尚无回复或已中断的状态。 */ state?: BotTurnState
}

/** 历史详情当前一页，消息按原发言顺序。 */
export interface HistoryPreview {
  /** 当前会话摘要。 */ entry: HistoryEntry
  /** 公开正文。 */ messages: HistoryPreviewMessage[]
  /** 是否存在更早的消息。 */ hasEarlier: boolean
  /** 更早一页的排他游标，末页省略。 */ nextBefore?: string
}

/** Go 已确认并保存切回的原会话。 */
export interface HistoryLocation {
  /** 现在选中的 Bot ID。 */ botId: string
  /** 该 Bot 保存的默认会话。 */ conversationId: string
}

/** 历史抽屉同源 API。 */
const resource = '/api/v1/conversation-history'

/** 校验服务器的会话摘要。
 * @param value 未验证的 JSON 值。
 * @returns 值是否符合历史目录契约。
 */
function isEntry(value: unknown): value is HistoryEntry {
  const entry = object(value)
  return (
    !!entry &&
    typeof entry.id === 'string' &&
    typeof entry.botId === 'string' &&
    typeof entry.botName === 'string' &&
    Object.values(AiProvider).some((item) => item === entry.provider) &&
    typeof entry.title === 'string' &&
    typeof entry.summary === 'string' &&
    typeof entry.updatedAt === 'number' &&
    Number.isSafeInteger(entry.updatedAt) &&
    typeof entry.messageCount === 'number' &&
    Number.isSafeInteger(entry.messageCount) &&
    typeof entry.canLocate === 'boolean'
  )
}

/** 校验 Go 返回的排他位置。
 * @param value 下一页的未知位置。
 * @returns 是否可以用于查询。
 */
function isCursor(value: unknown): value is HistoryCursor {
  const cursor = object(value)
  return (
    !!cursor &&
    typeof cursor.id === 'string' &&
    typeof cursor.rank === 'number' &&
    Number.isSafeInteger(cursor.rank)
  )
}

/** 校验预览中的公开正文。
 * @param value 未验证的消息。
 * @returns 是否符合预览协议。
 */
function isPreviewMessage(value: unknown): value is HistoryPreviewMessage {
  const message = object(value)
  return (
    !!message &&
    typeof message.id === 'string' &&
    Object.values(BotHistoryRole).some((role) => role === message.role) &&
    typeof message.speaker === 'string' &&
    typeof message.body === 'string' &&
    typeof message.truncated === 'boolean' &&
    (message.attachments === undefined ||
      (Array.isArray(message.attachments) && message.attachments.every(isAttachment)))
  )
}

/** 查询 Go 保存的历史目录。
 * @param query 当前筛选和分页位置。
 * @param signal 当筛选过期或抽屉关闭时取消。
 * @returns 有界目录及下页位置。
 * @throws 请求或协议错误。
 * @example
 * import { HistoryOrder, HistoryScope, listHistory } from '@/services/conversation-history'
 * const result = await listHistory({ query: '', scope: HistoryScope.All, order: HistoryOrder.Recent }, controller.signal)
 */
export async function listHistory(query: HistoryQuery, signal: AbortSignal): Promise<HistoryList> {
  const result = object(await request(resource + '/query', Method.Post, signal, query))
  if (
    !result ||
    !Array.isArray(result.items) ||
    !result.items.every(isEntry) ||
    (result.next !== undefined && !isCursor(result.next)) ||
    typeof result.noProject !== 'boolean'
  )
    throw new Error('历史目录格式不正确')
  return { items: result.items, next: result.next, noProject: result.noProject }
}

/** 只读预览原会话的公开正文。
 * @param id 历史会话 ID。
 * @param signal 抽屉关闭或换选时取消。
 * @param before Go 返回的当前页排他游标，缺省读取最新一页。
 * @returns 会话摘要和当前页正文。
 * @throws 请求或协议错误。
 * @example
 * import { readHistoryPreview } from '@/services/conversation-history'
 * const detail = await readHistoryPreview(entry.id, controller.signal)
 */
export async function readHistoryPreview(
  id: string,
  signal: AbortSignal,
  before = ''
): Promise<HistoryPreview> {
  const path = resource + '/' + encodeURIComponent(id) + '/preview'
  const result = object(
    await request(
      path + (before ? '?before=' + encodeURIComponent(before) : ''),
      Method.Get,
      signal
    )
  )
  if (
    !result ||
    !isEntry(result.entry) ||
    !Array.isArray(result.messages) ||
    !result.messages.every(isPreviewMessage) ||
    typeof result.hasEarlier !== 'boolean' ||
    (result.nextBefore !== undefined && typeof result.nextBefore !== 'string')
  )
    throw new Error('历史预览格式不正确')
  return {
    entry: result.entry,
    messages: result.messages,
    hasEarlier: result.hasEarlier,
    nextBefore: result.nextBefore
  }
}

/** 请求 Go 切回选中的原会话。
 * @param id 历史会话 ID。
 * @param signal 工作台取消信号。
 * @returns 已保存的定位地址。
 * @throws 请求或协议错误。
 * @example
 * import { locateHistory } from '@/services/conversation-history'
 * const address = await locateHistory(entry.id, controller.signal)
 */
export async function locateHistory(id: string, signal: AbortSignal): Promise<HistoryLocation> {
  const result = object(
    await request(resource + '/' + encodeURIComponent(id) + '/locate', Method.Post, signal, {})
  )
  if (!result || typeof result.botId !== 'string' || result.conversationId !== id)
    throw new Error('原会话定位格式不正确')
  return { botId: result.botId, conversationId: result.conversationId }
}
