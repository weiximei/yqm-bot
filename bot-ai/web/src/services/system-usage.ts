/** 同源读取工作台所在主机的汇总占用，服务端不返回进程名或路径。
 * @example
 * import { readSystemUsage } from '@/services/system-usage'
 * const snapshot = await readSystemUsage(false, new AbortController().signal)
 */
import { Method, object, request } from './local-request'

/** 服务进程树的 CPU 百分比和常驻内存字节数。 */
interface ProcessUsage {
  /** 按整机总能力计量的 0–100 百分比。 */ cpu: number
  /** 常驻内存字节数，进程共享页可能重复计入。 */ rss: number
}

/** 当前主机的可展示汇总，无法取得的指标保留为空。 */
export interface SystemUsage {
  /** 系统 CPU 使用率，0–100。 */ cpu: number | null
  /** 参与系统与进程比率计算的逻辑核心数。 */ cores: number
  /** 整机物理内存快照，无法读取时为空。 */ memory: {
    /** 已使用物理内存，单位字节。 */ used: number
    /** 整机物理内存，单位字节。 */ total: number
  } | null
  /** Go 服务与已知子进程详情。 */ service: ProcessUsage | null
  /** 仅子进程的汇总。 */ children: ProcessUsage | null
}

/** 判断是否为有效的 CPU 百分比。
 * @param value 未校验的响应值。
 * @returns 有限且处于 0–100 时为 true。
 */
function isPercent(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0 && value <= 100
}

/** 读取可选的进程汇总。
 * @param raw 未校验的本机响应。
 * @returns 已校验的详情或空。
 * @throws 字段不满足当前协议。
 */
function parseProcess(raw: unknown): ProcessUsage | null {
  if (raw === null) return null
  const view = object(raw)
  if (
    !isPercent(view?.cpu) ||
    typeof view?.rss !== 'number' ||
    !Number.isSafeInteger(view.rss) ||
    view.rss < 0
  )
    throw new Error('进程资源响应无效')
  return { cpu: view.cpu, rss: view.rss }
}

/** 读取 Go 所在主机的 CPU 和内存，按需获取进程详情。
 * @param detail 是否包括服务端支持的进程统计。
 * @param signal 页面隐藏或离开时取消等待。
 * @returns 校验后的主机快照。
 * @throws 请求、取消或协议异常。
 */
export async function readSystemUsage(detail: boolean, signal: AbortSignal): Promise<SystemUsage> {
  const view = object(
    await request(
      '/api/v1/system-usage' + (detail ? '?detail=1' : ''),
      Method.Get,
      signal,
      undefined,
      5000
    )
  )
  if (
    !view ||
    (view.cpu !== null && !isPercent(view.cpu)) ||
    typeof view.cores !== 'number' ||
    !Number.isSafeInteger(view.cores) ||
    view.cores <= 0
  )
    throw new Error('主机资源响应无效')
  const memory = object(view.memory)
  if (
    view.memory !== null &&
    (typeof memory?.used !== 'number' ||
      typeof memory.total !== 'number' ||
      !Number.isSafeInteger(memory.used) ||
      !Number.isSafeInteger(memory.total) ||
      memory.used < 0 ||
      memory.total <= 0 ||
      memory.used > memory.total)
  )
    throw new Error('主机内存响应无效')
  return {
    cpu: view.cpu,
    cores: view.cores,
    memory:
      memory && typeof memory.used === 'number' && typeof memory.total === 'number'
        ? { used: memory.used, total: memory.total }
        : null,
    service: parseProcess(view.service),
    children: parseProcess(view.children)
  }
}
