import type { McpSelection } from '@/services/mcp-center'
import type { SkillSelection } from '@/services/skill-center'
import { feedbackHeaders } from './feedback-model'
import { parsePending, type PendingFeedback } from './native-feedback'
import { AiProvider, BotAvatarKind, BotTurnState } from '@/pages/bot/types'
import type { AgentUpload } from './agent-attachments'
import type { AgentPermissionMode } from './agent'
import type { BoundPermission, PermissionSelection } from './ai-permissions'
import type { AIPreferences } from './workbench-settings'
import { parseNativeEvent, type NativeEvent } from './native-conversation'
import { isGroupDispatch, type GroupDispatch } from './group-dispatch'
import { LocalRequestError, Method, request } from './local-request'

/** 服务端可续接的工作台类型，Bot 与 Agent 的轮次身份隔离。 */
export enum LiveTurnScope {
  /** Bot 单聊和群聊。 */ Bot = 'bot',
  /** 独立 Agent 对话。 */ Agent = 'agent'
}

/** Go 正在处理的轮次，仅含只读订阅所需身份。 */
interface LiveTurnIdentity {
  /** Bot、群或 Agent 会话 UUID。 */ owner: string
  /** 已提交的轮次 UUID。 */ id: string
}

/** 列出同源服务仍持有的轮次。只返回已验证的订阅身份。
 * @param scope 当前正在恢复的工作台。
 * @param signal 调用方生命周期。
 * @returns 仍可订阅的轮次。
 * @example
 * const active = await readLiveTurns(LiveTurnScope.Agent, controller.signal)
 */
export async function readLiveTurns(
  scope: LiveTurnScope,
  signal: AbortSignal
): Promise<LiveTurnIdentity[]> {
  const rows = await request('/api/v1/live-turns/' + scope, Method.Get, signal)
  if (!Array.isArray(rows)) throw new Error('进行中的轮次格式无效')
  return rows.map((raw: unknown) => {
    if (
      !raw ||
      typeof raw !== 'object' ||
      !('owner' in raw) ||
      typeof raw.owner !== 'string' ||
      !('id' in raw) ||
      typeof raw.id !== 'string'
    )
      throw new Error('进行中的轮次身份无效')
    return { owner: raw.owner, id: raw.id }
  })
}

/** 用只读流重新接回已经提交的轮次，沿用正常事件解析。
 * @param scope 原工作台。
 * @param owner 对话所属的 Bot、群或 Agent UUID。
 * @param id 原轮次 UUID。
 * @param signal 界面取消信号。
 * @param onEvent 顺序接收回放及实时事件。
 * @returns Go 确认的持久化终态。
 * @example
 * await reconnectTurn(LiveTurnScope.Agent, owner, id, controller.signal, renderEvent)
 */
export async function reconnectTurn(
  scope: LiveTurnScope,
  owner: string,
  id: string,
  signal: AbortSignal,
  onEvent: (event: ChatEvent) => void
): Promise<BotTurnState> {
  const response = await fetch(
    `/api/v1/live-turns/${scope}/${encodeURIComponent(owner)}/${encodeURIComponent(id)}`,
    {
      cache: 'no-store',
      headers: { Accept: 'application/x-ndjson' },
      signal
    }
  )
  return readChatResponse(response, onEvent)
}

/** Go 确认回复者后返回的展示快照。 */
export interface ChatSpeaker {
  /** Bot 的稳定身份，用于对应历史回复。 */ id: string
  /** 发送时的显示名。 */ name: string
  /** 发送时的头像。 */ avatar: BotAvatarKind
  /** 发送时使用的工具品牌，旧记录可省略。 */ provider?: AiProvider
}

/** 多成员轮次中 Go 预留的回复位置。 */
export interface ChatReply {
  /** 稳定回复消息 ID。 */ id: string
  /** 本轮发送时确认的成员。 */ speaker: ChatSpeaker
}

/** 单条回复或整轮已经结算的状态。 */
type ChatTerminal = BotTurnState.Completed | BotTurnState.Failed | BotTurnState.Interrupted

