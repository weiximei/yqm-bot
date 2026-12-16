import { DailyNoteSchema, type DailyNote } from './proactive'
import type { McpSelection } from '@/services/mcp-center'
import {
  SelectionMode,
  TargetKind,
  type SkillSelection,
  type DispatchTarget
} from '@/services/skill-center'
/** 主 Bot 的本机 API，调用方持有 AbortSignal。下游任务由 Go 独立管理。
 * @example
 * import { readMainBot } from '@/services/main-bot'
 * const profile = await readMainBot(new AbortController().signal)
 */
import { ChatResourceOrigin } from './cli-skills'
import { feedbackHeaders } from './feedback-model'
import { Method, object, request } from './local-request'
import type { AiProvider } from '@/pages/bot/types'
import type { AIPreferences } from './workbench-settings'

/** 内置对话的公开身份和名称版本。 */
export interface MainBotProfile {
  /** 服务的稳定会话标识。 */ id: string
  /** 可编辑名称，初始为 Bot。 */ displayName: string
  /** 名称修订，保存时原样传回。 */ nameRevision: number
}

/** 主任务和下游步骤的服务端状态。 */
export enum MainBotPhase {
  /** 输入已保存。 */ Accepted = 'accepted',
  /** 正在规划。 */ Planning = 'planning',
  /** 即将暂停。 */ Pausing = 'pausing',
  /** 暂停派发。 */ Paused = 'paused',
  /** 等待工具停止。 */ Stopping = 'stopping',
  /** 已取消。 */ Cancelled = 'cancelled',
  /** 已受理。 */ Queued = 'queued',
  /** 正在规划或执行。 */ Running = 'running',
  /** 等待目标资源或人工输入。 */ Waiting = 'waiting',
  /** 执行已确认成功。 */ Succeeded = 'succeeded',
  /** 执行失败。 */ Failed = 'failed',
  /** 已停止或进程中断。 */ Interrupted = 'interrupted',
  /** 上次运行的最终结果尚未核实。 */ Unknown = 'unknown'
}

/** 目标工具提供的单次审批纪录。 */
export interface MainBotApproval {
  /** 目标问题 ID。 */ id: string
  /** 工具动作说明。 */ title: string
  /** 工具公开的资源范围。 */ scope?: string
  /** 原轮次接受该审批时为 true。 */ submitted: boolean
}

export { TargetKind } from './skill-center'
/** 主对话的一项目标发送。 */
export interface MainBotStep {
  /** 已锁定的平台技能版本，旧步骤省略。 */ skillSelection?: SkillSelection
  /** 本轮工具范围。 */ mcpSelection?: McpSelection
  /** 实际原对话所属领域。 */ kind: TargetKind
  /** 原 Bot 轮次 ID。 */ id: string
  /** 目标 Bot ID。 */ targetId: string
  /** 受理时名称。 */ targetName: string
  /** 原 Bot 确认的会话 ID。 */ conversationId: string
  /** 发送任务正文。 */ text: string
  /** 当前步骤状态。 */ phase: MainBotPhase
  /** 等待或失败说明。 */ note?: string
  /** 目标回复的有界摘要。 */ result?: string
  /** 目标轮次的审批记录。 */ approvals?: MainBotApproval[]
}

/** 主对话的一轮用户消息及真实任务状态。 */
export interface MainBotTurn {
  /** 只在任务最近一条可见消息上展示操作。 */ task?: TaskView
  /** 按独立消息身份更新反馈。 */ replies: PublicMessage[]
  /** 幂等请求 ID。 */ id: string
  /** 用户原文。 */ text: string
  /** 受理时间，Unix 毫秒。 */ at: number
  /** 整体状态。 */ phase: MainBotPhase
  /** 主对话回复。 */ reply?: string
  /** 当前任务步骤。 */ steps?: MainBotStep[]
}

/** 一次主对话发送及用户选定的模型覆盖项。 */
export interface MainBotInput {
  /** 引用每日消息时独立发起对话。 */ proactiveMessageId?: string
  /** 当前明确选择的技能版本，旧请求省略。 */ skillSelection?: SkillSelection
  /** 本轮工具范围。 */ mcpSelection?: McpSelection
  /** 指定的实际接收者，空值使用既有规划。 */ target?: DispatchTarget

