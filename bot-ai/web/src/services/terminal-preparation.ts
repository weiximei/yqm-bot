/** Node PTY 环境接口。Go 执行原终端的检测、按需准备和校验，界面离开时只取消等待。
 * @example
 * import { readTerminalPreparation } from '@/services/terminal-preparation'
 * const task = await readTerminalPreparation(new AbortController().signal)
 */
import { Method, object, request } from './local-request'

/** 与本机服务一致的终端运行时阶段。 */
export enum TerminalPreparationPhase {
  /** 正在检查或补齐依赖。 */ Preparing = 'preparing',
  /** 依赖已经准备好。 */ Ready = 'ready',
  /** 检测或安装失败。 */ Failed = 'failed'
}

/** 设置与原生终端共用的准备任务快照。 */
export interface TerminalPreparation {
  /** 同一笔任务的稳定身份。 */ id: string
  /** 已由本机服务确认的阶段。 */ phase: TerminalPreparationPhase
  /** 失败时的用户提示，正常状态省略。 */ message?: string
}

/** 本机运行时的同源资源。 */
const path = '/api/v1/settings/terminal-preparation'

/** 校验本机服务的任务快照，拒绝未知阶段。
 * @param raw 未校验消息。
 * @returns 可以展示的任务。
 * @throws 协议字段不符时抛出错误。
 */
function decode(raw: unknown): TerminalPreparation {
  const data = object(raw)
  const phase = Object.values(TerminalPreparationPhase).find((value) => value === data?.phase)
  if (
    !phase ||
    typeof data?.id !== 'string' ||
    (data.message !== undefined && typeof data.message !== 'string')
  )
    throw new Error('终端运行环境状态无效')
  return { id: data.id, phase, message: data.message }
}

/** 读取最近一次自动或手动准备任务。
 * @param signal 取消当前请求。
 * @returns 当前进程的最近任务，首次准备前为空。
 * @throws 本机服务不可用或响应无效。
 */
export async function readTerminalPreparation(
  signal: AbortSignal
): Promise<TerminalPreparation | undefined> {
  const data = await request(path, Method.Get, signal)
  return data === null ? undefined : decode(data)
}

/** 用户点击后复用终端自动准备的同一个入口，缺失时按需准备。
 * @param signal 当前界面的等待取消信号。
 * @returns 已受理的本机任务。
 * @throws 请求失败或响应无效。
 */
export async function prepareTerminal(signal: AbortSignal): Promise<TerminalPreparation> {
  return decode(await request(path, Method.Post, signal, {}))
}