/** 群聊受众由 Go 解析；省略时沿用单聊或指定成员。 */
export enum ChatAudience {
  /** 发送时选择服务端确认的全体群成员。 */ All = 'all',
  /** 未显式提及时请群负责人分工。 */ Auto = 'auto'
}

/** 流事件协议仅由 Go 产生。 */
export enum ChatEventKind {
  /** 本轮已入库，返回实际会话。 */ Started = 'started',
  /** 在本轮累加正文。 */ Delta = 'delta',
  /** 原生问答或追加的有序事件。 */ Native = 'native',
  /** 一位成员开始生成。 */ ReplyStarted = 'replyStarted',
  /** 一位成员的回复状态已保存。 */ ReplyFinished = 'replyFinished',
  /** 更新群调度或接力状态。 */ Dispatch = 'dispatch',
  /** 服务器已保存明确的终态。 */ Finished = 'finished'
}

/** Go 按顺序回传消息写入、正文和终态。 */
export type ChatEvent =
  | {
      /** 本轮回复位置已保存。 */ kind: ChatEventKind.Started
      /** 已校验的会话 ID。 */ conversationId: string
      /** Go 确认的 Agent 会话标题，Bot 或旧版服务省略。 */ conversationTitle?: string
      /** 通过 v2 有序事件补读的回执身份。 */ feedback?: PendingFeedback
      /** 服务已保存的任务回执，简单问答可省略。 */ acknowledgement?: string
      /** Go 落库的正文，群聊包含实际 @ 名称或 @全员。 */ userText: string
      /** 重新分配复用的原始用户消息。 */ sourceId?: string
      /** 重新分配原消息的历史位置。 */ sourceSequence?: number
      /** Go 确认的首位回复者，待指定成员时省略。 */ speaker?: ChatSpeaker
      /** 此轮写入的首条记录序号，兼容更早服务。 */ firstSequence?: number
      /** 独立重处理最初对应的回复。 */ retryOf?: string
      /** 多成员回合的排队顺序，单人时不提供。 */ replies?: ChatReply[]
      /** 自动群聊的负责人记录。 */ dispatch?: GroupDispatch
    }
  | {
      /** 正文增量。 */ kind: ChatEventKind.Delta
      /** 需要追加的文本。 */ text: string
      /** 多成员流的回复 ID，单人时省略。 */ replyId?: string
    }
  | {
      /** 原生交互事件。 */ kind: ChatEventKind.Native
      /** 所属回复。 */ replyId: string
      /** 当前动作。 */ native: NativeEvent
    }
  | { /** 成员开始生成。 */ kind: ChatEventKind.ReplyStarted; /** 回复地址。 */ replyId: string }
  | {
      /** 成员独立结束。 */ kind: ChatEventKind.ReplyFinished
      /** 回复地址。 */ replyId: string
      /** 已落库的成员终态。 */ state: ChatTerminal
    }
  | {
      /** 群调度状态更新。 */ kind: ChatEventKind.Dispatch
      /** 当前负责人记录。 */ dispatch: GroupDispatch
    }
  | {
      /** 回复已结算。 */ kind: ChatEventKind.Finished
      /** 已落库的终态。 */ state: ChatTerminal
      /** 自动群聊的最终状态。 */ dispatch?: GroupDispatch
    }

/** 浏览器提交的对话输入；Go 确认权限和归属。 */
export interface ChatInput {
  /** 当前明确选择的技能版本，旧请求省略。 */ skillSelection?: SkillSelection
  /** 本轮工具范围。 */ mcpSelection?: McpSelection

