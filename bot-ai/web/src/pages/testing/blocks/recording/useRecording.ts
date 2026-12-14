import { onScopeDispose, ref, shallowRef } from 'vue'
import { testing } from '@/services/testing'
import { Method, request } from '@/services/local-request'
import {
  TestRecordingState,
  type TestRecording,
  type TestRecordingControl,
  type TestRecordingRequest
} from '@/services/testing-recording'

/**
 * 录制页私有浏览器会话。作用域退出只取消轮询，显式关闭才回收本机进程。
 * 单次交互完成后接收该命令的状态，丢弃交互期间已过时的轮询结果。
 * @example
 * const recording = useRecording()
 * await recording.open({ projectId, environmentId, mode: TestRecordingMode.Case })
 * await recording.close()
 * @returns 录制状态、操作及释放入口。
 */
export function useRecording() {
  /** 当前可信快照，帧可能复用上一轮采样。 */
  const view = shallowRef<TestRecording>()
  /** 单次打开或交互执行中。 */
  const busy = ref(false)
  /** 当前浏览器取自已有录制，界面不得再次导航到初始路径。 */
  const resumed = ref(false)
  /** 本机 API 失败反馈。 */
  const error = ref('')
  /** 当前操作周期。 */
  let lifetime = new AbortController()
  /** 单一轮询任务句柄。 */
  let timer: ReturnType<typeof setTimeout> | undefined
  /** 已开始或完成的命令序号。 */
  let revision = 0

  /** 接收新状态并保留尚未替换的帧。
   * @param next 本机执行器快照。
   */
  function merge(next: TestRecording): void {
    const frame =
      next.frame ??
      (view.value?.id === next.id && view.value.path === next.path ? view.value.frame : undefined)
    const ended = [TestRecordingState.Complete, TestRecordingState.Failed].includes(next.state)
    view.value = { ...next, frame: ended ? undefined : frame }
  }

  /** 在现行生命周期安排下一帧，未结束的请求无需并发重叠。
   * @param active 当前录制的取消上下文。
   * @returns 单次轮询已结算。
   */
  async function poll(active: AbortController): Promise<void> {
    const current = view.value
    if (
      !current ||
      active.signal.aborted ||
      [TestRecordingState.Complete, TestRecordingState.Failed].includes(current.state)
    )
      return
    const ticket = revision
    try {
      const next = await testing.recording(current.id, current.frame?.number ?? 0, active.signal)
      if (!active.signal.aborted && ticket === revision && !busy.value) {
        merge(next)
        error.value = ''
      }
    } catch (reason) {
      if (!active.signal.aborted && ticket === revision && !busy.value)
        error.value = reason instanceof Error ? reason.message : '无法读取浏览器状态。'
    } finally {
      if (!active.signal.aborted)
        timer = setTimeout(() => {
          void poll(active)
        }, 420)
    }
  }

  /** 关闭当前录制并等待服务受理回收。
   * @returns 已完成本地清理或已送达停止。
   */
  async function close(): Promise<void> {
    const old = view.value
    lifetime.abort()
    clearTimeout(timer)
    view.value = undefined
    resumed.value = false
    busy.value = false
    revision++
    if (old && ![TestRecordingState.Complete, TestRecordingState.Failed].includes(old.state)) {
      try {
        await testing.stopRecording(old.id, AbortSignal.timeout(5000))
      } catch (reason) {
        error.value = reason instanceof Error ? reason.message : '浏览器回收请求失败。'
      }
    }
  }

  /** 在当前已配置环境打开受控 Chromium。
   * @param request 环境、视口和范围。
   * @returns 首个快照已受理，失败保留页面反馈。
   */
  async function open(request: TestRecordingRequest): Promise<void> {
    await close()
    const active = new AbortController()
    lifetime = active
    busy.value = true
    error.value = ''
    try {
      const existing = await findRecording(request, active.signal)
      const next = existing
        ? await testing.recording(existing, 0, active.signal)
        : await testing.startRecording(
            request,
            AbortSignal.any([active.signal, AbortSignal.timeout(8000)])
          )
      if (!active.signal.aborted) {
        resumed.value = existing !== undefined
        merge(next)
        timer = setTimeout(() => {
          void poll(active)
        }, 140)
      }
    } catch (reason) {
      if (!active.signal.aborted)
        error.value = reason instanceof Error ? reason.message : '无法打开录制浏览器。'
    } finally {
      if (!active.signal.aborted) busy.value = false
    }
  }

  /** 恢复该项目、环境和用途未结束的录制，保留已打开的现场和记录。
   * @param scope 录制入口用于确定对应现场的项目、环境和用途。
   * @param signal 当前查找取消信号。
   * @returns 对应的现有会话标识，空值表示需要新建。
   */
  async function findRecording(
    scope: TestRecordingRequest,
    signal: AbortSignal
  ): Promise<string | undefined> {
    const rows = await request(
      '/api/v1/testing/recordings?project=' + encodeURIComponent(scope.projectId),
      Method.Get,
      signal
    )
    if (!Array.isArray(rows)) throw new Error('进行中的录制格式无效。')
    for (const value of rows) {
      if (
        value &&
        typeof value === 'object' &&
        'id' in value &&
        typeof value.id === 'string' &&
        'environmentId' in value &&
        value.environmentId === scope.environmentId &&
        'mode' in value &&
        value.mode === scope.mode &&
        ('taskId' in value ? value.taskId : undefined) === scope.taskId &&
        ('ruleId' in value ? value.ruleId : undefined) === scope.ruleId
      )
        return value.id
    }
    return undefined
  }

  /** 派发单个正常浏览器操作。
   * @param value 固定动作与现场参数。
   * @returns 操作后的快照，传输失败或尚未就绪时为空。
   */
  async function send(value: TestRecordingControl): Promise<TestRecording | undefined> {
    const current = view.value
    const active = lifetime
    if (busy.value || !current) return
    busy.value = true
    revision++
    error.value = ''
    try {
      const next = await testing.controlRecording(current.id, value, active.signal)
      if (active.signal.aborted) return
      merge(next)
      return next
    } catch (reason) {
      if (!active.signal.aborted)
        error.value = reason instanceof Error ? reason.message : '浏览器操作失败。'
    } finally {
      if (!active.signal.aborted) busy.value = false
    }
  }

  onScopeDispose(() => {
    lifetime.abort()
    clearTimeout(timer)
  })
  return { view, busy, error, resumed, open, close, send }
}