  /** 指定要补充的任务。 */ taskId?: string
  /** 已准备的文件版本。 */ attachments?: FileRef[]
  /** 网络重试复用的稳定标识。 */ requestId: string
  /** 用户输入。 */ text: string
  /** 显式连接和模型选择，省略时使用工作台默认受限模型。 */
  modelSelection?: {
    /** 命名连接 ID，内置品牌传空字符串。 */ id: string
    /** 已配置的连接品牌。 */ provider: AiProvider
    /** 本轮模型和思考等级。 */ preferences: AIPreferences
  }
}

/** 内置主对话的固定路由根。 */
const resource = '/api/v1/main-bot'

/** 检查可选字符串字段。
 * @param value 服务响应字段。
 * @returns 省略或属于字符串时为 true。
 */
function optionalText(value: unknown): boolean {
  return value === undefined || typeof value === 'string'
}

/** 核对来自服务的有限状态。
 * @param value 待核对状态。
 * @returns 是否为当前 Web 认识的阶段。
 */
function isPhase(value: unknown): value is MainBotPhase {
  return Object.values(MainBotPhase).some((phase) => phase === value)
}

/** 检查可展示的审批记录。
 * @param value 待核对记录。
 * @returns 标识、说明和回执完整时为 true。
 */
function isApproval(value: unknown): value is MainBotApproval {
  const item = object(value)
  return (
    !!item &&
    typeof item.id === 'string' &&
    typeof item.title === 'string' &&
    optionalText(item.scope) &&
    typeof item.submitted === 'boolean'
  )
}

/** 只允许展示已锁定的平台引用，不把响应直接作为下一轮授权。
 * @param raw 步骤附带的版本选择。
 * @returns 版本及成员均合法时为真。
 */
function validStepSelection(raw: unknown): boolean {
  const v = object(raw)
  return (
    v?.mode === SelectionMode.Explicit &&
    Array.isArray(v.items) &&
    v.items.length > 0 &&
    v.items.every((entry) => {
      const ref = object(entry)
      return (
        (ref?.origin === ChatResourceOrigin.Platform ||
          ref?.origin === ChatResourceOrigin.Builtin) &&
        typeof ref.skillId === 'string' &&
        typeof ref.versionId === 'string' &&
        optionalText(ref.memberId)
      )
    })
  )
}
/** 检查任务步骤及其审批记录。
 * @param value 待核对步骤。
 * @returns 响应对应当前步骤契约时为 true。
 */
function isStep(value: unknown): value is MainBotStep {
  const item = object(value)
  return (
    !!item &&
    typeof item.id === 'string' &&
    Object.values(TargetKind).some((kind) => kind === item.kind) &&
    (item.skillSelection === undefined || validStepSelection(item.skillSelection)) &&
    typeof item.targetId === 'string' &&
    typeof item.targetName === 'string' &&
    typeof item.conversationId === 'string' &&
    typeof item.text === 'string' &&
    isPhase(item.phase) &&
    optionalText(item.note) &&
    optionalText(item.result) &&
    (item.approvals === undefined ||
      (Array.isArray(item.approvals) && item.approvals.every(isApproval)))
  )
}

/** 将响应转换为界面可读配置。
 * @param value 服务返回的 JSON。
 * @returns 已校验的配置。
 * @throws 缺少必要字段时报告格式错误。
 */
function profile(value: unknown): MainBotProfile {
  const item = object(value)
  if (
    !item ||
    typeof item.id !== 'string' ||
    typeof item.displayName !== 'string' ||
    typeof item.nameRevision !== 'number'
  )
    throw new Error('无法读取 Bot 配置')
  return { id: item.id, displayName: item.displayName, nameRevision: item.nameRevision }
}

/** 读取内置主对话配置。
 * @param signal 调用方取消信号。
 * @returns 当前名称及版本。
 * @throws 网络或服务失败时传播错误。
 */
export async function readMainBot(signal: AbortSignal): Promise<MainBotProfile> {
  return profile(await request(resource, Method.Get, signal))
}

/** 保存主对话的新名称。
 * @param displayName 用户编辑的名称。
 * @param nameRevision 打开编辑时的名称修订。
 * @param signal 调用方取消信号。
 * @returns 服务落库后的新名称。
 * @throws 校验、过期修订或请求失败时传播错误。
 */
export async function renameMainBot(
  displayName: string,
  nameRevision: number,
  signal: AbortSignal
): Promise<MainBotProfile> {
  return profile(
    await request(resource + '/name', Method.Put, signal, { displayName, nameRevision })
  )
}

