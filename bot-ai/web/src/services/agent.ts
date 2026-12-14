/** Agent 与用量的同源请求。此模块不保存工作流状态。
 * @example
 * import { readAgentSessions } from '@/services/agent'
 * const sessions = await readAgentSessions(signal)
 */
import { AiProvider, BotTurnState } from '@/pages/bot/types'
import { parseAttachments, type AgentAttachment, type AgentUpload } from './agent-attachments'
import { isExecutionRecord, type ExecutionRecord } from './execution-records'
import { Method, object, request } from './local-request'
import { isEffort, type AIPreferences } from './workbench-settings'

/** 通过 Go ACP 连接的固定品牌。 */
export type AgentProvider = AiProvider

/** Go 仍持有的 Agent 终端身份，设置或授权辅助终端不可见。 */
interface AgentTerminalIdentity {
  /** 需要只读接入的真实 PTY UUID。 */ id: string
  /** 已绑定的 Agent 归档 UUID，未绑定时为空。 */ archiveId?: string
  /** 原连接 UUID 或固定厂商品牌。 */ connection: string
  /** CLI 的原有厂商。 */ provider: AiProvider
  /** 已登记工作区或空字符串。 */ workspaceId: string
}

/** 查找当前服务仍活跃的 Agent 终端，支持 Web 与 Desktop 共同复用。
 * @param signal 页面生命周期。
 * @returns 已校验的活动终端身份。
 * @example
 * const terminals = await readActiveAgentTerminals(controller.signal)
 */
export async function readActiveAgentTerminals(
  signal: AbortSignal
): Promise<AgentTerminalIdentity[]> {
  const providers = new Set<string>(Object.values(AiProvider))
  return list(await request('/api/v1/agent/terminals', Method.Get, signal)).map((value) => {
    const data = object(value)
    if (
      !data ||
      typeof data.id !== 'string' ||
      typeof data.connection !== 'string' ||
      typeof data.workspaceId !== 'string' ||
      (data.archiveId !== undefined && typeof data.archiveId !== 'string') ||
      typeof data.provider !== 'string' ||
      !providers.has(data.provider)
    )
      throw new Error('进行中的 Agent 终端格式不正确')
    const provider = Object.values(AiProvider).find((item) => item === data.provider)
    if (provider === undefined) throw new Error('Agent 终端品牌无效')
    return {
      id: data.id,
      connection: data.connection,
      workspaceId: data.workspaceId,
      archiveId: data.archiveId,
      provider
    }
  })
}

/** Go 已配置的 ACP 连接。 */
export interface AgentConnection {
  /** 连接品牌。 */ provider: AgentProvider
  /** 空时是默认品牌，否则为独立连接的 UUID。 */ id: string
  /** 独立连接自定义显示名，旧品牌为空。 */ name: string
  /** 是否为命名默认连接。 */ preferred: boolean
  /** 当前 Go 服务是否已找到适配器。 */ available: boolean
  /** 是否可在登记项目执行。 */ localWorkspace: boolean
  /** 支持显式原生终端。 */ terminalAvailable: boolean
  /** Go 可通过当前连接向 Claude ACP 请求手动审批。 */ manualApprovalSelectable: boolean
  /** 当前连接保存的默认模型和思考等级。 */ preferences: AIPreferences
}

/** 最近一轮对应的目录筛选状态。 */
export enum AgentActivity {
  /** 未发送首轮。 */ Draft = 'draft',
  /** 正在运行。 */ Running = 'running',
  /** 原生终端等待授权。 */ WaitingPermission = 'waiting_permission',
  /** 原生终端等待回答。 */ WaitingAnswer = 'waiting_answer',
  /** 原生终端等待其他操作。 */ WaitingInput = 'waiting_input',
  /** 旧服务曾将普通完成投影为待确认。新界面读取后按已结算展示。 */ Review = 'review',
  /** 已结算。 */ Idle = 'idle'
}

