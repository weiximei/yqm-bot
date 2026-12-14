/** 工作台对本机服务的可见连接状态；检查期间旧结果由页面替换。 */
export enum ConnectionState {
  /** 发起请求后等待真实接口结果。 */
  Checking = 'checking',
  /** 服务已确认 SQLite 可连接。 */
  Ready = 'ready',
  /** 服务失联、报错、超时或响应契约不匹配。 */
  Unavailable = 'unavailable'
}

/**
 * 验证同源本机健康接口，跳过缓存并限制单次等待。
 * @param signal 调用方的取消信号，卸载或新请求开始时由页面取消。
 * @returns 成功时确认服务已就绪。
 * @throws 网络、超时、取消、非成功 HTTP 或响应格式不符合契约时拒绝。
 * @example
 * import { checkLocalService } from '@/services/health'
 * const controller = new AbortController()
 * await checkLocalService(controller.signal)
 */
export async function checkLocalService(signal: AbortSignal): Promise<void> {
  const response = await fetch('/api/v1/health', {
    cache: 'no-store',
    signal: AbortSignal.any([signal, AbortSignal.timeout(4_000)])
  })
  if (!response.ok) throw new Error('本机服务暂不可用。')
  const payload: unknown = await response.json()
  if (
    typeof payload !== 'object' ||
    payload === null ||
    !('status' in payload) ||
    payload.status !== ConnectionState.Ready
  ) {
    throw new Error('本机服务返回了未知状态。')
  }
}