/** 工作台任务的可操作命令。 */
export enum TaskAction {
  /** 在候选范围内选择接收对话。 */ SelectTarget = 'select_target',
  /** 到达检查点后暂停。 */ Pause = 'pause',
  /** 继续已暂停的任务。 */ Resume = 'resume',
  /** 停止该运行。 */ Stop = 'stop',
  /** 新建尝试。 */ Retry = 'retry'
}
/** 公开消息用途。 */
export enum MessageKind {
  /** 用户输入。 */ User = 'user',
  /** 首句回执。 */ Ack = 'ack',
  /** 阶段成果。 */ Finding = 'finding',
  /** 需要输入。 */ Question = 'question',
  /** 进度答复。 */ Answer = 'answer',
  /** 正式结论。 */ Final = 'final'
}
/** 发言语气。 */
export enum Tone {
  /** 自然。 */ Natural = 'natural',
  /** 专业。 */ Professional = 'professional',
  /** 活泼。 */ Lively = 'lively',
  /** 简洁。 */ Concise = 'concise'
}
/** 主动反馈偏好。 */
export enum Frequency {
  /** 关键进展。 */ Normal = 'normal',
  /** 必要反馈。 */ Focused = 'focused',
  /** 细分阶段。 */ Detailed = 'detailed'
}
/** 会话内的表达配置。 */
export interface Preferences {
  /** 修改时的乐观锁版本。 */ revision: number
  /** 回复风格。 */ tone: Tone
  /** 主动发言频率。 */ frequency: Frequency
  /** 是否允许使用表情。 */ emoji: boolean
}
/** 已核验的附件引用。 */
export interface FileRef {
  /** 会话内文件身份。 */ id: string
  /** 服务计算的摘要。 */ version: string
}
/** 选择执行位置时固定的会话引用。 */
export interface TargetChoice {
  /** 展示名称。 */ label: string
  /** 受当前任务限制的执行位置。 */ target: {
    /** Bot、群聊或 Agent。 */ kind: TargetKind
    /** 原领域所有者。 */ ownerId: string
    /** 已有会话身份。 */ conversationId?: string
    /** 用户明确选择沿用工作区与连接新建。 */ newConversation?: boolean
  }
}
/** 等待原因决定是否需要用户处理，未知原因交由任务卡显示通用状态。 */
export enum WaitReason {
  /** 正在排队等资源。 */ Capacity = 'capacity',
  /** 等待资料。 */ Material = 'material',
  /** 选择目标。 */ Target = 'target',
  /** 待用户回答。 */ Input = 'input',
  /** 需要确认权限。 */ Permission = 'permission',
  /** 暂无可靠回执。 */ Receipt = 'receipt'
}
/** 活动任务及其当前修订。 */
export interface TaskView {
  /** 附着原轮次时只提供停止控制。 */ adopted: boolean
  /** 待选择的候选对话。 */ choices?: TargetChoice[]
  /** 一次性选择身份。 */ targetQuestion?: string
  /** 用户目标身份。 */ taskId: string
  /** 本次执行身份。 */ runId: string
  /** 控制命令必须匹配的版本。 */ taskVersion: number
  /** 用户原始要求摘要。 */ title: string
  /** 当前阶段。 */ phase: MainBotPhase
  /** 是否需要用户操作。 */ needsInput: boolean
  /** 每个目标的真实交付。 */ steps?: MainBotStep[]
  /** 受理毫秒时间。 */ at: number
}
/** 具有持久顺序的会话消息。 */
export interface PublicMessage {
  /** 无任务的主动气泡及公开依据。 */ proactive?: DailyNote
  /** 触发本次反馈的真实用户消息。 */ replyTo?: string
  /** 发言当时的名称快照。 */ speaker: string
  /** 用于去重的稳定身份。 */ messageId: string
  /** 会话内十进制正序号。 */ sequence: string
  /** 所属任务，查询可为空。 */ taskId?: string
  /** 展示用途。 */ kind: MessageKind
  /** 公开正文。 */ text: string
  /** 毫秒时间。 */ at: number
}
/** 受理、快照和增量合并共用的数据。 */
export interface ConversationData {
  /** 按序消息。 */ messages: PublicMessage[]
  /** 当前任务投影。 */ tasks: TaskView[]
}
/** 单次读取的一致快照。 */
export interface MainBotPage extends ConversationData {
  /** 续接事件游标。 */ cursor: string
  /** 向前翻页位置。 */ before: string
  /** 当前偏好。 */ preferences: Preferences
}
/** 受理与可恢复订阅的入口。 */
const conversation = '/api/v2/conversations/main-bot'
/** 从未知值中选择显式协议值。
 * @param choices 允许的枚举成员。
 * @param value 外部响应值。
 * @returns 成功匹配的成员。
 * @throws 不能识别的值。
 */