/** 可在历史里向用户解释的 Agent 轮次问题。 */
export enum AgentTurnIssue {
  /** 当前连接把工具协议误发到正文，用户指令已保留。 */ ToolProtocol = 'tool_protocol',
  /** Claude ACP 未确认手动模式，任务未交给模型。 */ ManualApproval = 'manual_approval_unconfirmed',
  /** 当前连接未确认所选的原生权限模式。 */ PermissionUnconfirmed = 'permission_unconfirmed'
}

/** 当前 Agent 轮次的工具权限选择。 */
export enum AgentPermissionMode {
  /** 由本机连接选择其默认权限。 */ ToolDefault = 'tool_default',
  /** 提交本轮前必须得到 Claude ACP 的手动审批确认。 */ Manual = 'manual'
}

/** Agent 记录的创建入口，旧服务省略时按普通聊天读入。 */
export enum AgentSessionKind {
  /** 支持在工作台编辑草稿和继续聊天。 */ Chat = 'chat',
  /** 原生终端已提交的问答归档。 */ Terminal = 'terminal'
}

/** 独立项目会话。 */
export interface AgentSession {
  /** 稳定会话 ID。 */ id: string
  /** 已登记工作空间 ID，空串使用临时目录。 */ workspaceId: string
  /** 创建标签时选定的 ACP 品牌。 */ provider: AgentProvider
  /** 保存的命名连接 UUID，旧品牌为空字符串。 */ connectionId: string
  /** 会话的来源与工作台可用操作。 */ kind: AgentSessionKind
  /** 首条任务的简短标题，未发送时是新对话。 */ title: string
  /** 历史预览使用的最近一轮短摘要。 */ summary: string
  /** 侧栏使用的最近已完成轮次回复摘录，缺失时为空。 */ description: string
  /** 当前草稿的保存修订。 */ revision: number
  /** 已保存草稿。 */ draft: string
  /** 已随交接保存的草稿附件。 */ draftAttachments: AgentAttachment[]
  /** 最近修改 Unix 毫秒。 */ updatedAt: number
  /** 最近一轮的目录状态。 */ activity: AgentActivity
  /** 仍在执行的原生终端已经收到本轮公开回复。 */ terminalHasReply?: boolean
  /** 归档会话只在历史出现。 */ archived: boolean
}

/** 已落库的 Agent 轮次和公开回复。 */
export interface AgentTurn {
  /** 本轮幂等身份。 */ id: string
  /** 用户的任务文本。 */ request: string
  /** 已随本轮发送的原文件。 */ attachments: AgentAttachment[]
  /** 已保存的公开正文。 */ reply: string
  /** 按首次出现顺序保存的真实动作，旧轮次省略。 */ executionRecords?: ExecutionRecord[]
  /** 从受理到结算的毫秒数，旧轮次或运行中省略。 */ elapsedMs?: number
  /** 已确认的原生追加，旧记录省略。 */ nativeInputs?: string[]
  /** 当前运行或结算状态。 */ state: BotTurnState
  /** Go 明确识别的问题，普通轮次省略。 */ issue?: AgentTurnIssue
  /** 已持久化用户确认。 */ accepted: boolean
}

/** Agent 的有界轮次页，详情及工作台共用。 */
export interface AgentTurnPage {
  /** 当前页的轮次，按发生顺序排列。 */ items: AgentTurn[]
  /** 更早一页的排他游标，末页省略。 */ nextBefore?: string
}

/** 用量的工作台来源。 */
export enum UsageSource {
  /** Bot 文本对话。 */ Bot = 'bot',
  /** 独立 Agent 会话。 */ Agent = 'agent'
}

/** 可选的实际 Token 计量字段。 */
interface Tokens {
  /** 已上报输入或 null。 */ inputTokens: number | null
  /** 已上报输出或 null。 */ outputTokens: number | null
  /** 已上报缓存读取或 null。 */ cachedTokens: number | null
}

