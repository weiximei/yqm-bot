import {
  AiProvider,
  BotAvatarKind,
  BotHistoryRole,
  BotResultState,
  BotTurnState,
  BotKind,
  type BotConfiguration,
  type BotEntry,
  type BotHistoryConversation,
  type BotHistoryMessage,
  type BotHistoryPage,
  type BotListFilter,
  type BotView,
  BotTemplateCategory,
  type BotTemplate
} from '@/pages/bot/types'
import { Method, object, request } from './local-request'
import { GroupPhase, isGroupDispatch } from './group-dispatch'
import { isExecutionRecord } from './execution-records'
import { isBotImage } from './bot-images'

/** 当前同源 Bot 路由前缀。 */
const resource = '/api/v1/bots'

/** 核对 API 的数组字段。
 * @param value 待校验字段。
 * @returns 是否是字符串数组。
 */
function strings(value: unknown): value is string[] {
  return Array.isArray(value) && value.every((item: unknown) => typeof item === 'string')
}

/** 检查带公共展示字段的 Bot 项。
 * @param value API 对象。
 * @returns 字段和枚举值是否有效。
 */
function isEntry(value: unknown): value is BotEntry {
  const item = object(value)
  return (
    !!item &&
    typeof item.id === 'string' &&
    typeof item.name === 'string' &&
    typeof item.purpose === 'string' &&
    typeof item.deleteReason === 'string' &&
    typeof item.updatedAt === 'number' &&
    typeof item.version === 'number' &&
    typeof item.unread === 'boolean' &&
    typeof item.hasHistory === 'boolean' &&
    (item.preview === undefined || typeof item.preview === 'string') &&
    (item.groupPhase === undefined ||
      Object.values(GroupPhase).some((phase) => phase === item.groupPhase)) &&
    (item.connectionId === undefined || typeof item.connectionId === 'string') &&
    strings(item.members) &&
    Object.values(BotKind).some((kind) => kind === item.kind) &&
    Object.values(AiProvider).some((provider) => provider === item.provider) &&
    Object.values(BotAvatarKind).some((avatar) => avatar === item.avatar)
  )
}

/** 校验配置载荷，拒绝把异常响应绑定到编辑表单。
 * @param value 单个记录的配置。
 * @returns 配置是否符合 API 契约。
 */
function isConfiguration(value: unknown): value is BotConfiguration {
  const item = object(value)
  return (
    !!item &&
    typeof item.name === 'string' &&
    typeof item.purpose === 'string' &&
    typeof item.instructions === 'string' &&
    typeof item.directory === 'string' &&
    (item.connectionId === undefined || typeof item.connectionId === 'string') &&
    typeof item.version === 'number' &&
    strings(item.members) &&
    Object.values(BotKind).some((kind) => kind === item.kind) &&
    Object.values(AiProvider).some((provider) => provider === item.provider) &&
    Object.values(BotAvatarKind).some((avatar) => avatar === item.avatar)
  )
}

/** 校验列表响应。
 * @param value 列表 JSON。
 * @returns 是否符合列表契约。
 */
function isView(value: unknown): value is BotView {
  const view = object(value)
  return (
    !!view &&
    Array.isArray(view.catalog) &&
    view.catalog.every(isEntry) &&
    strings(view.visibleIds) &&
    typeof view.selectedId === 'string' &&
    typeof view.unreadCount === 'number'
  )
}

/** 从 Go 获取当前列表、搜索结果和选择。
 * @param filter 组合的过滤输入。
 * @param signal 页面取消信号。
 * @returns 单次服务端视图。
 * @throws 网络、HTTP 或契约异常。
 * @example
 * import { listBots } from '@/services/bots'
 * import { BotKindFilter, BotProviderFilter } from '@/pages/bot/types'
 * const view = await listBots({ query: '', unreadOnly: false, kind: BotKindFilter.All, provider: BotProviderFilter.All }, new AbortController().signal)
 */
export async function listBots(filter: BotListFilter, signal: AbortSignal): Promise<BotView> {
  const query = new URLSearchParams({
    q: filter.query,
    kind: filter.kind,
    provider: filter.provider,
    unread: String(filter.unreadOnly)
  })
  const payload = await request(resource + '?' + query.toString(), Method.Get, signal)
  if (!isView(payload)) throw new Error('Bot 列表响应格式不正确')
  return payload
}