function member<T extends string>(choices: T[], value: unknown): T {
  const match = choices.find((item) => item === value)
  if (!match) throw new Error('无法识别会话状态')
  return match
}
/** 核验一个目标及可选的新建要求。
 * @param raw 服务端返回的单项。
 * @returns 仅含公开字段的接收者。
 * @throws 目标类型、会话或新建要求不匹配。
 */
function targetChoice(raw: unknown): TargetChoice {
  const choice = object(raw)
  const target = object(choice?.target)
  if (
    typeof choice?.label !== 'string' ||
    typeof target?.ownerId !== 'string' ||
    !optionalText(target.conversationId) ||
    (target.newConversation !== undefined && typeof target.newConversation !== 'boolean') ||
    (target.newConversation && target.conversationId)
  )
    throw new Error('无法识别接收对话')
  return {
    label: choice.label,
    target: {
      kind: member(Object.values(TargetKind), target.kind),
      ownerId: target.ownerId,
      conversationId: typeof target.conversationId === 'string' ? target.conversationId : undefined,
      newConversation: target.newConversation === true || undefined
    }
  }
}
/** 本机可由主 Bot 管理的轮次，保留稳定请求标识供失败后重放。 */
export interface Adoption extends TargetChoice {
  /** 已有活动轮次。 */ turnId: string
  /** 本次选择的请求身份。 */ requestId: string
}
/** 获取可接管的对话，不加载正文或附件。
 * @param signal 弹窗生命周期。
 * @returns 本机可见的轮次和受控目标。
 * @throws 网络或字段校验失败。
 */
export async function readAdoptions(signal: AbortSignal): Promise<Adoption[]> {
  const choices = await request(conversation + '/adoptions', Method.Get, signal)
  if (!Array.isArray(choices)) throw new Error('无法读取活动对话')
  return choices.map((raw) => {
    const item = object(raw)
    if (typeof item?.turnId !== 'string') throw new Error('对话身份无效')
    return { ...targetChoice(item), turnId: item.turnId, requestId: crypto.randomUUID() }
  })
}
/** 接管原执行，服务端重新核对活动状态和归属。
 * @param choice 本次选定的原轮次。
 * @param signal 弹窗生命周期。
 * @returns 可与事件去重合并的接管记录。
 * @throws 任务已结束、重复管理或请求失败。
 */
export async function adoptTurn(choice: Adoption, signal: AbortSignal): Promise<ConversationData> {
  const { turnId, requestId, target } = choice
  const res = object(
    await request(conversation + '/adoptions', Method.Post, signal, { turnId, requestId, target })
  )
  if (!res || !Array.isArray(res.messages)) throw new Error('接管结果尚未确认')
  return { messages: res.messages.map(message), tasks: [taskView(res.task)] }
}
/** 解析公共任务投影。
 * @param value 外部 JSON。
 * @returns 通过校验的任务。
 * @throws 缺少身份、版本或阶段。
 */
function taskView(value: unknown): TaskView {
  const item = object(value)
  if (
    !item ||
    typeof item.taskId !== 'string' ||
    typeof item.runId !== 'string' ||
    typeof item.title !== 'string' ||
    typeof item.taskVersion !== 'number' ||
    typeof item.at !== 'number' ||
    !isPhase(item.phase)
  )
    throw new Error('任务信息不完整')
  if (item.adopted !== undefined && typeof item.adopted !== 'boolean')
    throw new Error('管理状态无效')
  const choices = Array.isArray(item.choices) ? item.choices.map(targetChoice) : undefined
  const steps = item.steps
  if (steps !== undefined && (!Array.isArray(steps) || !steps.every(isStep)))
    throw new Error('无法读取任务步骤')
  return {
    adopted: item.adopted === true,
    taskId: item.taskId,
    runId: item.runId,
    taskVersion: item.taskVersion,
    title: item.title,
    at: item.at,
    phase: item.phase,
    steps,
    choices,
    targetQuestion: typeof item.targetQuestion === 'string' ? item.targetQuestion : undefined,
    needsInput: item.phase === MainBotPhase.Waiting && item.reason !== WaitReason.Capacity
  }
}
/** 解析已存消息。
 * @param value 原始记录。
 * @returns 已校验内容。
 * @throws 标识、正文或序号错误。
 */
