/** 原生对话的受控事件、卡片快照和同源动作。
 * @example
 * const submit = (input) => sendNativeInput({ channel: NativeChannel.Agent, owner: session, reply: turn }, input, signal)
 */
import { Method, object, request } from './local-request'
import { retryCLIInspection } from './cli-inspection'
import type { AiProvider } from '@/pages/bot/types'
import { ExecutionState, isExecutionRecord, type ExecutionRecord } from './execution-records'
import { decodeNativeForm, type NativeForm, type NativeFormAnswer } from './native-form'

/** 原生控制所属的工作台。 */
export enum NativeChannel {
  /** Bot 单聊或群聊中的一条回复。 */ Bot = 'bot',
  /** 独立 Agent 会话的一条轮次。 */ Agent = 'agent'
}

/** Go 返回的原生控制事件。 */
export enum NativeEventKind {
  /** 当前工具已准备好接收追加。 */ Ready = 'ready',
  /** 收到正在等待的原生问题。 */ Question = 'question',
  /** 问答已经提交或跳过。 */ QuestionClosed = 'questionClosed',
  /** 工具确认追加。 */ Steered = 'steered',
  /** 工具的公开失败说明。 */ Issue = 'issue',
  /** 工具或授权的公开进度。 */ Execution = 'execution',
  /** ACP 已连接并开始提交任务。 */ PromptStarted = 'promptStarted',
  /** CLI 更新当前会话可用的命令。 */ Commands = 'commands',
  /** CLI 更新当前轮次的公开计划。 */ Plan = 'plan',
  /** CLI 主动发布面向用户的即时提示。 */ Notice = 'notice'
}

/** CLI 公布的提示等级。 */
export enum NativeNoticeLevel {
  /** 常规说明。 */ Info = 'info',
  /** 需要留意的提醒。 */ Warning = 'warning',
  /** CLI 公开的错误。 */ Error = 'error'
}

/** 当前轮次的一条公开通知。 */
export interface NativeSessionNotice {
  /** CLI 声明的通知等级。 */ level: NativeNoticeLevel
  /** 短标题。 */ title: string
  /** 可选补充解释。 */ description?: string
}

/** CLI 声明的命令，用于在输入框内准备命令正文。 */
export interface NativeCommand {
  /** 斜杠命令省略 `/`，Codex 原生 Skill 保留 `$`。 */ name: string
  /** CLI 提供的可选用途说明。 */ description?: string
  /** 可选参数的输入提示。 */ hint?: string
}

/** 输入框补全命令时检查的已启用 CLI 连接。 */
export interface NativeCommandConnection {
  /** 连接品牌。 */ provider: AiProvider
  /** 命名连接 UUID，固定品牌时为空。 */ connectionId?: string
  /** 显式选中的模型，空值沿用默认。 */ model?: string
}

/** 在临时 ACP 会话读取启动时公布的命令，探测额度暂时占满时自动短时重试。
 * @param connection 界面当前选择的 CLI。
 * @param signal 输入区卸载或切换连接时取消请求。
 * @returns 已核验的临时目录结果，可以为空。
 * @throws 本机服务无法探测连接、取消或响应格式无效。
 * @example const commands = await readCLICommands({ provider: AiProvider.Claude }, signal)
 */
export async function readCLICommands(
  connection: NativeCommandConnection,
  signal: AbortSignal
): Promise<NativeCommand[]> {
  const result = await retryCLIInspection(
    () =>
      request(
        '/api/v1/settings/ai/commands?provider=' + encodeURIComponent(connection.provider),
        Method.Post,
        signal,
        { connectionId: connection.connectionId ?? '', model: connection.model ?? '' },
        15_000
      ),
    signal
  )
  if (!Array.isArray(result) || !result.every(isNativeCommand))
    throw new Error('CLI 命令目录格式无效')
  return result
}

/** CLI 公开的一条实时计划，不含工具私有推理。 */
export interface NativePlanEntry {
  /** 步骤的公开文字。 */ text: string
  /** 工具确认的计划进度。 */ state:
    | ExecutionState.Pending
    | ExecutionState.Running
    | ExecutionState.Completed
}