/** 校验 Go 返回的会话摘要。
 * @param value 单条未知 JSON。
 * @returns 是否符合历史摘要契约。
 */
function isHistoryConversation(value: unknown): value is BotHistoryConversation {
  const item = object(value)
  return (
    !!item &&
    typeof item.id === 'string' &&
    typeof item.active === 'boolean' &&
    typeof item.ordinal === 'number' &&
    typeof item.updatedAt === 'number' &&
    typeof item.messageCount === 'number'
  )
}

/** 校验历史正文及角色，正文保持纯文本。
 * @param value 单条未知 JSON。
 * @returns 是否符合只读消息契约。
 */
function isHistoryMessage(value: unknown): value is BotHistoryMessage {
  const item = object(value)
  const quote = object(item?.quote)
  return (
    !!item &&
    typeof item.id === 'string' &&
    (item.worktreeId === undefined || typeof item.worktreeId === 'string') &&
    typeof item.sequence === 'number' &&
    Number.isSafeInteger(item.sequence) &&
    item.sequence > 0 &&
    typeof item.speaker === 'string' &&
    (item.speakerId === undefined || typeof item.speakerId === 'string') &&
    (item.provider === undefined ||
      Object.values(AiProvider).some((provider) => provider === item.provider)) &&
    (item.speakerAvatar === '' ||
      Object.values(BotAvatarKind).some((avatar) => avatar === item.speakerAvatar)) &&
    typeof item.body === 'string' &&
    (item.nativeInputs === undefined || strings(item.nativeInputs)) &&
    (item.images === undefined ||
      (item.role === BotHistoryRole.User &&
        Array.isArray(item.images) &&
        item.images.length <= 3 &&
        item.images.every(isBotImage))) &&
    (item.executionRecords === undefined ||
      (Array.isArray(item.executionRecords) &&
        item.executionRecords.length <= 64 &&
        item.executionRecords.every(isExecutionRecord))) &&
    (item.elapsedMs === undefined ||
      (item.role === BotHistoryRole.Assistant &&
        typeof item.elapsedMs === 'number' &&
        Number.isSafeInteger(item.elapsedMs) &&
        item.elapsedMs >= 0)) &&
    (item.retryOf === undefined || (typeof item.retryOf === 'string' && !!item.retryOf)) &&
    (item.dispatch === undefined || isGroupDispatch(item.dispatch)) &&
    (item.source === undefined ||
      (item.role === BotHistoryRole.Assistant && isMessageReference(item.source))) &&
    (item.quote === undefined ||
      (item.role === BotHistoryRole.User &&
        typeof quote?.author === 'string' &&
        isMessageReference(quote))) &&
    (item.result === undefined ||
      item.result === BotResultState.Ready ||
      item.result === BotResultState.Accepted) &&
    (item.canPrepareFollowup === undefined || typeof item.canPrepareFollowup === 'boolean') &&
    (item.state === undefined ||
      Object.values(BotTurnState).some((state) => state === item.state)) &&
    (item.sentAt === null || typeof item.sentAt === 'number') &&
    Object.values(BotHistoryRole).some((role) => role === item.role)
  )
}

/** 校验消息引用的精确位置或明确的不可用标记。
 * @param value Go 返回的来源或主动引用对象。
 * @returns 是否具有可安全放入定位请求的字段。
 */
function isMessageReference(value: unknown): boolean {
  const source = object(value)
  return (
    !!source &&
    typeof source.id === 'string' &&
    typeof source.summary === 'string' &&
    typeof source.sequence === 'number' &&
    Number.isSafeInteger(source.sequence) &&
    (source.id ? source.sequence > 0 : source.sequence === 0 && !source.summary)
  )
}

/** 读取一个 Bot 的可切换会话。
 * @param botId Bot 或群聊 ID。
 * @param signal 页面取消信号。
 * @returns Go 返回的摘要，按原会话序号降序。
 * @throws HTTP、取消或契约异常。
 * @example
 * import { listBotConversations } from '@/services/bots'
 * const threads = await listBotConversations(botId, new AbortController().signal)
 */
export async function listBotConversations(
  botId: string,
  signal: AbortSignal
): Promise<BotHistoryConversation[]> {
  const result = await request(
    resource + '/' + encodeURIComponent(botId) + '/conversations',
    Method.Get,
    signal
  )
  if (!Array.isArray(result) || !result.every(isHistoryConversation))
    throw new Error('历史会话响应格式不正确')
  return result
}