function message(value: unknown): PublicMessage {
  const item = object(value)
  if (
    !item ||
    typeof item.speaker !== 'string' ||
    typeof item.messageId !== 'string' ||
    typeof item.sequence !== 'string' ||
    !/^\d+$/.test(item.sequence) ||
    typeof item.text !== 'string' ||
    typeof item.at !== 'number' ||
    !optionalText(item.replyTo) ||
    !optionalText(item.taskId)
  )
    throw new Error('无法读取 Bot 消息')
  return {
    messageId: item.messageId,
    proactive: DailyNoteSchema.optional().parse(item.proactive),
    replyTo: typeof item.replyTo === 'string' ? item.replyTo : undefined,
    speaker: item.speaker,
    sequence: item.sequence,
    kind: member(Object.values(MessageKind), item.kind),
    taskId: typeof item.taskId === 'string' ? item.taskId : undefined,
    text: item.text,
    at: item.at
  }
}
/** 解码发言偏好。
 * @param value 服务响应。
 * @returns 可使用的偏好修订。
 * @throws 未知枚举或无效版本。
 */
function preferences(value: unknown): Preferences {
  const p = object(value)
  if (!p || typeof p.revision !== 'number' || typeof p.emoji !== 'boolean')
    throw new Error('偏好设置无效')
  return {
    revision: p.revision,
    emoji: p.emoji,
    tone: member(Object.values(Tone), p.tone),
    frequency: member(Object.values(Frequency), p.frequency)
  }
}
/** 读取一致快照或旧消息。
 * @param signal 页面生命周期。
 * @param before 向前游标。
 * @returns 通过校验的一页记录。
 * @throws 网络和响应契约错误。
 */
export async function readMainBotHistory(signal: AbortSignal, before = '0'): Promise<MainBotPage> {
  const page = object(
    await request(
      conversation +
        (before === '0' ? '/snapshot' : '/messages?before=' + encodeURIComponent(before)),
      Method.Get,
      signal
    )
  )
  if (
    !page ||
    !Array.isArray(page.messages) ||
    !Array.isArray(page.tasks) ||
    typeof page.before !== 'string' ||
    typeof page.cursor !== 'string' ||
    !/^\d+$/.test(page.cursor)
  )
    throw new Error('无法读取会话快照')
  return {
    messages: page.messages.map(message),
    tasks: page.tasks.map(taskView),
    cursor: page.cursor,
    before: page.before,
    preferences: preferences(page.preferences)
  }
}
/** 受理消息并返回本次用户输入与即时回复。
 * @param input 已确认的草稿。
 * @param signal 窗口取消信号。
 * @returns 服务确认的输入和回复。
 * @throws 网络或受理失败，允许使用原请求 ID 重试。
 */
export async function sendMainBot(
  input: MainBotInput,
  signal: AbortSignal
): Promise<ConversationData> {
  const res = object(
    await request(conversation + '/messages', Method.Post, signal, input, 8000, feedbackHeaders())
  )
  if (!res || !Array.isArray(res.messages)) throw new Error('未确认受理')
  return { messages: res.messages.map(message), tasks: res.task ? [taskView(res.task)] : [] }
}
/** 只操作选择时的这一运行和修订。
 * @param task 目标快照。
 * @param action 受控动作。
 * @param signal 当前生命周期。
 * @param choice 选择目标时携带的已核验候选。
 * @returns 新状态，过期需重读。
 * @throws 请求失败或状态过期。
 */
export async function controlTask(
  task: TaskView,
  action: TaskAction,
  signal: AbortSignal,
  choice?: TargetChoice
): Promise<TaskView> {
  const raw = object(
    await request(
      '/api/v2/tasks/' + encodeURIComponent(task.taskId) + '/actions',
      Method.Post,
      signal,
      {
        requestId: crypto.randomUUID(),
        runId: task.runId,
        expectedTaskVersion: task.taskVersion,
        questionId: choice ? task.targetQuestion : undefined,
        target: choice?.target,
        action
      }
    )
  )
  return taskView(raw?.task)
}
/** 保存当前会话表达风格。
 * @param value 编辑版本。
 * @param signal 组件取消信号。
 * @returns 持久化后版本。
 * @throws 请求失败或版本冲突。
 */