  /** 明确使用的独立工作区，默认沿用当前任务。 */ worktreeId?: string
  /** 是否要求独立助手生成待用户确认的结果。 */ resultRequested?: boolean
  /** 当前用户明确选择的已配置连接。 */ runtime?: {
    /** 公开的连接品牌。 */ provider: AiProvider
    /** 命名连接的稳定身份。 */ connectionId?: string
  }
  /** 仅覆盖此轮的已选模型及推理选项。 */ preferences?: AIPreferences
  /** 按本轮可能回复的 Bot 成员绑定原生权限值。 */ permissions?: Record<string, BoundPermission>
  /** 本轮幂等 UUID。 */ id: string
  /** 当前打开的会话；空串使用服务器默认会话。 */ conversationId: string
  /** 当前输入的正文。 */ text: string
  /** 用户主动引用的同会话旧消息 ID，缺省不引用。 */ quotedMessageId?: string
  /** Go 已确认暂存的图片身份，按本次草稿顺序。 */ imageIds?: string[]
  /** 被重新分配的原用户消息，重新分配时正文由 Go 读回。 */ groupSourceId?: string
  /** 被重新处理的已结算群回复。 */ groupRetryReplyId?: string
  /** 群聊指定的成员 ID 列表，顺序由用户选择，单聊省略。 */ memberIds?: readonly string[]
  /** 全员受众，与指定成员列表互斥；单聊省略。 */ audience?: ChatAudience
}

/** 服务端回复的 JSON 请求上限之外，客户端另有单帧缓冲上限。 */
const maxFrame = 512 * 1024
/** 每位成员的服务生成和结算最长等待时间，单位毫秒。 */
const replyTimeout = 125_000
/** 人工 CLI 对话在 Go 最多运行 30 分钟，浏览器另留结算与传输时间。 */
const cliReplyTimeout = 30 * 60_000 + 5_000
/** 群成员排队及并发限制由 Go 处理，订阅多保留三分钟等待时间。 */
const groupWaitTimeout = 3 * 60_000
/** 群聊契约最多允许的成员数，全员请求在 Go 确认人数前用此值限制等待。 */
const maxGroupMembers = 20
/** 等待本机 Go 确认停止请求的上限，单位毫秒。 */
const stopRequestTimeout = 8000

/** 读取 Go 错误中的可见文案，非 JSON 错误回退为当前操作提示。
 * @param response 失败的 HTTP 响应。
 * @param fallback Go 错误文案缺失时的提示。
 * @returns 包含可见文案的错误。
 */
async function chatError(response: Response, fallback: string): Promise<Error> {
  const value: unknown = await response.json().catch(() => undefined)
  const message =
    value && typeof value === 'object' && 'message' in value && typeof value.message === 'string'
      ? value.message
      : fallback
  return new LocalRequestError(message, response.status, value)
}

/** 请求 Go 停止当前活动回复。原流继续接收正文及落库后的终态。
 * @param botId 单聊助手或群聊 ID。
 * @param replyId 由原流确认的助手消息 ID。
 * @param signal 对话结束或页面卸载时取消本次 HTTP 请求。
 * @returns Go 接受停止请求后返回。
 * @throws 请求被拒绝、超时或断开时抛错，调用方仍以原流为准。
 * @example
 * import { stopChatReply } from '@/services/chat'
 * await stopChatReply(botId, activeReply.id, controller.signal)
 */
export async function stopChatReply(
  botId: string,
  replyId: string,
  signal: AbortSignal
): Promise<void> {
  const response = await fetch(
    '/api/v1/bots/' +
      encodeURIComponent(botId) +
      '/chat/replies/' +
      encodeURIComponent(replyId) +
      '/stop',
    {
      method: 'POST',
      cache: 'no-store',
      headers: { 'Content-Type': 'application/json' },
      body: '{}',
      signal: AbortSignal.any([signal, AbortSignal.timeout(stopRequestTimeout)])
    }
  )
  if (response.status !== 202) throw await chatError(response, '停止请求未确认')
}

/** 停止整轮群调度。实际结算由原流确认。
 * @param botId 当前群聊身份。
 * @param turnId 已受理的轮次 UUID。
 * @param signal 组件退出时取消停止请求。
 * @returns Go 确认接收停止请求后完成。
 * @throws 服务拒绝或未响应时抛出。
 * @example await stopGroupTurn(groupId, turnId, signal)
 */
export async function stopGroupTurn(
  botId: string,
  turnId: string,
  signal: AbortSignal
): Promise<void> {
  const response = await fetch(
    `/api/v1/bots/${encodeURIComponent(botId)}/chat/turns/${encodeURIComponent(turnId)}/stop`,
    {
      method: 'POST',
      cache: 'no-store',
      headers: { 'Content-Type': 'application/json' },
      body: '{}',
      signal: AbortSignal.any([signal, AbortSignal.timeout(stopRequestTimeout)])
    }
  )
  if (response.status !== 202) throw await chatError(response, '未能确认整轮停止')
}

