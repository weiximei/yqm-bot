/** 原生 CLI 登录的同源 API。应用只展示等待状态和 CLI 返回的官方链接。
 * @example
 * import { startToolLogin } from '@/services/ai-tool-auth'
 * const flow = await startToolLogin(provider, crypto.randomUUID(), signal)
 */
import type { AiProvider } from '@/pages/bot/types'
import { Method, object, request } from './local-request'

/** CLI 登录流程的公开阶段。 */
export enum ToolLoginState {
  /** 等待官方授权。 */ Pending = 'pending',
  /** CLI 复查确认。 */ Confirmed = 'confirmed',
  /** 启动失败、超时或未确认。 */ Failed = 'failed',
  /** 停止本机等待。 */ Cancelled = 'cancelled'
}

/** CLI 登录操作的临时结果。 */
export interface ToolLogin {
  /** 当次随机任务 ID。 */ id: string
  /** 当前公开阶段。 */ state: ToolLoginState
  /** 可选官方授权链接。 */ url: string
  /** 可选 Codex 设备码。 */ code: string
}

/** 原生登录的实际 Go 路径。 */
const base = '/api/v1/settings/ai/auth'

/** 拼装当前严格限定品牌的同源接口。
 * @param provider 已知品牌。
 * @param path 固定子路径和可选 URL 编码的任务 ID。
 * @param profile 已保存连接 ID，空值走品牌入口。
 * @returns 可直接用于同源请求的 URL。
 */
function route(provider: AiProvider, path: string, profile?: string): string {
  return base + path + '?' + new URLSearchParams({ provider, ...(profile ? { profile } : {}) })
}

/** 校验接口返回的公开登录状态。
 * @param value 不可信响应。
 * @returns 可呈现在工作台的临时授权资料。
 * @throws 字段或枚举有误。
 */
function decode(value: unknown): ToolLogin {
  const info = object(value)
  const state = Object.values(ToolLoginState).find((item) => item === info?.state)
  if (
    !state ||
    typeof info?.id !== 'string' ||
    typeof info.url !== 'string' ||
    typeof info.code !== 'string' ||
    (info.url !== '' && !info.url.startsWith('https://'))
  )
    throw new Error('CLI 登录状态格式无效')
  return { id: info.id, state, url: info.url, code: info.code }
}

/** 让 Go 启动所选品牌的原生授权。
 * @param provider 连接品牌。
 * @param id 本次唯一的客户端任务 UUID。
 * @param signal 界面请求的生命周期。
 * @param profile 命名连接 ID，省略时使用已配置的品牌入口。
 * @returns 已受理的公开状态。
 * @throws 请求或解码失败。
 */
export async function startToolLogin(
  provider: AiProvider,
  id: string,
  signal: AbortSignal,
  profile?: string
): Promise<ToolLogin> {
  return decode(await request(route(provider, '/login', profile), Method.Post, signal, { id }))
}

/** 读回当前登录状态。
 * @param provider 绑定的品牌。
 * @param id 正在等候的登录 UUID。
 * @param signal 当前查询的取消信号。
 * @param profile 命名连接 ID，省略时使用已配置的品牌入口。
 * @returns 最新状态与可选官方验证资料。
 * @throws 请求或解码失败。
 */
export async function readToolLogin(
  provider: AiProvider,
  id: string,
  signal: AbortSignal,
  profile?: string
): Promise<ToolLogin> {
  return decode(
    await request(route(provider, '/login/' + encodeURIComponent(id), profile), Method.Get, signal)
  )
}

/** 取消该次已受理的本机登录等待。
 * @param provider 绑定的品牌。
 * @param id 正在等候的登录 UUID。
 * @param signal 取消请求的生命周期。
 * @param profile 命名连接 ID，省略时使用已配置的品牌入口。
 * @returns 最新终态或已确认状态。
 * @throws 请求或解码失败。
 */
export async function cancelToolLogin(
  provider: AiProvider,
  id: string,
  signal: AbortSignal,
  profile?: string
): Promise<ToolLogin> {
  return decode(
    await request(
      route(provider, '/login/' + encodeURIComponent(id) + '/cancel', profile),
      Method.Post,
      signal,
      {}
    )
  )
}

/** 执行用户明确确认的共享账号退出。
 * @param provider 当前绑定的具体工具。
 * @param signal 当前请求的生命周期。
 * @param profile 命名连接 ID，省略时使用已配置的品牌入口。
 * @returns Go 完成并确认退出。
 * @throws 退出或复查失败。
 */
export async function logoutTool(
  provider: AiProvider,
  signal: AbortSignal,
  profile?: string
): Promise<void> {
  await request(
    route(provider, '/logout', profile),
    Method.Post,
    signal,
    { confirmed: true },
    14_000
  )
}

/** 打开系统终端中的官方 Claude CLI，授权码直接在该原生工具中输入。
 * @param signal 等待本机 launcher 启动的生命周期。
 * @param profile 命名连接 ID，省略时使用已配置的品牌入口。
 * @returns Go 已启动本机系统终端时返回。
 * @throws 当前已有登录、系统终端不可用或本机请求失败。
 */
export async function openClaudeLoginTerminal(
  signal: AbortSignal,
  profile?: string
): Promise<void> {
  await request(
    base + '/claude/system-terminal' + (profile ? '?' + new URLSearchParams({ profile }) : ''),
    Method.Post,
    signal,
    {}
  )
}
