/** 公共设置使用 Go 持有的发行任务。关闭弹窗或重载浏览器后可从同源接口查询。 */
import type { AiProvider } from '@/pages/bot/types'
import { DirectoryAgent, type DirectoryMutation } from './ai-agent-directory'
import { Method, object, request } from './local-request'
import { AIInstallComponent, isConnectionProvider } from './workbench-settings'

/** Go 已确认的后台任务阶段。 */
export enum ToolOperationPhase {
  /** 等待已有模型调用退出。 */ Waiting = 'waiting',
  /** 正在下载、校验和发布。 */ Running = 'running',
  /** Go 已完成发布。 */ Done = 'done',
  /** 等待超时或发布失败。 */ Failed = 'failed'
}

/** Go 本机进程保留的最近一次发行任务。 */
export interface ToolOperation {
  /** 本次后台操作的身份。 */ id: string
  /** 固定品牌。 */ provider: AiProvider
  /** 目录身份，品牌路径启动时为空。 */ agent?: DirectoryAgent
  /** Go 目录提供的显示名。 */ name?: string
  /** Go 目录提供的官方说明。 */ guide?: string
  /** 用户确认的 CLI 或适配器版本。 */ version: string
  /** 待安装组件，省略时表示完整安装。 */ component?: AIInstallComponent
  /** 是否是更新入口。 */ update: boolean
  /** Go 当前阶段。 */ phase: ToolOperationPhase
  /** 已发布连接及部分完成提示。 */ result?: DirectoryMutation
  /** 可公开的失败原因。 */ error?: string
  /** Go 实际记录的接收、开始和结束时间，单位 Unix 毫秒。 */ times: ToolOperationTimes
}

/** Go 后台任务的活动时间，未发生的阶段使用 0。 */
export interface ToolOperationTimes {
  /** Go 收到用户确认。 */ queuedAt: number
  /** Go 开始维护。 */ startedAt: number
  /** Go 记录最终结果。 */ finishedAt: number
}

/** 校验后台任务记录使用的 Unix 毫秒时间。
 * @param time 未验证的 Go 字段。
 * @returns 是否可安全用于显示。
 */
function isTimestamp(time: unknown): time is number {
  return typeof time === 'number' && Number.isSafeInteger(time) && time >= 0 && time <= 8.64e15
}
/** 兼容只读状态接口空响应，拒绝未识别的阶段和工具身份。
 * @param raw Go 返回的未验证 JSON。
 * @returns 可展示的任务状态。
 * @throws 任务字段无法校验。
 */
function decodeOperation(raw: unknown): ToolOperation {
  const data = object(raw)
  const phase = Object.values(ToolOperationPhase).find((value) => value === data?.phase)
  const agent = Object.values(DirectoryAgent).find((value) => value === data?.agent)
  const component = Object.values(AIInstallComponent).find((value) => value === data?.component)
  const result = object(data?.result)
  if (
    !data ||
    !phase ||
    typeof data.id !== 'string' ||
    !isConnectionProvider(data.provider) ||
    (data.agent !== undefined && !agent) ||
    (data.name !== undefined && typeof data.name !== 'string') ||
    (data.guide !== undefined &&
      (typeof data.guide !== 'string' || !data.guide.startsWith('https://'))) ||
    typeof data.version !== 'string' ||
    (data.component !== undefined && !component) ||
    typeof data.update !== 'boolean' ||
    !isTimestamp(data.queuedAt) ||
    !isTimestamp(data.startedAt) ||
    !isTimestamp(data.finishedAt) ||
    (data.error !== undefined && typeof data.error !== 'string') ||
    (data.result !== undefined &&
      (typeof result?.profileId !== 'string' ||
        (result.notice !== undefined && typeof result.notice !== 'string')))
  )
    throw new Error('发行任务状态无效')
  return {
    id: data.id,
    provider: data.provider,
    agent,
    name: data.name,
    guide: data.guide,
    version: data.version,
    component,
    update: data.update,
    phase,
    error: data.error,
    times: { queuedAt: data.queuedAt, startedAt: data.startedAt, finishedAt: data.finishedAt },
    result:
      typeof result?.profileId === 'string'
        ? {
            profileId: result.profileId,
            notice: typeof result.notice === 'string' ? result.notice : undefined
          }
        : undefined
  }
}

/** 从实际 Go 服务读回当前任务。
 * @param signal 当前读取的取消信号。
 * @returns 当前任务，无任务时为空。
 * @throws 服务离线或状态无效。
 * @example
 * const task = await readToolOperation(new AbortController().signal)
 */
export async function readToolOperation(signal: AbortSignal): Promise<ToolOperation | undefined> {
  const data = await request('/api/v1/settings/ai/operation', Method.Get, signal)
  return data === null ? undefined : decodeOperation(data)
}

/** 提交已由用户明确确认的工具与版本，后台执行由 Go 持有。
 * @param target 目标品牌、版本、安装范围及可选目录身份。
 * @param signal 当前提交的取消信号。
 * @returns Go 确认的后台任务。
 * @throws 请求失败、其他任务已在执行或返回状态无效。
 * @example
 * await startToolOperation({ provider: AiProvider.Claude, version: '2.1.5', update: true }, signal)
 */
export async function startToolOperation(
  target: Pick<ToolOperation, 'provider' | 'agent' | 'version' | 'update' | 'component'>,
  signal: AbortSignal
): Promise<ToolOperation> {
  const path = target.agent
    ? `/directory/${target.agent}/install`
    : `/install?provider=${target.provider}`
  return decodeOperation(
    await request('/api/v1/settings/ai' + path, Method.Post, signal, {
      version: target.version,
      background: true,
      update: target.update,
      component: target.component
    })
  )
}