export async function savePreferences(
  value: Preferences,
  signal: AbortSignal
): Promise<Preferences> {
  return preferences(
    await request(conversation + '/preferences', Method.Put, signal, {
      ...value,
      requestId: crypto.randomUUID()
    })
  )
}
/** 上传用户主动选择的文本或图片。
 * @param file 文件选择结果。
 * @param signal 取消信号。
 * @returns 已准备的不可变引用。
 * @throws 大小、格式或上传失败。
 */
export async function uploadDocument(file: File, signal: AbortSignal): Promise<FileRef> {
  if (file.size > 2 * 1024 * 1024) throw new Error('附件不能超过 2 MiB')
  const body = new FormData()
  body.append('requestId', crypto.randomUUID())
  body.append('file', file)
  const response = await fetch(conversation + '/attachments', {
    method: Method.Post,
    body,
    signal: AbortSignal.any([signal, AbortSignal.timeout(10000)])
  })
  const result = object(await response.json())
  const ref = object(result?.file)
  if (!response.ok || !ref || typeof ref.id !== 'string' || typeof ref.version !== 'string')
    throw new Error(typeof result?.message === 'string' ? result.message : '附件准备失败')
  return { id: ref.id, version: ref.version }
}
/** 公开事件的稳定类型。 */
enum EventKind {
  /** 持久消息。 */ Message = 'message.created',
  /** 任务变更。 */ Task = 'task.updated',
  /** 偏好修订。 */ Preferences = 'preferences.updated',
  /** 命令回执随任务更新。 */ Action = 'action.updated',
  /** 等待问题。 */ Open = 'question.opened',
  /** 问题结束。 */ Close = 'question.closed',
  /** 游标失效。 */ Reset = 'snapshot.required'
}
/** 消费主对话增量。断流和缺口交由页面重新取快照。
 * @param cursor 已应用的连续游标。
 * @param signal 当前订阅生命周期。
 * @param apply 交付已核验的消息与任务。
 * @param configure 更新偏好状态。
 * @param scope 经服务确认的会话标识，默认主对话。
 * @returns 直到服务器关闭流或主动取消。
 * @throws 传输中断、缺帧或非法响应。
 */
export async function subscribeMainBot(
  cursor: string,
  signal: AbortSignal,
  apply: (data: ConversationData) => void,
  configure: (p: Preferences) => void,
  scope = 'main-bot'
): Promise<void> {
  const response = await fetch(
    '/api/v2/conversations/' +
      encodeURIComponent(scope) +
      '/events?after=' +
      encodeURIComponent(cursor),
    {
      signal,
      cache: 'no-store'
    }
  )
  if (!response.ok || !response.body) throw new Error('无法订阅 Bot 进度')
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader()
  let pending = ''
  let after = BigInt(cursor)
  try {
    while (!signal.aborted) {
      const frame = await reader.read()
      if (frame.done) return
      pending += frame.value
      const lines = pending.split('\n')
      pending = lines.pop() ?? ''
      if (pending.length > 4 * 1024 * 1024) throw new Error('任务消息过长')
      for (const line of lines) {
        if (!line.trim()) continue
        const e = object(JSON.parse(line))
        if (!e || e.conversationId !== scope || typeof e.cursor !== 'string')
          throw new Error('会话事件格式无效')
        const kind = member(Object.values(EventKind), e.kind)
        if (kind === EventKind.Reset) return
        const seq = BigInt(e.cursor)
        if (seq <= after) continue
        if (seq !== after + 1n) return
        if (kind === EventKind.Message) {
          if (object(e.data)?.conversationId !== scope) throw new Error('消息会话不匹配')
          apply({ messages: [message(e.data)], tasks: [] })
        }
        if (kind === EventKind.Task) apply({ messages: [], tasks: [taskView(e.data)] })
        if (kind === EventKind.Preferences) configure(preferences(e.data))
        after = seq
      }
    }
  } finally {
    await reader.cancel().catch(() => undefined)
    reader.releaseLock()
  }
}