/** 原生追加的实际时机。 */
export enum NativeSteering {
  /** 追加到正在运行的轮次。 */ Now = 'now',
  /** 排队到同一个原生会话下一轮。 */ Next = 'next'
}

/** 可显示的单项选项。 */
interface NativeOption {
  /** 选项的显示文字。 */ label: string
  /** 可选说明。 */ description?: string
  /** 原生授权类型，普通问答省略。 */ permission?: NativePermissionChoice
}

/** CLI 提供的授权选项，持久范围由工具说明。 */
export enum NativePermissionChoice {
  /** 只允许本次。 */ AllowOnce = 'allow_once',
  /** 由 CLI 记住允许决定。 */ AllowAlways = 'allow_always',
  /** 只拒绝本次。 */ RejectOnce = 'reject_once',
  /** 由 CLI 记住拒绝决定。 */ RejectAlways = 'reject_always'
}

/** 区分普通问答和需要明确允许或拒绝的工具请求。 */
export enum NativeQuestionPurpose {
  /** 绑定到当前工具请求。 */ Permission = 'permission',
  /** 当前 CLI 请求打开外部授权网页。 */ URL = 'url'
}

/** 用户对当前授权网页的单次决定，沿用 ACP 的固定值。 */
export enum NativeURLDecision {
  /** 同意打开网页。 */ Accept = 'accept',
  /** 明确拒绝。 */ Decline = 'decline',
  /** 关闭请求，结束本次询问。 */ Cancel = 'cancel'
}

/** 经过浏览器 URL 解析的外部授权目标。 */
export interface NativeURLTarget {
  /** CLI 给出的完整网址，供用户核对。 */ address: string
  /** 浏览器将导航到的规范化地址。 */ href: string
  /** 实际目标域名或 IP，包含非默认端口。 */ host: string
  /** 国际化域名存在相似字符风险时提醒用户核对。 */ ambiguousHost: boolean
}

/** 判断当前问题是否属于用户授权，用于工作台运行状态和待处理提示。
 * @param purpose 当前问题的用途，普通问答省略此值。
 * @returns 工具权限或外部网页授权时为真。
 * @example isNativeAuthorization(NativeQuestionPurpose.URL) // true
 */
export function isNativeAuthorization(purpose?: NativeQuestionPurpose): boolean {
  return purpose === NativeQuestionPurpose.Permission || purpose === NativeQuestionPurpose.URL
}

/** 工具正在等待的一次原生问题。 */
export interface NativeQuestion {
  /** 授权请求的用途，普通问答时省略。 */ purpose?: NativeQuestionPurpose
  /** 工具声明的工作路径等公开摘要，可能为空。 */ detail?: string
  /** Go 颁发的临时问题身份。 */ id: string
  /** 可选标题。 */ title?: string
  /** 主要问题文本。 */ prompt: string
  /** 固定顺序的候选项。 */ options: NativeOption[]
  /** 能否选择多个选项。 */ multiple: boolean
  /** 能否输入其他答案。 */ other: boolean
  /** 是否遮蔽文本输入。 */ sensitive: boolean
  /** 普通 CLI 表单，与权限问题互斥。 */ form?: NativeForm
  /** 当前 URL 问题的目标，其他问题无此字段。 */ url?: NativeURLTarget
}

/** 单条原生事件的类型化投影。 */
export type NativeEvent =
  | { /** 工具能力。 */ kind: NativeEventKind.Ready; /** 追加时机。 */ steering: NativeSteering }
  | { /** 打开问答。 */ kind: NativeEventKind.Question; /** 当前问题。 */ question: NativeQuestion }
  | { /** 关闭问答。 */ kind: NativeEventKind.QuestionClosed }
  | { /** 会话和模型已就绪。 */ kind: NativeEventKind.PromptStarted }
  | {
      /** 命令快照。 */ kind: NativeEventKind.Commands
      /** 此会话命令，可为空。 */ commands: NativeCommand[]
    }
  | {
      /** 计划快照。 */ kind: NativeEventKind.Plan
      /** 当前计划，可为空。 */ plan: NativePlanEntry[]
    }
  | {
      /** CLI 即时提示。 */ kind: NativeEventKind.Notice
      /** 公开文本。 */ notice: NativeSessionNotice
    }
  | {
      /** 已归档的进度。 */ kind: NativeEventKind.Execution
      /** 当次操作或授权。 */ execution: ExecutionRecord
    }
  | {
      /** 追加确认或出错。 */ kind: NativeEventKind.Steered | NativeEventKind.Issue
      /** 已确认文本或固定错误提示。 */ text: string
    }