/** 一次真实模型调用收据。 */
export interface UsageEntry extends Tokens {
  /** 来源工作台。 */ source: UsageSource
  /** 对话或 Bot 标题。 */ title: string
  /** 实际调用的品牌。 */ provider: AgentProvider
  /** 轮次状态。 */ state: BotTurnState
  /** Unix 毫秒。 */ at: number
}

/** 用量合计和最近明细。 */
export interface UsageView extends Tokens {
  /** 累计调用数。 */ runs: number
  /** 提供实际 Token 数据的调用数。 */ reported: number
  /** 最近 100 条记录。 */ entries: UsageEntry[]
}

/** 限定 Agent 的供应商协议值。
 * @param value 不可信品牌值。
 * @returns 是否为当前可选 ACP 品牌。
 */
export function isAgentProvider(value: unknown): value is AgentProvider {
  return Object.values(AiProvider).some((provider) => provider === value)
}

/** 检查 Go 轮次状态枚举值。
 * @param value 响应中的原始状态。
 * @returns 是否为已定义的工作台状态。
 */
function isTurnState(value: unknown): value is BotTurnState {
  return Object.values(BotTurnState).some((state) => state === value)
}

/** 保证公共查询返回列表。
 * @param value Go 反序列化的响应。
 * @returns 未知值列表。
 * @throws 不是数组时抛错。
 */
function list(value: unknown): unknown[] {
  if (!Array.isArray(value)) throw new Error('本地服务列表格式无效')
  return value
}

/** 校验一个 Agent 会话。
 * @param raw Go 响应。
 * @returns 符合契约的独立会话。
 * @throws 响应格式错误。
 */
function parseSession(raw: unknown): AgentSession {
  const data = object(raw)
  const activity = Object.values(AgentActivity).find((item) => item === data?.activity)
  const kind =
    data?.kind === undefined
      ? AgentSessionKind.Chat
      : Object.values(AgentSessionKind).find((item) => item === data.kind)
  if (
    !data ||
    typeof data.id !== 'string' ||
    typeof data.workspaceId !== 'string' ||
    typeof data.title !== 'string' ||
    typeof data.summary !== 'string' ||
    (data.description !== undefined && typeof data.description !== 'string') ||
    typeof data.revision !== 'number' ||
    typeof data.draft !== 'string' ||
    typeof data.updatedAt !== 'number' ||
    typeof data.archived !== 'boolean' ||
    (data.terminalHasReply !== undefined && typeof data.terminalHasReply !== 'boolean') ||
    !activity ||
    !kind ||
    (data.connectionId !== undefined && typeof data.connectionId !== 'string') ||
    !isAgentProvider(data.provider)
  )
    throw new Error('Agent 会话格式无效')
  return {
    id: data.id,
    workspaceId: data.workspaceId,
    title: data.title,
    summary: data.summary,
    description: data.description ?? '',
    revision: data.revision,
    draft: data.draft,
    draftAttachments: parseAttachments(data.draftAttachments),
    provider: data.provider,
    connectionId: data.connectionId ?? '',
    updatedAt: data.updatedAt,
    archived: data.archived,
    terminalHasReply: data.terminalHasReply,
    kind,
    activity
  }
}

/** Agent 本机同源入口。 */
const agent = '/api/v1/agent'

/** 读取真实可用的 ACP 品牌。
 * @param signal 调用生命周期。
 * @returns Go 的连接投影。
 * @throws 查询或解码失败。
 */
export async function readAgentConnections(signal: AbortSignal): Promise<AgentConnection[]> {
  return list(await request(agent + '/providers', Method.Get, signal)).map((raw) => {
    const value = object(raw)
    const preferences = object(value?.preferences)
    const model = preferences?.model
    const effort = preferences?.effort
    if (
      !value ||
      !isAgentProvider(value.provider) ||
      typeof value.available !== 'boolean' ||
      typeof value.localWorkspace !== 'boolean' ||
      typeof value.terminalAvailable !== 'boolean' ||
      (value.manualApprovalSelectable !== undefined &&
        typeof value.manualApprovalSelectable !== 'boolean') ||
      typeof model !== 'string' ||
      !isEffort(effort)
    )
      throw new Error('CLI 连接格式无效')
    return {
      provider: value.provider,
      id: typeof value.id === 'string' ? value.id : '',
      name: typeof value.name === 'string' ? value.name : '',
      preferred: value.preferred === true,
      available: value.available,
      localWorkspace: value.localWorkspace,
      terminalAvailable: value.terminalAvailable,
      manualApprovalSelectable: value.manualApprovalSelectable === true,
      preferences: { model, effort }
    }
  })
}