/** 校验 Go NDJSON 单帧的类别与载荷。
 * @param line 一条完整 JSON 行。
 * @returns 可由页面消费的事件。
 * @throws 非法 JSON 或协议字段时抛错。
 */
function parseEvent(line: string): ChatEvent {
  const value: unknown = JSON.parse(line)
  if (typeof value !== 'object' || value === null || !('kind' in value))
    throw new Error('回复事件无效')
  const dispatch = 'dispatch' in value ? value.dispatch : undefined
  if (dispatch !== undefined && !isGroupDispatch(dispatch)) throw new Error('群调度记录无效')
  if (
    value.kind === ChatEventKind.Started &&
    'conversationId' in value &&
    typeof value.conversationId === 'string' &&
    value.conversationId &&
    'userText' in value &&
    typeof value.userText === 'string'
  ) {
    const speaker = 'speaker' in value && isChatSpeaker(value.speaker) ? value.speaker : undefined
    if (!speaker && !dispatch) throw new Error('回复者身份无效')
    const replies = 'replies' in value ? value.replies : undefined
    const conversationTitle = 'conversationTitle' in value ? value.conversationTitle : undefined
    if (conversationTitle !== undefined && typeof conversationTitle !== 'string')
      throw new Error('会话标题无效')
    const sourceId = 'sourceId' in value ? value.sourceId : undefined
    const sourceSequence = 'sourceSequence' in value ? value.sourceSequence : undefined
    const firstSequence = 'firstSequence' in value ? value.firstSequence : undefined
    if (
      firstSequence !== undefined &&
      (typeof firstSequence !== 'number' ||
        !Number.isSafeInteger(firstSequence) ||
        firstSequence <= 0)
    )
      throw new Error('会话消息顺序无效')
    if (
      sourceId !== undefined &&
      (typeof sourceId !== 'string' ||
        !sourceId ||
        typeof sourceSequence !== 'number' ||
        !Number.isSafeInteger(sourceSequence) ||
        sourceSequence <= 0)
    )
      throw new Error('重新分配的原消息无效')
    if (replies !== undefined && (!Array.isArray(replies) || !replies.every(isChatReply)))
      throw new Error('群聊回复地址无效')
    return {
      kind: value.kind,
      conversationId: value.conversationId,
      conversationTitle,
      userText: value.userText,
      feedback: parsePending('feedback' in value ? value.feedback : undefined),
      acknowledgement:
        'acknowledgement' in value && typeof value.acknowledgement === 'string'
          ? value.acknowledgement
          : undefined,
      speaker,
      firstSequence,
      retryOf: 'retryOf' in value && typeof value.retryOf === 'string' ? value.retryOf : undefined,
      replies,
      dispatch,
      sourceId: typeof sourceId === 'string' ? sourceId : undefined,
      sourceSequence: typeof sourceSequence === 'number' ? sourceSequence : undefined
    }
  }
  const replyId =
    'replyId' in value && typeof value.replyId === 'string' ? value.replyId : undefined
  if (value.kind === ChatEventKind.Dispatch && dispatch) return { kind: value.kind, dispatch }
  if (value.kind === ChatEventKind.Native && replyId && 'native' in value)
    return { kind: value.kind, replyId, native: parseNativeEvent(value.native) }
  if (value.kind === ChatEventKind.Delta && 'text' in value && typeof value.text === 'string')
    return { kind: value.kind, text: value.text, replyId }
  if (value.kind === ChatEventKind.ReplyStarted && replyId) return { kind: value.kind, replyId }
  if ('state' in value && isChatTerminal(value.state)) {
    if (value.kind === ChatEventKind.ReplyFinished && replyId)
      return { kind: value.kind, replyId, state: value.state }
    if (value.kind === ChatEventKind.Finished)
      return { kind: value.kind, state: value.state, dispatch }
  }
  throw new Error('回复事件无效')
}

/** 校验可结算的回复状态，排队和生成状态不能作为终态。
 * @param state Go 推送的未知状态值。
 * @returns 是否为合法终态。
 */