/** 卡片通过事件有序维护的状态。 */
export interface NativeCardState {
  /** 可用时表示追加处理时机。 */ steering?: NativeSteering
  /** 当前正在等待的问题。 */ question?: NativeQuestion
  /** 已确认的最近追加内容。 */ instructions?: string[]
  /** 此回复实际产生的有界执行记录。 */ executionRecords?: ExecutionRecord[]
  /** 此回复中 CLI 最新公布的计划，结算后释放。 */ plan?: NativePlanEntry[]
  /** 当前回复最近公布的即时提示，结算后释放。 */ notices?: NativeSessionNotice[]
}

/** 浏览器当前支持的原生动作。 */
export enum NativeInputKind {
  /** 交付本次问答。 */ Answer = 'answer',
  /** 追加到当前工具。 */ Steer = 'steer'
}

/** 用户明确提交的单项动作。 */
export type NativeInput =
  | { /** 追加。 */ kind: NativeInputKind.Steer; /** 用户正文。 */ text: string }
  | {
      /** 问答控制。 */ kind: NativeInputKind.Answer
      /** 原问题身份。 */ questionId: string
      /** 选择或跳过。 */ answer: {
        /** 选项在定序列表中的下标。 */ selected?: number[]
        /** 用户可选自由文本。 */ text?: string
        /** 明确跳过。 */ cancel?: boolean
        /** 普通表单的结构化字段值。 */ form?: NativeFormAnswer
        /** 当前外部授权的明确决定。 */ urlDecision?: NativeURLDecision
      }
    }

/** 同一原生动作必须关联所属工作台和回复身份。 */
export interface NativeTarget {
  /** 工作台类别。 */ channel: NativeChannel
  /** Bot 或独立 Agent 会话的 ID。 */ owner: string
  /** 当前回复或轮次 ID。 */ reply: string
}

/** 校验 Go 返回的原生控制帧。
 * @param raw 未经验证的事件对象。
 * @returns 按已知枚举解析的事件。
 * @throws 事件结构不合法时抛错。
 */
