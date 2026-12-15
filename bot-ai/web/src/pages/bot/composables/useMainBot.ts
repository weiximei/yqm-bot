/** 维护内置主对话的公开配置与最近一页活动，避免卸载后继续读取。
 * @example
 * import { computed } from 'vue'
 * import { useMainBot } from '@/pages/bot/composables/useMainBot'
 * const main = useMainBot(computed(() => true), computed(() => true))
 */
import { computed, onScopeDispose, ref, shallowRef, watch, type Ref } from 'vue'
import {
  MainBotPhase,
  readMainBot,
  readMainBotHistory,
  renameMainBot,
  type MainBotPage,
  type MainBotProfile,
  type MainBotTurn
} from '@/services/main-bot'

/** 根据界面可见性有界轮询，后台执行由 Go 管理。
 * @param active 当前 Bot 工作台是否可见。
 * @param selected 当前是否打开主对话。
 * @returns 配置、任务消息和编辑、读回及翻页入口。
 */
export function useMainBot(active: Readonly<Ref<boolean>>, selected: Readonly<Ref<boolean>>) {
  /** 已读到的服务配置。 */
  const profile = shallowRef<MainBotProfile>()
  /** 最近一页，倒序。 */
  const page = shallowRef<MainBotPage>({ turns: [], before: 0 })
  /** 用户读到的更早历史，倒序。 */
  const older = shallowRef<MainBotTurn[]>([])
  /** 非空时可继续加载旧历史。 */
  const olderBefore = ref<number>()
  /** 刷新或翻页失败的说明。 */
  const error = ref('')
  /** 当前是否正在翻页。 */
  const paging = ref(false)
  /** 保护所有请求不晚于当前页面生命周期。 */
  const lifetime = new AbortController()
  /** 单个活跃读取，避免叠加定时读取。 */
  let pending: Promise<void> | undefined
  /** 空闲时较低频读取。 */
  let next: ReturnType<typeof setTimeout> | undefined
  /** 可用于读取历史的游标。 */
  const before = computed(() => olderBefore.value ?? page.value.before)
  /** 用于时间线的正序轮次。 */
  const turns = computed(() =>
    [
      ...new Map([...page.value.turns, ...older.value].map((turn) => [turn.id, turn])).values()
    ].reverse()
  )
  /** 仍在执行或等待的轮次。 */
  const live = computed(() =>
    page.value.turns.some((turn) =>
      [MainBotPhase.Queued, MainBotPhase.Running, MainBotPhase.Waiting].includes(turn.phase)
    )
  )
  /** 在本窗口保留较新修订，避免轮询覆盖刚保存的名称。
   * @param value 刚从服务读到的配置。
   */
  function applyProfile(value: MainBotProfile): void {
    if (!lifetime.signal.aborted && value.nameRevision >= (profile.value?.nameRevision ?? 0))
      profile.value = value
  }

  /** 读回一页消息和当前名称，失败保留已有数据。 */
  async function refresh(): Promise<void> {
    if (!active.value || lifetime.signal.aborted) return
    if (pending) return pending
    pending = (async () => {
      const [config, history] = await Promise.allSettled([
        readMainBot(lifetime.signal),
        readMainBotHistory(lifetime.signal)
      ])
      if (lifetime.signal.aborted) return
      if (config.status === 'fulfilled') applyProfile(config.value)
      if (history.status === 'fulfilled') page.value = history.value
      const failure =
        config.status === 'rejected'
          ? config.reason
          : history.status === 'rejected'
            ? history.reason
            : undefined
      error.value = failure instanceof Error ? failure.message : failure ? '无法读取主对话' : ''
    })()
    try {
      await pending
    } finally {
      pending = undefined
    }
  }

  /** 保存名称。失败由编辑对话框保留输入并显示。
   * @param name 用户编辑名称。
   * @param revision 打开编辑时的版本。
   * @throws 过期修订或网络、服务错误。
   */
  async function rename(name: string, revision: number): Promise<void> {
    try {
      applyProfile(await renameMainBot(name, revision, lifetime.signal))
    } catch (failure) {
      await refresh()
      throw failure
    }
  }

  /** 加载更早记录，保留最近一页。 */
  async function loadOlder(): Promise<void> {
    if (!before.value || paging.value) return
    paging.value = true
    try {
      const result = await readMainBotHistory(lifetime.signal, before.value)
      if (lifetime.signal.aborted) return
      older.value = [...older.value, ...result.turns]
      olderBefore.value = result.before
    } catch (failure) {
      if (!lifetime.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法加载更早记录'
    } finally {
      if (!lifetime.signal.aborted) paging.value = false
    }
  }

  /** 可见状态定期读取，页面切换或关闭时释放计时器。
   * @param generation 标识本次监听周期，用于阻止过期读取安排新计时器。
   */
  async function poll(generation: AbortSignal): Promise<void> {
    if (generation.aborted || lifetime.signal.aborted || !active.value) return
    await refresh()
    if (!generation.aborted && !lifetime.signal.aborted)
      next = setTimeout(() => poll(generation), live.value ? 700 : selected.value ? 1800 : 4500)
  }

  watch(
    [active, selected],
    (_value, _previous, cleanup) => {
      const generation = new AbortController()
      cleanup(() => {
        generation.abort()
        clearTimeout(next)
      })
      return poll(generation.signal)
    },
    { immediate: true }
  )
  onScopeDispose(() => {
    lifetime.abort()
    clearTimeout(next)
  })

  return { profile, turns, before, error, paging, refresh, rename, loadOlder }
}