/** 在 Go 中创建并打开一个空会话，重试同一次操作时复用请求 ID。
 * @param botId 目标 Bot 或群聊身份。
 * @param requestId 本次新建动作的 UUID v4。
 * @param signal 页面取消信号。
 * @returns 新建会话的当前摘要，重复请求返回同一地址。
 * @throws HTTP、取消或契约异常。
 * @example
 * import { createBotConversation } from '@/services/bots'
 * const thread = await createBotConversation(botId, crypto.randomUUID(), controller.signal)
 */
export async function createBotConversation(
  botId: string,
  requestId: string,
  signal: AbortSignal
): Promise<BotHistoryConversation> {
  const result = await request(
    resource + '/' + encodeURIComponent(botId) + '/conversations',
    Method.Post,
    signal,
    { requestId }
  )
  if (!isHistoryConversation(result)) throw new Error('新建对话响应格式不正确')
  return result
}

/** 保存用户切回的会话，刷新时由 Go 恢复。
 * @param botId 会话所属 Bot 或群聊。
 * @param conversationId 用户选中的会话 ID。
 * @param signal 页面取消信号。
 * @returns Go 确认保存后返回。
 * @throws HTTP、取消或超时。
 * @example
 * import { selectBotConversation } from '@/services/bots'
 * await selectBotConversation(botId, conversationId, controller.signal)
 */
export async function selectBotConversation(
  botId: string,
  conversationId: string,
  signal: AbortSignal
): Promise<void> {
  await request(
    resource +
      '/' +
      encodeURIComponent(botId) +
      '/conversations/' +
      encodeURIComponent(conversationId) +
      '/selection',
    Method.Post,
    signal,
    {}
  )
}

/** 从 Go 读取已有回复的后续草稿。此请求仅准备可编辑正文。
 * @param botId 原 Bot 身份。
 * @param conversationId 当前原会话。
 * @param replyId 已经结算的回复身份。
 * @param signal 页面取消信号。
 * @returns 含原任务和公开结果的草稿。
 * @throws HTTP、取消、超时或无效响应。
 * @example
 * import { prepareBotFollowup } from '@/services/bots'
 * const text = await prepareBotFollowup(botId, conversationId, replyId, controller.signal)
 */
export async function prepareBotFollowup(
  botId: string,
  conversationId: string,
  replyId: string,
  signal: AbortSignal
): Promise<string> {
  const path =
    resource +
    '/' +
    encodeURIComponent(botId) +
    '/conversations/' +
    encodeURIComponent(conversationId) +
    '/messages/' +
    encodeURIComponent(replyId) +
    '/followup'
  const result = object(await request(path, Method.Get, signal))
  if (!result || typeof result.text !== 'string' || !result.text || result.text.length > 20_000)
    throw new Error('后续任务草稿格式不正确')
  return result.text
}

/** 接受已经保存的助手结果，Go 检查归属并幂等保存。
 * @param botId 原 Bot 身份。
 * @param conversationId 结果所在会话。
 * @param replyId 需要接受的回复地址。
 * @param signal 调用方的生命周期。
 * @returns 服务确认持久化后结束。
 * @throws 服务未确认或请求取消。
 * @example await acceptBotResult(bot.id, conversationId, message.id, controller.signal)
 */
export async function acceptBotResult(
  botId: string,
  conversationId: string,
  replyId: string,
  signal: AbortSignal
): Promise<void> {
  await request(
    resource +
      '/' +
      encodeURIComponent(botId) +
      '/conversations/' +
      encodeURIComponent(conversationId) +
      '/messages/' +
      encodeURIComponent(replyId) +
      '/result',
    Method.Put,
    signal,
    {}
  )
}

/** 读取已归属给指定 Bot 的一页历史消息。
 * @param botId Bot 或群聊 ID。
 * @param conversationId Go 会话身份。
 * @param before Go 颁发的排他游标；0 请求最近一页。
 * @param signal 页面取消信号。
 * @returns 当前页正文与下一页游标。
 * @throws HTTP、取消或契约异常。
 * @example
 * import { listBotHistoryMessages } from '@/services/bots'
 * const page = await listBotHistoryMessages(botId, threadId, 0, new AbortController().signal)
 */
