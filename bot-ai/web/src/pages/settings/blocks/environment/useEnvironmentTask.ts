import { computed, onMounted, onScopeDispose, ref, shallowRef } from 'vue'

/** 在环境检测内读取执行端持有的任务。区块销毁时停止读取，已受理的任务由 Go 继续。
 * @param read 执行端状态读取策略，initial 表示首次打开。
 * @param inProgress 判断任务是否需要更快的轮询。
 * @returns 可展示的任务、等待及失败状态，以及明确执行某项操作的函数。
 * @example
 * import { prepareTerminal, readTerminalPreparation, TerminalPreparationPhase } from '@/services/terminal-preparation'
 * import { useEnvironmentTask } from './useEnvironmentTask'
 * const { start } = useEnvironmentTask(readTerminalPreparation, (task) => task.phase === TerminalPreparationPhase.Preparing)
 * // 绑定给组件按钮：@click="start(prepareTerminal)"
 */
export function useEnvironmentTask<T>(
  read: (signal: AbortSignal, initial: boolean) => Promise<T | undefined>,
  inProgress: (task: T) => boolean
) {
  /** 执行端已确认的最近任务快照。 */
  const task = shallowRef<T>()
  /** 初次读取或用户动作正在等待回执。 */
  const busy = ref(true)
  /** 本轮通信错误，执行端任务自身的错误由其快照携带。 */
  const error = ref('')
  /** 活动阶段由依赖能力自己的状态契约确定。 */
  const active = computed(() => task.value !== undefined && inProgress(task.value))
  /** 用户操作绑定区块的请求生命周期。 */
  const life = new AbortController()
  /** 单次快照读取，提交用户动作前取消以避免旧响应覆盖回执。 */
  let reading: AbortController | undefined
  /** 在处于空闲时仍定期发现原业务页签发起的任务。 */
  let timer: ReturnType<typeof setTimeout> | undefined

  /** 只有区块仍可见时才安排下一次顺序读取。 */
  function schedule(): void {
    clearTimeout(timer)
    if (!life.signal.aborted) timer = setTimeout(refresh, active.value ? 600 : 3000)
  }

  /** 读取最新的本机任务，可由具体区块选择是否做首次检测。
   * @param initial 是否为首次读取。
   * @returns 本轮状态已更新或读取失败已报告。
   */
  async function refresh(initial = false): Promise<void> {
    const request = new AbortController()
    reading = request
    try {
      const snapshot = await read(request.signal, initial)
      if (!request.signal.aborted) {
        task.value = snapshot
        error.value = ''
      }
    } catch (failure) {
      if (!request.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法读取环境检测状态。'
    } finally {
      if (reading === request) reading = undefined
      if (!request.signal.aborted) {
        busy.value = false
        schedule()
      }
    }
  }

  /** 受理用户明确选择的操作，在确认阶段禁用重复点击。
   * @param accept 操作调用，接收当前区块的取消信号。
   * @returns 执行端已受理或失败已显示。
   */
  async function start(accept: (signal: AbortSignal) => Promise<T>): Promise<void> {
    if (busy.value || active.value) return
    reading?.abort()
    clearTimeout(timer)
    busy.value = true
    error.value = ''
    try {
      const snapshot = await accept(life.signal)
      if (!life.signal.aborted) task.value = snapshot
    } catch (failure) {
      if (!life.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法开始环境检测。'
    } finally {
      if (!life.signal.aborted) {
        busy.value = false
        schedule()
      }
    }
  }

  onMounted(() => refresh(true))
  onScopeDispose(() => {
    life.abort()
    reading?.abort()
    clearTimeout(timer)
  })
  return { task, active, busy, error, start }
}