function isChatTerminal(state: unknown): state is ChatTerminal {
  return (
    state === BotTurnState.Completed ||
    state === BotTurnState.Failed ||
    state === BotTurnState.Interrupted
  )
}

/** 校验多成员开始事件中预留的回复位置。
 * @param value Go 推送的未知 JSON。
 * @returns 是否为有效的回复地址和身份快照。
 */
function isChatReply(value: unknown): value is ChatReply {
  return (
    typeof value === 'object' &&
    value !== null &&
    'id' in value &&
    typeof value.id === 'string' &&
    !!value.id &&
    'speaker' in value &&
    isChatSpeaker(value.speaker)
  )
}

/** 校验回复者快照及头像协议值。
 * @param value Go 发送的未知 JSON。
 * @returns 是否为可展示的回复者快照。
 */
function isChatSpeaker(value: unknown): value is ChatSpeaker {
  return (
    typeof value === 'object' &&
    value !== null &&
    'id' in value &&
    typeof value.id === 'string' &&
    !!value.id &&
    'name' in value &&
    typeof value.name === 'string' &&
    'avatar' in value &&
    Object.values(BotAvatarKind).some((avatar) => avatar === value.avatar) &&
    (!('provider' in value) ||
      Object.values(AiProvider).some((provider) => provider === value.provider))
  )
}

/** 发送一轮文本，按到达顺序消费 Go 流。连接断开不重发本轮。
 * @param botId 当前 Bot ID。
 * @param input 幂等身份、会话和正文。
 * @param signal 对话区卸载时取消本轮，工作台切换 Bot 时继续使用原连接。
 * @param onEvent 有序更新界面的回调。
 * @returns 持久化确认的轮次终态。
 * @throws HTTP 失败、取消、协议异常或缺少明确终态。
 * @example
 * import { sendChat } from '@/services/chat'
 * await sendChat(botId, { id: crypto.randomUUID(), conversationId, text }, signal, displayEvent)
 *
 * @example
 * import { ChatAudience, sendChat } from '@/services/chat'
 * await sendChat(groupId, { id: crypto.randomUUID(), conversationId, text, audience: ChatAudience.All }, signal, displayEvent)
 */
export async function sendChat(
  botId: string,
  input: ChatInput,
  signal: AbortSignal,
  onEvent: (event: ChatEvent) => void
): Promise<BotTurnState> {
  const replyLimit =
    input.audience === ChatAudience.All
      ? maxGroupMembers
      : input.audience === ChatAudience.Auto || input.groupSourceId
        ? 8
        : Math.max(1, input.memberIds?.length ?? 0)
  return postChatStream(
    '/api/v2/bots/' + encodeURIComponent(botId) + '/chat',
    input,
    signal,
    onEvent,
    replyLimit,
    cliReplyTimeout,
    groupWaitTimeout
  )
}

/** 通过真实 ACP Agent 会话发送任务，复用 Bot 流协议与取消。
 * @param sessionId Agent 工作台的会话地址。
 * @param input 本轮幂等身份及输入。
 * @param signal 页面退出时取消。
 * @param onEvent 依序展示响应。
 * @returns SQLite 确认终态。
 * @throws 请求、取消或协议错误。
 * @example
 * await sendAgentTurn(session.id, { id: crypto.randomUUID(), text: task }, signal, onEvent)
 */
export async function sendAgentTurn(
  sessionId: string,
  input: {
    /** 当前明确选择的技能版本，旧请求省略。 */ skillSelection?: SkillSelection
    /** 本轮工具范围。 */ mcpSelection?: McpSelection
    /** 浏览器生成的幂等轮次 UUID。 */
    id: string
    /** 本轮原始任务正文。 */
    text: string
    /** 当前轮次的模型和思考等级覆盖。 */
    preferences?: AIPreferences
    /** 当前轮次请求的工具权限模式，旧调用方可省略。 */
    permissionMode?: AgentPermissionMode
    /** 用户明确指定的原生权限值，空值沿用连接规则。 */
    permission?: PermissionSelection
    /** 要随受理事务清空的草稿版本。 */
    clearDraftRevision?: number
    /** 用户本次发送的附件原件。 */
    attachments?: AgentUpload[]
  },
  signal: AbortSignal,
  onEvent: (event: ChatEvent) => void
): Promise<BotTurnState> {
  return postChatStream(
    '/api/v2/agent/sessions/' + encodeURIComponent(sessionId) + '/turns',
    input,
    signal,
    onEvent,
    1,
    cliReplyTimeout
  )
}