export async function listBotHistoryMessages(
  botId: string,
  conversationId: string,
  before: number,
  signal: AbortSignal
): Promise<BotHistoryPage> {
  const path =
    resource +
    '/' +
    encodeURIComponent(botId) +
    '/conversations/' +
    encodeURIComponent(conversationId) +
    '/messages'
  const result = object(
    await request(path + (before ? '?before=' + before : ''), Method.Get, signal)
  )
  if (
    !result ||
    !Array.isArray(result.messages) ||
    !result.messages.every(isHistoryMessage) ||
    typeof result.before !== 'number' ||
    !Number.isSafeInteger(result.before) ||
    result.before < 0
  ) {
    throw new Error('历史消息响应格式不正确')
  }
  if (result.worktreeId !== undefined && typeof result.worktreeId !== 'string')
    throw new Error('会话独立工作区身份无效')
  return { messages: result.messages, before: result.before, worktreeId: result.worktreeId }
}

/** 读取一项的编辑配置。
 * @param id Bot 或群聊身份。
 * @param signal 页面取消信号。
 * @returns 当前版本配置。
 * @throws 网络、HTTP 或契约异常。
 */
export async function loadBot(id: string, signal: AbortSignal): Promise<BotConfiguration> {
  const data = await request(resource + '/' + encodeURIComponent(id), Method.Get, signal)
  if (!isConfiguration(data)) throw new Error('Bot 配置响应格式不正确')
  return data
}

/** 保存表单，由 Go 校验和写入。
 * @param id 空串新建，其余编辑目标。
 * @param configuration 表单数据。
 * @param signal 页面取消信号。
 * @returns 持久化完成后结束。
 * @throws 请求、校验或持久化失败。
 */
export async function saveBot(
  id: string,
  configuration: BotConfiguration,
  signal: AbortSignal
): Promise<void> {
  await request(
    id ? resource + '/' + encodeURIComponent(id) : resource,
    id ? Method.Put : Method.Post,
    signal,
    configuration
  )
}

/** 请求服务选择记录并更新未读。
 * @param id 稳定身份。
 * @param signal 页面取消信号。
 * @returns 持久化完成后结束。
 * @throws 请求或持久化失败。
 */
export async function selectBot(id: string, signal: AbortSignal): Promise<void> {
  await request(resource + '/' + encodeURIComponent(id) + '/selection', Method.Post, signal, {})
}

/** 请求服务保存未读状态。
 * @param id 稳定身份。
 * @param unread 是否未读。
 * @param signal 页面取消信号。
 * @returns 持久化完成后结束。
 * @throws 请求或持久化失败。
 */
export async function setBotUnread(
  id: string,
  unread: boolean,
  signal: AbortSignal
): Promise<void> {
  await request(resource + '/' + encodeURIComponent(id) + '/unread', Method.Put, signal, { unread })
}

/** 请求服务软删除记录。
 * @param id 稳定身份。
 * @param version 确认时看到的配置版本。
 * @param signal 页面取消信号。
 * @returns 持久化完成后结束。
 * @throws 请求、冲突或持久化失败。
 */
export async function removeBot(id: string, version: number, signal: AbortSignal): Promise<void> {
  await request(resource + '/' + encodeURIComponent(id), Method.Delete, signal, { version })
}

/** 查询 Go 发布的内置模板。
 * @param query 关键词。
 * @param category 当前分类。
 * @param signal 弹窗或页面的取消信号。
 * @returns 筛选后的模板。
 * @throws 网络、HTTP 或契约异常。
 */
export async function listBotTemplates(
  query: string,
  category: BotTemplateCategory,
  signal: AbortSignal
): Promise<BotTemplate[]> {
  const params = new URLSearchParams({ q: query, category })
  const result = await request('/api/v1/bot-templates?' + params.toString(), Method.Get, signal)
  if (!Array.isArray(result) || !result.every(isTemplate)) throw new Error('Bot 模板响应格式不正确')
  return result
}

/** 检查模板契约。
 * @param value 未知的模板 JSON。
 * @returns 是否为可展示的模板对象。
 */
function isTemplate(value: unknown): value is BotTemplate {
  const item = object(value)
  return (
    !!item &&
    typeof item.id === 'string' &&
    typeof item.description === 'string' &&
    strings(item.abilities) &&
    isConfiguration(item.configuration) &&
    (item.skillId === undefined || typeof item.skillId === 'string') &&
    Object.values(BotTemplateCategory).some((category) => category === item.category)
  )
}
