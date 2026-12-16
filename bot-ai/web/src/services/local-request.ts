/** 同源 JSON API 请求适配器，共享超时、取消及 Go 错误文案。 */

/** 本地 JSON API 使用的方法。 */
export enum Method {
  /** 读取。 */ Get = 'GET',
  /** 写入动作或复杂查询。 */ Post = 'POST',
  /** 更新。 */ Put = 'PUT',
  /** 删除。 */ Delete = 'DELETE'
}

/** Go HTTP 失败，保留状态码和受控响应供调用方处理业务确认。
 * @example
 * if (error instanceof LocalRequestError && error.status === 409) showConflict()
 */
export class LocalRequestError extends Error {
  /** 创建包含 HTTP 状态的请求错误。
   * @param message Go 提供的公开提示。
   * @param status 实际 HTTP 状态码。
   * @param response 尚未校验的响应体。
   */
  constructor(
    message: string,
    readonly status: number,
    readonly response: unknown
  ) {
    super(message)
  }
}

/** 安全读取未知 JSON 对象。
 * @param value API 数据。
 * @returns 可检查字段的对象或 undefined。
 */
export function object(value: unknown): Record<string, unknown> | undefined {
  if (value && typeof value === 'object' && !Array.isArray(value))
    return Object.fromEntries(Object.entries(value))
}

/** 从 Go 本机服务读取 JSON。
 * @param path 同源 API 路径。
 * @param method 请求方法。
 * @param signal 调用方的取消信号。
 * @param body 可选 JSON 参数。
 * @param timeoutMs 请求预算，默认 8000 毫秒。握手或目录检查可使用更长的有界预算。
 * @param headers 仅用于同源协议能力协商。
 * @returns HTTP 204 时为空，其余成功时返回待校验的 JSON。
 * @throws 网络、取消、超时、HTTP 或 JSON 解析错误。
 * @example
 * import { Method, request } from '@/services/local-request'
 * const response = await request('/api/v1/bots', Method.Get, controller.signal)
 */
export async function request(
  path: string,
  method: Method,
  signal: AbortSignal,
  body?: object,
  timeoutMs = 8000,
  headers?: Record<string, string>
): Promise<unknown> {
  const response = await fetch(path, {
    method,
    cache: 'no-store',
    signal: AbortSignal.any([signal, AbortSignal.timeout(timeoutMs)]),
    ...(body && {
      headers: { ...headers, 'Content-Type': 'application/json' },
      body: JSON.stringify(body)
    })
  })
  if (response.status === 204) return
  if (!response.ok) {
    const raw: unknown = await response.json().catch(() => undefined)
    const error = object(raw)
    throw new LocalRequestError(
      typeof error?.message === 'string' ? error.message : '无法连接本地 Bot 服务',
      response.status,
      raw
    )
  }
  return response.json()
}