/** 读取独立会话目录。
 * @param signal 调用生命周期。
 * @param query 可选的全文关键词，最多 100 个 UTF-16 单元。
 * @returns 已保存会话。
 * @throws 查询或解码失败。
 */
export async function readAgentSessions(signal: AbortSignal, query = ''): Promise<AgentSession[]> {
  return list(
    await request(agent + '/sessions?' + new URLSearchParams({ query }), Method.Get, signal)
  ).map(parseSession)
}

/** 以同一个幂等 ID 建立标签。
 * @param id 客户端生成的会话地址。
 * @param workspaceId 已选工作空间。
 * @param provider 指定的 ACP 品牌。
 * @param connectionId 指定命名连接，空字符串沿用品牌连接。
 * @param signal 调用生命周期。
 * @param draft 可选的交接草稿，与标签原子创建。
 * @param attachments 用户明确选定的交接文件快照。
 * @returns 已创建会话。
 * @throws 校验、请求或解码失败。
 */
export async function createAgentSession(
  id: string,
  workspaceId: string,
  provider: AgentProvider,
  connectionId: string,
  signal: AbortSignal,
  draft?: string,
  attachments?: AgentUpload[]
): Promise<AgentSession> {
  return parseSession(
    await request(agent + '/sessions', Method.Post, signal, {
      id,
      workspaceId,
      provider,
      connectionId,
      draft,
      attachments
    })
  )
}

/** 保存一个会话的独立草稿。
 * @param session 要保存的会话和当前版本。
 * @param draft 本次用户明确保存的正文。
 * @param signal 调用生命周期。
 * @returns 服务更新后的会话。
 * @throws 版本、验证或网络错误。
 */
export async function saveAgentDraft(
  session: AgentSession,
  draft: string,
  signal: AbortSignal
): Promise<AgentSession> {
  return parseSession(
    await request(
      agent + '/sessions/' + encodeURIComponent(session.id) + '/draft',
      Method.Put,
      signal,
      { revision: session.revision, draft }
    )
  )
}

/** 读回已保存的 Agent 正文与更早的排他游标。
 * @param id 当前会话标识。
 * @param signal 调用生命周期。
 * @param before 已显示的最早轮次，缺省读取最新窗口。
 * @returns 游标之前的有界轮次。
 * @throws 读取或解码失败。
 * @example
 * const page = await readAgentTurnPage(sessionId, controller.signal)
 * if (page.nextBefore) await readAgentTurnPage(sessionId, controller.signal, page.nextBefore)
 */
export async function readAgentTurnPage(
  id: string,
  signal: AbortSignal,
  before = ''
): Promise<AgentTurnPage> {
  const path = agent + '/sessions/' + encodeURIComponent(id) + '/turns?'
  const data = object(
    await request(path + new URLSearchParams({ before, paged: 'true' }), Method.Get, signal)
  )
  if (!data || (data.nextBefore !== undefined && typeof data.nextBefore !== 'string'))
    throw new Error('Agent 消息分页格式无效')
  return { items: parseAgentTurns(data.items), nextBefore: data.nextBefore }
}

/** 验证当前 Agent 正文页的消息、时间和附件契约。
 * @param value Go 返回且尚未经校验的正文列表。
 * @returns 解析后的会话轮次。
 * @throws 正文或执行记录格式不正确。
 */