export function parseNativeEvent(raw: unknown): NativeEvent {
  const value = object(raw)
  if (
    value?.kind === NativeEventKind.Ready &&
    (value.steering === NativeSteering.Now || value.steering === NativeSteering.Next)
  )
    return { kind: value.kind, steering: value.steering }
  if (
    value?.kind === NativeEventKind.QuestionClosed ||
    value?.kind === NativeEventKind.PromptStarted
  )
    return { kind: value.kind }
  if (value?.kind === NativeEventKind.Execution && isExecutionRecord(value.execution))
    return { kind: value.kind, execution: value.execution }
  if (value?.kind === NativeEventKind.Commands) {
    const commands = value.commands ?? []
    if (Array.isArray(commands) && commands.every(isNativeCommand))
      return { kind: value.kind, commands }
  }
  if (value?.kind === NativeEventKind.Plan) {
    const plan = value.plan ?? []
    if (Array.isArray(plan) && plan.length <= 32 && plan.every(isNativePlanEntry))
      return { kind: value.kind, plan }
  }
  if (value?.kind === NativeEventKind.Notice && isNativeSessionNotice(value.notice))
    return { kind: value.kind, notice: value.notice }
  if (
    (value?.kind === NativeEventKind.Steered || value?.kind === NativeEventKind.Issue) &&
    typeof value.text === 'string'
  )
    return { kind: value.kind, text: value.text }
  if (value?.kind === NativeEventKind.Question) {
    const question = object(value.question)
    if (
      typeof question?.prompt === 'string' &&
      typeof question.id === 'string' &&
      typeof question.multiple === 'boolean' &&
      typeof question.other === 'boolean' &&
      typeof question.sensitive === 'boolean' &&
      (question.purpose === undefined ||
        question.purpose === NativeQuestionPurpose.Permission ||
        question.purpose === NativeQuestionPurpose.URL) &&
      (question.detail === undefined || typeof question.detail === 'string')
    ) {
      const options = Array.isArray(question.options)
        ? question.options.map((raw) => {
            const option = object(raw)
            if (typeof option?.label !== 'string') throw new Error('原生问答选项无效')
            return {
              label: option.label,
              description: typeof option.description === 'string' ? option.description : undefined,
              permission: Object.values(NativePermissionChoice).find(
                (kind) => kind === option.permission
              )
            }
          })
        : []
      if (
        question.purpose === NativeQuestionPurpose.Permission &&
        ((options.length !== 2 && !options.every(({ permission }) => !!permission)) ||
          options.length === 0 ||
          options.length > 12 ||
          question.multiple ||
          question.other ||
          question.sensitive ||
          question.form !== undefined)
      )
        throw new Error('工具授权选项无效')
      const isURL = question.purpose === NativeQuestionPurpose.URL
      const url = isURL ? decodeNativeURL(question.url) : undefined
      if (
        isURL
          ? !url ||
            options.length > 0 ||
            question.multiple ||
            question.other ||
            question.sensitive ||
            question.form !== undefined
          : question.url !== undefined
      )
        throw new Error('网页授权请求无效')
      return {
        kind: value.kind,
        question: {
          id: question.id,
          purpose: question.purpose,
          detail: question.detail,
          prompt: question.prompt,
          title: typeof question.title === 'string' ? question.title : undefined,
          multiple: question.multiple,
          other: question.other,
          sensitive: question.sensitive,
          form: question.form === undefined ? undefined : decodeNativeForm(question.form),
          url,
          options
        }
      }
    }
  }
  throw new Error('收到无效的原生交互事件')
}

/** 用浏览器实际导航规则复核外部地址，提取供用户确认的主机名。
 * @param raw Go 公布的完整原文链接。
 * @returns 安全协议和可识别目的地的投影，校验失败返回 undefined。
 */
function decodeNativeURL(raw: unknown): NativeURLTarget | undefined {
  if (typeof raw !== 'string' || raw.length > 4096 || /[\\\p{White_Space}\p{Cc}\p{Cf}]/u.test(raw))
    return undefined
  const target = URL.parse(raw)
  if (!target || !target.host || target.username || target.password) return undefined
  const loopback = /^(localhost|\[::1\]|127(?:\.\d{1,3}){3})$/.test(target.hostname)
  if (target.protocol !== 'https:' && !(target.protocol === 'http:' && loopback)) return undefined
  return {
    address: raw,
    href: target.href,
    host: target.host,
    ambiguousHost: target.hostname.split('.').some((part) => part.startsWith('xn--'))
  }
}

/** 读取 CLI 调用标识的开头，在空白或不可见的控制字符处停止。
 * @param value 去掉触发符的输入正文，或 CLI 已公布的名称。
 * @returns 保留大小写、命名空间和 Unicode 字符的原文前缀，空串表示没有名称。
 * @example cliInvocationNamePrefix('项目/发布+ 生产环境') // '项目/发布+'
 */
export function cliInvocationNamePrefix(value: string): string {
  return /^[^\p{White_Space}\p{Cc}\p{Cf}]*/u.exec(value)?.[0] ?? ''
}

/** 核对 CLI 名称能否作为单个调用标识使用。
 * @param name CLI 或本机目录公布的名称。
 * @returns 非空且可原样插入输入框时为真。
 * @example isCLIInvocationName('项目/发布+') // true
 */
export function isCLIInvocationName(name: string): boolean {
  return name !== '' && cliInvocationNamePrefix(name) === name
}

/** 判断名称是否为可原样提交的 Codex `$` Skill 引用。
 * @param name CLI 公布的完整调用名称。
 * @returns 名称带 `$` 且是一个无空白和控制字符的文本单元时为真。
 * @example isCodexSkillCommand('$plugin:review') // true
 */
