/** 项目复盘共用读取及写入。按组件持有请求，切换范围取消，变更广播不包含项目数据。
 * @example
 * import {useInsights} from '@/components/business/memory/useInsights'
 * const {data,refresh}=useInsights(()=>({path:'',query:{scope:props.scope}}))
 */
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { memoryWrite, type Change } from '@/services/memory'
import { LocalRequestError } from '@/services/local-request'
import {
  readInsights,
  writeInsight,
  type InsightSession,
  type InsightView,
  type Mutation
} from '@/services/insights'
import { learningWrite, type LearningCommand } from '@/services/learning'
/** 仅传递无内容的失效信号。 */
const channelName = 'yqm-memory-insights'
/** 同一页面和其他标签重新读取。 */
export function notifyInsights() {
  if (typeof BroadcastChannel === 'undefined') window.dispatchEvent(new Event(channelName))
  else {
    const bus = new BroadcastChannel(channelName)
    bus.postMessage(null)
    bus.close()
  }
}
/** 跟随来源读取一页，未授权的对话不展示统计。
 * @param source 当前视图路径及可见请求，空值即停用。
 * @returns 当前页、错误、加载和受控操作。
 */
export function useInsights(
  source: () =>
    | {
        /** 服务路径后缀。 */ path: string
        /** 当前会话或设置项目。 */ query: Record<string, string>
      }
    | undefined
) {
  /** 已核验的当前页。 */
  const data = shallowRef<InsightView>()
  /** 请求失败信息。 */
  const error = ref('')
  /** 写入锁。 */
  const busy = ref(false)

  /** 用户提交的请求指纹和幂等标识。 */
  let pending: { /** 变更指纹。 */ text: string; /** 重试 ID。 */ id: string } | undefined
  /** 读取切换或组件卸载时终止请求。 */
  let read: AbortController | undefined
  /** 生命周期内的写入取消信号。 */
  const lifetime = new AbortController()
  /** 当前视图，不在组件内写持久缓存。 */
  let bus: BroadcastChannel | undefined
  /** 重新读取指定页。
   * @param cursor 可选列表游标。
   * @returns 已更新或展示当前错误。
   */
  async function load(cursor = '') {
    read?.abort()
    const current = source()
    error.value = ''
    if (!current) {
      data.value = undefined
      return
    }
    const { signal } = (read = new AbortController())
    try {
      const v = await readInsights(current.path, { ...current.query, after: cursor }, signal)
      if (!signal.aborted) data.value = v
    } catch (e) {
      if (signal.aborted) return
      data.value = undefined
      if (
        current.query.sessionId &&
        e instanceof LocalRequestError &&
        [404, 409].includes(e.status)
      )
        return
      error.value = e instanceof LocalRequestError ? e.message : '暂时无法读取项目记录'
    }
  }
  /** 同步当前视图并返回首页。
   * @returns 读取结束，错误留在视图。
   */
  async function refresh() {
    await load()
  }
  /** 接收外部失效通知，先移除已撤回的内容。
   * @returns 重读当前范围。
   */
  async function invalidate() {
    data.value = undefined
    await refresh()
  }
  /** 统一处理复盘审核和反馈，输入一致时重用请求号。
   * @param change 页面已核对的动作。
   * @returns 成功时广播，冲突需刷新。
   */
  async function save(
    change:
      | Mutation
      | LearningCommand
      | (Change & { /** 已核验待处理记忆。 */ entry: NonNullable<Change['entry']> })
  ) {
    const scope = data.value?.scope
    if (!scope || busy.value) return
    busy.value = true
    error.value = ''
    const key = JSON.stringify([scope, change])
    if (pending?.text !== key) pending = { text: key, id: crypto.randomUUID() }
    try {
      if ('entry' in change) await memoryWrite(change, pending.id)
      else if ('scope' in change) await learningWrite(change, pending.id)
      else await writeInsight(scope, change, pending.id, lifetime.signal)
      if (lifetime.signal.aborted) return
      pending = undefined
      notifyInsights()
      return true
    } catch (e) {
      if (!lifetime.signal.aborted)
        error.value = e instanceof Error ? e.message : '保存失败，请刷新核对'
    } finally {
      if (!lifetime.signal.aborted) busy.value = false
    }
  }
  watch(source, invalidate, { immediate: true })
  watch(
    () => !!source(),
    (active, _, cleanup) => {
      if (!active) return
      bus = typeof BroadcastChannel === 'undefined' ? undefined : new BroadcastChannel(channelName)
      window.addEventListener(channelName, invalidate)
      bus?.addEventListener('message', invalidate)
      window.addEventListener('focus', refresh)
      cleanup(() => {
        bus?.close()
        window.removeEventListener(channelName, invalidate)
        window.removeEventListener('focus', refresh)
      })
    },
    { immediate: true }
  )
  onScopeDispose(() => {
    read?.abort()
    lifetime.abort()
  })
  return { data, error, busy, refresh, load, save }
}

/** 批量读取当前历史页的项目记忆条数，只有手动展开时才请求版本正文。
 * @param kind 普通助手或文字会话。
 * @param session 可见的会话身份，空表示暂停。
 * @param turns 本页已加载的原始轮次，忽略旧格式身份。
 * @returns 以原始轮次为键的计数，未核验时为空。
 * @example
 * const counts=useTurnCounts(InsightSession.AgentSession,()=>props.session.id,()=>props.turns.map(t=>t.id))
 */
export function useTurnCounts(kind: InsightSession, session: () => string, turns: () => string[]) {
  const { data } = useInsights(() => {
    const sessionId = session()
    if (!sessionId) return undefined
    const ids = turns()
      .filter((id) =>
        /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(id)
      )
      .slice(-100)
    return ids.length
      ? { path: '/usage', query: { sessionId, sessionKind: kind, turnIds: ids.join(',') } }
      : undefined
  })
  return computed(() => data.value?.counts ?? {})
}
