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
  MessageKind,
  subscribeMainBot,
  type ConversationData,
  type Preferences,
  type TaskView,
  type PublicMessage,
  type MainBotProfile,
  type MainBotTurn
} from '@/services/main-bot'

/** 判断是否仍在处理。
 * @param phase 当前任务阶段。
 * @returns 任务是否仍可见为活动项。
 */
export function isLive(phase: MainBotPhase): boolean {
  return ![
    MainBotPhase.Failed,
    MainBotPhase.Succeeded,
    MainBotPhase.Cancelled,
    MainBotPhase.Unknown,
    MainBotPhase.Interrupted
  ].includes(phase)
}

/** 根据界面可见性订阅事件，后台执行由 Go 管理。
 * @param active 当前 Bot 工作台是否可见。
 * @param selected 当前是否打开主对话。
 * @returns 配置、任务消息和编辑、读回及翻页入口。
 */
export function useMainBot(active: Readonly<Ref<boolean>>, selected: Readonly<Ref<boolean>>) {
  /** 已读到的服务配置。 */
  const profile = shallowRef<MainBotProfile>()
  /** 已加载消息，按标识去重。 */
  const messages = ref(new Map<string, PublicMessage>())
  /** 每个任务只保留最高版本的投影。 */
  const tasks = ref(new Map<string, TaskView>())
  /** 当前会话的表达偏好。 */
  const preferences = shallowRef<Preferences>()
  /** 更早消息位置使用十进制字符串。 */
  const before = ref('0')
  /** 首次读取或翻页错误。 */
  const error = ref('')
  /** 防止翻页重复受理。 */
  const paging = ref(false)
  /** 组件生命周期。 */
  const lifetime = new AbortController()
  /** 当前断线恢复计时器。 */
  let retry: ReturnType<typeof setTimeout> | undefined
  /** 将相邻的同任务回复放在同一个头像下，逐条保留消息身份。 */
  const turns = computed(() => {
    const rows: MainBotTurn[] = []
    const latest = new Map<string, MainBotTurn>()
    const inputs = new Map<string, MainBotTurn>()
    const sorted = [...messages.value.values()].sort((a, b) =>
      BigInt(a.sequence) < BigInt(b.sequence) ? -1 : 1
    )
    for (const m of sorted) {
      const isUser = m.kind === MessageKind.User
      let row = m.replyTo ? inputs.get(m.replyTo) : rows.at(-1)
      if (isUser || !row || (!m.replyTo && (!m.taskId || latest.get(m.taskId) !== row))) {
        row = {
          id: m.messageId,
          text: isUser ? m.text : '',
          at: m.at,
          phase: MainBotPhase.Succeeded,
          replies: []
        }
        rows.push(row)
        if (isUser) inputs.set(m.messageId, row)
      }
      if (!isUser) {
        row.replies.push(m)
        row.reply = m.text
      }
      if (m.taskId) latest.set(m.taskId, row)
    }
    for (const t of tasks.value.values()) {
      let row = latest.get(t.taskId)
      if (!row && isLive(t.phase)) {
        row = { id: t.taskId, at: t.at, text: t.title, phase: t.phase, replies: [] }
        rows.unshift(row)
      }
      if (row) {
        row.task = t
        row.phase = t.phase
        row.steps = t.steps
      }
    }
    return rows
  })
  /** 合并快照、受理响应和事件，慢响应不能覆盖较新状态。
   * @param data 已校验的消息与任务。
   * @param older 是用户向前翻页时保留当前阅读区。
   */
  function merge(data: ConversationData, older = false): void {
    if (lifetime.signal.aborted) return
    for (const m of data.messages) messages.value.set(m.messageId, m)
    for (const t of data.tasks)
      if ((tasks.value.get(t.taskId)?.taskVersion ?? 0) < t.taskVersion)
        tasks.value.set(t.taskId, t)
    // 推送不会无限保留旧卡片。向前翻页按明确请求扩展；未结算项始终由任务索引保留。
    if (!older && !paging.value && messages.value.size > 600) {
      const sorted = [...messages.value.values()].sort((a, b) =>
        BigInt(a.sequence) < BigInt(b.sequence) ? -1 : 1
      )
      for (const m of sorted.slice(0, -500)) messages.value.delete(m.messageId)
      before.value = sorted[sorted.length - 500].sequence
      const keep = new Set([...messages.value.values()].map((m) => m.taskId))
      for (const [id, t] of tasks.value)
        if (!isLive(t.phase) && !keep.has(id)) tasks.value.delete(id)
    }
  }
  /** 只应用最新偏好修订。
   * @param value 受理后的偏好。
   */
  function configure(value: Preferences): void {
    if (!lifetime.signal.aborted && value.revision >= (preferences.value?.revision ?? 0))
      preferences.value = value
  }
  /** 在本窗口保留较新修订，避免轮询覆盖刚保存的名称。
   * @param value 刚从服务读到的配置。
   */
  function applyProfile(value: MainBotProfile): void {
    if (!lifetime.signal.aborted && value.nameRevision >= (profile.value?.nameRevision ?? 0))
      profile.value = value
  }

  /** 读回一致快照，失败保留已显示的数据。
   * @returns 读取成功时返回续接游标，失败时返回空串。
   */
  async function snapshot(): Promise<string> {
    if (!active.value || lifetime.signal.aborted) return ''
    const [config, history] = await Promise.allSettled([
      readMainBot(lifetime.signal),
      readMainBotHistory(lifetime.signal)
    ])
    if (lifetime.signal.aborted) return ''
    if (config.status === 'fulfilled') applyProfile(config.value)
    if (history.status === 'fulfilled') {
      if (!messages.value.size || (before.value === '0' && messages.value.size <= 30))
        before.value = history.value.before
      merge(history.value)
      configure(history.value.preferences)
    }
    const failure =
      history.status === 'rejected'
        ? history.reason
        : config.status === 'rejected'
          ? config.reason
          : undefined
    error.value = failure instanceof Error ? failure.message : failure ? '无法读取主对话' : ''
    return history.status === 'fulfilled' ? history.value.cursor : ''
  }
  /** 手动重试读取。
   * @returns 在请求结束或错误信息已保存后完成。
   */
  async function refresh(): Promise<void> {
    await snapshot()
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
    if (before.value === '0' || paging.value) return
    paging.value = true
    try {
      const result = await readMainBotHistory(lifetime.signal, before.value)
      if (lifetime.signal.aborted) return
      merge(result, true)
      before.value = result.before
    } catch (failure) {
      if (!lifetime.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法加载更早记录'
    } finally {
      if (!lifetime.signal.aborted) paging.value = false
    }
  }

  /** 先取一致快照再追赶公开事件，断线时退避。
   * @param signal 当前可见周期的取消信号。
   * @param delay 下次重试间隔，单位毫秒。
   * @returns 订阅结束并已清理或安排重新连接。
   */
  async function connect(signal: AbortSignal, delay = 1000): Promise<void> {
    const cursor = await snapshot()
    if (signal.aborted) return
    let next = Math.min(30000, delay * 2)
    if (cursor) {
      try {
        await subscribeMainBot(cursor, signal, merge, configure)
        next = 1000
      } catch {
        if (signal.aborted) return
        error.value = '正在重新连接 Bot…'
      }
    }
    if (!signal.aborted) retry = setTimeout(() => connect(signal, next), delay)
  }
  watch(
    [active, selected],
    (_value, _prior, cleanup) => {
      const generation = new AbortController()
      cleanup(() => {
        generation.abort()
        clearTimeout(retry)
      })
      if (active.value) return connect(generation.signal)
    },
    { immediate: true }
  )
  onScopeDispose(() => {
    lifetime.abort()
    clearTimeout(retry)
  })
  return {
    profile,
    turns,
    before,
    error,
    paging,
    refresh,
    rename,
    loadOlder,
    merge,
    preferences,
    configure
  }
}