/** 消费同源 NDJSON，验证单轮事件顺序。
 * @param url 已限定的内部 API 地址。
 * @param input 要发送的受控请求体。
 * @param signal 调用方的取消信号。
 * @param onEvent 按事件顺序同步通知页面。
 * @param replyLimit 用于计算轮次超时。
 * @param replyTimeoutMs 每条回复含结算的最大毫秒数，普通文本使用默认值。
 * @param waitTimeoutMs 回复之外的排队时间，默认无额外等待。
 * @returns 服务已确认的轮次终态。
 * @throws 服务异常或响应协议不完整。
 * @example
 * import { postChatStream } from '@/services/chat'
 * await postChatStream('/api/v1/agent/sessions/' + session.id + '/turns', input, signal, onEvent, 1)
 */
export async function postChatStream(
  url: string,
  input: object,
  signal: AbortSignal,
  onEvent: (event: ChatEvent) => void,
  replyLimit: number,
  replyTimeoutMs = replyTimeout,
  waitTimeoutMs = 0
): Promise<BotTurnState> {
  const response = await fetch(url, {
    method: 'POST',
    cache: 'no-store',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'application/x-ndjson',
      ...(url.startsWith('/api/v2/') ? feedbackHeaders() : {})
    },
    body: JSON.stringify(input),
    signal: AbortSignal.any([
      signal,
      AbortSignal.timeout(replyLimit * replyTimeoutMs + waitTimeoutMs + 15_000)
    ])
  })
  return readChatResponse(response, onEvent)
}

/** 解析首个发送或重新接入的 NDJSON 响应，共用严格的顺序与大小校验。
 * @param response 同源 Go Server 响应。
 * @param onEvent 消费通过校验的事件。
 * @returns 持久化终态或响应错误。
 */
async function readChatResponse(
  response: Response,
  onEvent: (event: ChatEvent) => void
): Promise<BotTurnState> {
  if (!response.ok) throw await chatError(response, '消息发送失败')
  if (!response.body || !response.headers.get('Content-Type')?.startsWith('application/x-ndjson'))
    throw new Error('无法读取这次回复。请重新打开会话查看回复。')
  const reader = response.body.getReader()
  const decoder = new TextDecoder('utf-8', { fatal: true })
  let buffer = ''
  let started = false
  let replyIds: Set<string> | undefined
  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) throw new Error('回复连接中断，请查看已保存的会话')
      buffer += decoder.decode(value, { stream: true })
      let end = buffer.indexOf('\n')
      while (end >= 0) {
        if (end > maxFrame) throw new Error('回复事件超出大小限制')
        const event = parseEvent(buffer.slice(0, end))
        buffer = buffer.slice(end + 1)
        if (started === (event.kind === ChatEventKind.Started)) throw new Error('回复事件顺序无效')
        started = true
        if (event.kind === ChatEventKind.Started && event.replies) {
          replyIds = new Set(event.replies.map((reply) => reply.id))
          if (replyIds.size < (event.dispatch ? 1 : 2) || replyIds.size !== event.replies.length)
            throw new Error('群聊回复地址重复或无效')
        }
        if (
          (event.kind === ChatEventKind.ReplyStarted ||
            event.kind === ChatEventKind.ReplyFinished ||
            ((event.kind === ChatEventKind.Delta || event.kind === ChatEventKind.Native) &&
              replyIds)) &&
          (!event.replyId || !replyIds?.has(event.replyId))
        )
          throw new Error('回复事件的成员地址无效')
        onEvent(event)
        if (event.kind === ChatEventKind.Finished) return event.state
        end = buffer.indexOf('\n')
      }
      if (buffer.length > maxFrame) throw new Error('回复事件超出大小限制')
    }
  } finally {
    await reader.cancel().catch(() => undefined)
    reader.releaseLock()
  }
}
