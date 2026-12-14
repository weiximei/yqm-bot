/** 本机 CLI 目录探测的短时占用重试。Go 的模型与权限探测共用进程额度。
 * 每次只重试 HTTP 409，取消时立即清理计时器，其他失败交给调用方处理。
 * @example
 * import { retryCLIInspection } from '@/services/cli-inspection'
 * const catalog = await retryCLIInspection(() => readAICatalog(provider, model, signal), signal)
 */
import { LocalRequestError } from './local-request'

/** Go 探测额度有限时使用的延迟，单位毫秒。 */
const busyDelays = [250, 750, 1500]

/** 等待探测额度，取消时释放计时器。
 * @param milliseconds 等待毫秒数。
 * @param signal 当前探测的取消信号。
 * @returns 到达等待时间或取消后完成。
 */
function waitForSlot(milliseconds: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) return resolve()
    /** 结束等待，移除取消监听。 */
    function finish(): void {
      clearTimeout(timer)
      signal.removeEventListener('abort', finish)
      resolve()
    }
    const timer = setTimeout(finish, milliseconds)
    signal.addEventListener('abort', finish, { once: true })
  })
}

/** 重试只读的 CLI 能力探测，快速切换会话时让正在关闭的探测先释放额度。
 * @param probe 单次探测函数，内部应使用相同的取消信号。
 * @param signal 此次探测的生命周期。
 * @returns 成功读取的目录。
 * @throws 取消、非占用失败或持续占用。
 */
export async function retryCLIInspection<T>(
  probe: () => Promise<T>,
  signal: AbortSignal
): Promise<T> {
  for (let attempt = 0; ; attempt++) {
    signal.throwIfAborted()
    try {
      return await probe()
    } catch (failure) {
      const delay = busyDelays[attempt]
      if (!(failure instanceof LocalRequestError) || failure.status !== 409 || delay === undefined)
        throw failure
      await waitForSlot(delay, signal)
    }
  }
}