export function isCodexSkillCommand(name: string): boolean {
  return name.startsWith('$') && isCLIInvocationName(name.slice(1))
}

/** 核对工具公布的命令名和有界说明，非法项由流解码拒绝。
 * @param raw 接口返回的未知命令。
 * @returns 该对象可用作命令输入时为真。
 */
function isNativeCommand(raw: unknown): raw is NativeCommand {
  const value = object(raw)
  return (
    typeof value?.name === 'string' &&
    isCLIInvocationName(value.name) &&
    (value.description === undefined ||
      (typeof value.description === 'string' && value.description.length <= 480)) &&
    (value.hint === undefined || (typeof value.hint === 'string' && value.hint.length <= 240))
  )
}

/** 核对计划文字与公开进度枚举。
 * @param raw 接口传入的计划记录。
 * @returns 该项可渲染时为真。
 */
function isNativePlanEntry(raw: unknown): raw is NativePlanEntry {
  const value = object(raw)
  return (
    typeof value?.text === 'string' &&
    value.text.length > 0 &&
    value.text.length <= 640 &&
    (value.state === ExecutionState.Pending ||
      value.state === ExecutionState.Running ||
      value.state === ExecutionState.Completed)
  )
}

/** 校验 CLI 即时提示的等级和有界公开文字。
 * @param raw Go 发送的未知提示。
 * @returns 该项可直接渲染时为真。
 */
function isNativeSessionNotice(raw: unknown): raw is NativeSessionNotice {
  const value = object(raw)
  return (
    !!value &&
    Object.values(NativeNoticeLevel).some((level) => level === value.level) &&
    typeof value.title === 'string' &&
    !!value.title &&
    value.title.length <= 320 &&
    (value.description === undefined ||
      (typeof value.description === 'string' && value.description.length <= 1280))
  )
}

/** 根据顺序增量更新同一回复卡片，保留有限的已确认追加。
 * @param previous 当前卡片的快照。
 * @param event Go 接收的已验证事件。
 * @returns 可直接渲染的新快照。
 */
export function applyNativeEvent(
  previous: NativeCardState | undefined,
  event: NativeEvent
): NativeCardState {
  switch (event.kind) {
    case NativeEventKind.Ready:
      return { ...previous, steering: event.steering }
    case NativeEventKind.Question:
      return { ...previous, question: event.question }
    case NativeEventKind.QuestionClosed:
      return { ...previous, question: undefined }
    case NativeEventKind.Plan:
      return { ...previous, plan: event.plan }
    case NativeEventKind.Notice:
      return { ...previous, notices: [...(previous?.notices ?? []).slice(-7), event.notice] }
    case NativeEventKind.Execution: {
      const records = previous?.executionRecords ?? []
      const exists = records.some((record) => record.id === event.execution.id)
      return {
        ...previous,
        question: previous?.question?.id === event.execution.id ? undefined : previous?.question,
        executionRecords: exists
          ? records.map((record) => (record.id === event.execution.id ? event.execution : record))
          : [...records, event.execution].slice(0, 64)
      }
    }
    case NativeEventKind.Steered:
      return {
        ...previous,
        instructions: [...(previous?.instructions ?? []).slice(-9), event.text]
      }
    default:
      return previous ?? {}
  }
}

/** 提交当前原生会话的用户操作，需要 Go 确认归属与输入。
 * @param target 已受理的工作台和回复。
 * @param input 用户选择或追加。
 * @param signal 该卡片的请求取消信号。
 * @returns 服务器已受理控制时完成。
 * @throws 请求失败、原生动作未确认或轮次归属错误。
 */
export async function sendNativeInput(
  target: NativeTarget,
  input: NativeInput,
  signal: AbortSignal
): Promise<void> {
  const owner = encodeURIComponent(target.owner)
  const reply = encodeURIComponent(target.reply)
  const prefix =
    target.channel === NativeChannel.Bot
      ? '/api/v1/bots/' + owner + '/chat/replies/'
      : '/api/v1/agent/sessions/' + owner + '/turns/'
  await request(prefix + reply + '/native', Method.Post, signal, input, 12_000)
}
