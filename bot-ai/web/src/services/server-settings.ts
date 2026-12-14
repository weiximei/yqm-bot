/** 本机服务设置的 HTTP 适配器。保存影响之后打开的终端，重启等待服务实例变更。
 * @example
 * import { readServerSettings } from '@/services/server-settings'
 * const settings = await readServerSettings(new AbortController().signal)
 */
import { LocalRequestError, Method, object, request } from './local-request'

/** 本机服务支持保存的原生终端后端。 */
export enum PtyBackend {
  /** 使用当前操作系统的默认值。 */ Auto = 'auto',
  /** 使用 Go 原生 PTY 宿主。 */ Go = 'go',
  /** 使用 Node.js PTY 宿主。 */ Node = 'node'
}

/** 服务配置和本轮重启标识，由 Go 统一维护。 */
export interface ServerSettings {
  /** 默认为自动，可覆盖后续新建终端。 */ ptyBackend: PtyBackend
  /** 新终端优先尝试的实际后端。 */ effectivePtyBackend: PtyBackend.Go | PtyBackend.Node
  /** 每次初始化后的唯一身份。 */ instanceId: string
}

/** 服务配置和重启动作共用的路径。 */
const endpoint = '/api/v1/settings/server'
/** 重启后确认新实例的最大等待时间，单位毫秒。 */
const restartBudget = 20_000

/** 校验来自下拉选择或 HTTP 的后端值。
 * @param value 待验证值。
 * @returns 是否为稳定的后端枚举值。
 */
export function isPtyBackend(value: unknown): value is PtyBackend {
  return value === PtyBackend.Auto || value === PtyBackend.Go || value === PtyBackend.Node
}

/** 将外部 JSON 验证为页面可用的设置。
 * @param value Go 接口返回的未知数据。
 * @returns 已验证的设置。
 * @throws 返回协议无效。
 */
function parseSettings(value: unknown): ServerSettings {
  const data = object(value)
  const backend = data?.ptyBackend
  const effective = data?.effectivePtyBackend
  const instance = data?.instanceId
  if (
    !isPtyBackend(backend) ||
    (effective !== PtyBackend.Go && effective !== PtyBackend.Node) ||
    typeof instance !== 'string' ||
    !instance
  ) {
    throw new Error('本机服务返回了无效的配置')
  }
  return { ptyBackend: backend, effectivePtyBackend: effective, instanceId: instance }
}

/** 读取当前已保存的服务配置。
 * @param signal 调用方取消信号。
 * @returns 当前实例的配置。
 * @throws 网络、取消或协议错误。
 */
export async function readServerSettings(signal: AbortSignal): Promise<ServerSettings> {
  return parseSettings(await request(endpoint, Method.Get, signal))
}

/** 保存新终端使用的后端。
 * @param backend 用户已确认的后端选择。
 * @param signal 调用方取消信号。
 * @returns Go 确认持久化后的配置。
 * @throws 保存、取消或协议错误。
 */
export async function saveServerSettings(
  backend: PtyBackend,
  signal: AbortSignal
): Promise<ServerSettings> {
  return parseSettings(await request(endpoint, Method.Put, signal, { ptyBackend: backend }))
}

/** 请求本机服务重启并确认新的实例可用。连接关闭后只轮询读取，不重复提交重启。
 * @param instanceId 当前实例身份。
 * @param signal 调用方取消信号。
 * @returns 重新启动后的服务配置。
 * @throws 请求被拒绝、调用取消或等待新实例超时。
 */
export async function restartLocalServer(
  instanceId: string,
  signal: AbortSignal
): Promise<ServerSettings> {
  try {
    await request(`${endpoint}/restart`, Method.Post, signal, { instanceId })
  } catch (error) {
    if (signal.aborted || error instanceof LocalRequestError) throw error
  }

  const deadline = performance.now() + restartBudget
  while (performance.now() < deadline) {
    signal.throwIfAborted()
    try {
      const current = parseSettings(await request(endpoint, Method.Get, signal, undefined, 1000))
      if (current.instanceId !== instanceId) return current
    } catch {
      signal.throwIfAborted()
    }
    await new Promise<void>((resolve) => window.setTimeout(resolve, 400))
  }
  throw new Error('尚未确认本机服务重新启动，请稍后刷新状态。')
}
