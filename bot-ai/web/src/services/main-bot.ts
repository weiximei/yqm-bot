/** 主 Bot 的本机 API，调用方持有 AbortSignal。下游任务由 Go 独立管理。
 * @example
 * import { readMainBot } from '@/services/main-bot'
 * const profile = await readMainBot(new AbortController().signal)
 */
import { Method, object, request } from './local-request'
import type { AiProvider } from '@/pages/bot/types'
import type { AIPreferences } from './workbench-settings'

/** 内置对话的公开身份和名称版本。 */
export interface MainBotProfile {
  /** 服务的稳定会话标识。 */ id: string
  /** 可编辑名称，初始为 YQM Bot。 */ displayName: string
  /** 名称修订，保存时原样传回。 */ nameRevision: number
}

/** 主任务和下游步骤的服务端状态。 */
export enum MainBotPhase {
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

/** 主对话的一项目标发送。 */
export interface MainBotStep {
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
  /** 幂等请求 ID。 */ id: string
  /** 用户原文。 */ text: string
  /** 受理时间，Unix 毫秒。 */ at: number
  /** 整体状态。 */ phase: MainBotPhase
  /** 主对话回复。 */ reply?: string
  /** 当前任务步骤。 */ steps?: MainBotStep[]
}

/** 一页主对话消息，按服务端倒序返回。 */
export interface MainBotPage {
  /** 最近一组消息。 */ turns: MainBotTurn[]
  /** 更早消息游标，0 表示已读完。 */ before: number
}

/** 一次主对话发送及用户选定的模型覆盖项。 */
export interface MainBotInput {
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
function isPhase(value: unknown): boolean {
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

/** 检查任务步骤及其审批记录。
 * @param value 待核对步骤。
 * @returns 响应对应当前步骤契约时为 true。
 */
function isStep(value: unknown): value is MainBotStep {
  const item = object(value)
  return (
    !!item &&
    typeof item.id === 'string' &&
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

/** 检查主对话轮次与关联步骤。
 * @param value 待核对消息。
 * @returns 响应符合主对话契约时为 true。
 */
function isTurn(value: unknown): value is MainBotTurn {
  const item = object(value)
  return (
    !!item &&
    typeof item.id === 'string' &&
    typeof item.text === 'string' &&
    typeof item.at === 'number' &&
    isPhase(item.phase) &&
    optionalText(item.reply) &&
    (item.steps === undefined || (Array.isArray(item.steps) && item.steps.every(isStep)))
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
    throw new Error('无法读取主 Bot 配置')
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

/** 读取一页真实主对话历史。
 * @param signal 调用方取消信号。
 * @param before 可选的向前分页游标。
 * @returns 校验后的消息及下一游标。
 * @throws 网络、服务或响应格式异常。
 */
export async function readMainBotHistory(signal: AbortSignal, before = 0): Promise<MainBotPage> {
  const data = object(
    await request(resource + '/messages' + (before ? '?before=' + before : ''), Method.Get, signal)
  )
  if (
    !data ||
    !Array.isArray(data.turns) ||
    !data.turns.every(isTurn) ||
    typeof data.before !== 'number'
  )
    throw new Error('无法读取主对话历史')
  return { turns: data.turns, before: data.before }
}

/** 受理一条主对话消息，后台任务仍由 Go 运行。
 * @param input 请求身份、正文及可选模型设置。
 * @param signal 调用方取消信号。
 * @throws 未能确认受理时传播错误，可复用原请求 ID 重试。
 */
export async function sendMainBot(input: MainBotInput, signal: AbortSignal): Promise<void> {
  await request(resource + '/messages', Method.Post, signal, input)
}

/** 请求停止主对话计划。实际终态通过历史读回。
 * @param id 主对话请求 ID。
 * @param signal 调用方取消信号。
 * @throws 运行已结算或请求失败时传播错误。
 */
export async function stopMainBot(id: string, signal: AbortSignal): Promise<void> {
  await request(resource + '/tasks/' + encodeURIComponent(id) + '/stop', Method.Post, signal, {})
}