function parseAgentTurns(value: unknown): AgentTurn[] {
  return list(value).map((raw) => {
    const info = object(raw)
    if (
      !info ||
      typeof info.id !== 'string' ||
      typeof info.request !== 'string' ||
      typeof info.reply !== 'string' ||
      !isTurnState(info.state) ||
      (info.issue !== undefined &&
        info.issue !== AgentTurnIssue.ToolProtocol &&
        info.issue !== AgentTurnIssue.ManualApproval &&
        info.issue !== AgentTurnIssue.PermissionUnconfirmed) ||
      typeof info.accepted !== 'boolean' ||
      (info.elapsedMs !== undefined &&
        (typeof info.elapsedMs !== 'number' ||
          !Number.isSafeInteger(info.elapsedMs) ||
          info.elapsedMs < 0))
    )
      throw new Error('Agent 消息格式无效')
    const records = info.executionRecords
    if (
      records !== undefined &&
      (!Array.isArray(records) || records.length > 64 || !records.every(isExecutionRecord))
    )
      throw new Error('Agent 执行记录格式无效')
    const nativeInputs =
      info.nativeInputs === undefined
        ? undefined
        : list(info.nativeInputs).map((input) => {
            if (typeof input !== 'string') throw new Error('Agent 原生追加记录无效')
            return input
          })
    return {
      id: info.id,
      request: info.request,
      attachments: parseAttachments(info.attachments),
      reply: info.reply,
      executionRecords: records,
      elapsedMs: info.elapsedMs,
      state: info.state,
      issue: info.issue,
      accepted: info.accepted,
      nativeInputs
    }
  })
}

/** 通知 Go 取消本轮，持久化终态由原消息流确认。
 * @param id 运行中的轮次 ID。
 * @param signal 调用生命周期。
 * @returns HTTP 确认已接收。
 * @throws 当前活动轮次不存在或连接异常。
 */
export async function stopAgentTurn(id: string, signal: AbortSignal): Promise<void> {
  await request(agent + '/turns/' + encodeURIComponent(id) + '/stop', Method.Post, signal, {})
}

/** 校验非负计量数据；没有上报时保留空值。
 * @param data 用量汇总或行对象。
 * @returns 实际 Token 字段。
 * @throws 计量格式错误。
 */
function tokens(data: Record<string, unknown>): Tokens {
  const { inputTokens, outputTokens, cachedTokens } = data
  if (
    (inputTokens !== null && typeof inputTokens !== 'number') ||
    (outputTokens !== null && typeof outputTokens !== 'number') ||
    (cachedTokens !== null && typeof cachedTokens !== 'number')
  )
    throw new Error('Token 计量格式无效')
  return { inputTokens, outputTokens, cachedTokens }
}

/** 设置会话归档状态，保留原草稿和正文。
 * @param id 会话 UUID。
 * @param archived 目标归档状态。
 * @param signal 界面生命周期。
 * @returns 去重后已保存的会话摘要。
 * @throws 请求失败或返回格式无效。
 */
export async function archiveAgentSession(
  id: string,
  archived: boolean,
  signal: AbortSignal
): Promise<AgentSession> {
  return parseSession(
    await request(agent + '/sessions/' + encodeURIComponent(id) + '/archive', Method.Put, signal, {
      archived
    })
  )
}

/** 读取实际的本机用量。
 * @param days 统计天数，服务接受 7 和 30。
 * @param signal 调用生命周期。
 * @returns 汇总及近期明细。
 * @throws 查询或格式错误。
 */
export async function readUsage(days: number, signal: AbortSignal): Promise<UsageView> {
  const data = object(await request('/api/v1/usage?days=' + days, Method.Get, signal))
  if (!data || typeof data.runs !== 'number' || typeof data.reported !== 'number')
    throw new Error('用量响应无效')
  const entries = list(data.entries).map((raw) => {
    const item = object(raw)
    if (
      !item ||
      (item.source !== UsageSource.Bot && item.source !== UsageSource.Agent) ||
      typeof item.title !== 'string' ||
      typeof item.at !== 'number' ||
      !isAgentProvider(item.provider) ||
      !isTurnState(item.state)
    )
      throw new Error('用量明细无效')
    return {
      source: item.source,
      title: item.title,
      provider: item.provider,
      at: item.at,
      state: item.state,
      ...tokens(item)
    }
  })
  return { runs: data.runs, reported: data.reported, entries, ...tokens(data) }
}

/** 从工作台移除用户明确删除的会话。
 * @param id 已保存会话 UUID。
 * @param signal 历史窗的当前调用周期。
 * @returns Go 确认删除后完成。
 * @throws 会话仍在运行或本机请求失败。
 */
export async function deleteAgentSession(id: string, signal: AbortSignal): Promise<void> {
  await request(agent + '/sessions/' + encodeURIComponent(id), Method.Delete, signal)
}

/** 已确认归属当前项目的 UTF-8 文本预览。 */
export interface AgentArtifact {
  /** 根目录内相对路径。 */ path: string
  /** 经过大小和编码校验的正文。 */ text: string
  /** 正文字节数。 */ bytes: number
}

/** 从本地 Go 读取用户明确选择的项目文本。
 * @param id 项目对话 UUID。
 * @param path 根目录内的相对路径。
 * @param signal 关闭或切进其他结果时取消。
 * @returns 有界文本及相对路径。
 * @throws 文件不存在、不在项目范围内或响应不合法。
 */
export async function readAgentArtifact(
  id: string,
  path: string,
  signal: AbortSignal
): Promise<AgentArtifact> {
  const url =
    agent + '/sessions/' + encodeURIComponent(id) + '/artifact?' + new URLSearchParams({ path })
  const item = object(await request(url, Method.Get, signal))
  if (
    typeof item?.path !== 'string' ||
    typeof item.text !== 'string' ||
    typeof item.bytes !== 'number'
  )
    throw new Error('项目文件预览响应无效')
  return { path: item.path, text: item.text, bytes: item.bytes }
}

/** 读取一项真实会话摘要，用于只更新已完成的标签。
 * @param id 当前会话 UUID。
 * @param signal 当前页面的调用周期。
 * @returns 此标签最新草稿修订、目录详情与归档状态。
 * @throws 读取或校验失败。
 */
export async function readAgentSession(id: string, signal: AbortSignal): Promise<AgentSession> {
  return parseSession(
    await request(agent + '/sessions/' + encodeURIComponent(id), Method.Get, signal)
  )
}

/** 按当前归档恢复原生会话，Go 负责校验连接、工作目录和命令来源。
 * @param archive 已保存的终端归档 UUID。
 * @param signal 页面卸载时取消请求。
 * @returns 用于连接的实际 PTY 进程 UUID。
 * @throws 原生记录不可用、连接失败或响应无效。
 * @example
 * const terminalId = await resumeAgentTerminal(session.id, controller.signal)
 */
export async function resumeAgentTerminal(archive: string, signal: AbortSignal): Promise<string> {
  const value = object(
    await request(
      agent + '/sessions/' + encodeURIComponent(archive) + '/terminal/resume',
      Method.Post,
      signal,
      {},
      185_000
    )
  )
  if (typeof value?.id !== 'string' || !value.id) throw new Error('终端恢复结果无效')
  return value.id
}

/** 调用操作系统打开项目文件所在的目录，目标由 Go 在当前项目内重新核对。
 * @param id 已保存会话 UUID。
 * @param path 当前已打开的项目相对文件。
 * @param signal 用户操作的生命周期。
 * @returns 操作系统接受打开请求后完成。
 * @throws 当前目录不可用或文件不属于项目。
 */
export async function revealAgentArtifact(
  id: string,
  path: string,
  signal: AbortSignal
): Promise<void> {
  await request(
    agent + '/sessions/' + encodeURIComponent(id) + '/artifact/reveal',
    Method.Post,
    signal,
    { path }
  )
}
