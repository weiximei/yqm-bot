/**
 * Bot 与 Agent 共用的会话运行读取。每个可见会话串行读取，隐藏、切换和卸载时释放请求与定时器。
 * 暂时读不到时保留已有卡片，成功后按原消息身份恢复。
 * @example
 * import { useConversationRuns } from '@/components/business/testing/useConversationRuns'
 * import { TestSource } from '@/services/testing-types'
 * const { runs, stale } = useConversationRuns(TestSource.Bot, () => thread.value, () => visible.value)
 */
import { shallowRef, ref, watch } from 'vue'
import { testing } from '@/services/testing'
import type { TestConversationRun, TestSource } from '@/services/testing-types'

/** 按当前可见会话管理一次读取循环。
 * @param kind 当前 Bot 或 Agent 来源。
 * @param session 当前会话 ID 的响应式读取函数。
 * @param visible 会话是否在前台的响应式读取函数。
 * @returns 按消息 ID 索引的提案、读取异常标记及最后一次成功读取时间。
 */
export function useConversationRuns(
  kind: TestSource,
  session: () => string,
  visible: () => boolean
) {
  /** 当前会话按已保存消息 ID 建立的运行提案索引。 */
  const runs = shallowRef(new Map<string, TestConversationRun[]>())
  /** 最近一次读取是否失败。下次成功自动恢复。 */
  const stale = ref(false)
  /** 最后一次成功读取当前会话快照的本地时间。切换会话后清空。 */
  const updated = ref('')

  watch(
    [session, visible],
    ([id, active], previous, onCleanup) => {
      if (id !== previous?.[0]) {
        runs.value = new Map()
        updated.value = ''
      }
      stale.value = false
      if (!id || !active) return
      const lifetime = new AbortController()
      let timer: ReturnType<typeof setTimeout> | undefined
      onCleanup(() => {
        lifetime.abort()
        if (timer !== undefined) clearTimeout(timer)
      })
      /** 读取本轮快照。失败保留上次投影，完成后才安排下一次读取。 */
      async function refresh(): Promise<void> {
        try {
          const items = await testing.conversationRuns(kind, id, lifetime.signal)
          if (lifetime.signal.aborted) return
          const grouped = new Map<string, TestConversationRun[]>()
          for (const item of items) {
            const rows = grouped.get(item.messageId) ?? []
            rows.push(item)
            grouped.set(item.messageId, rows)
          }
          runs.value = grouped
          updated.value = new Date().toLocaleTimeString()
          stale.value = false
        } catch {
          if (!lifetime.signal.aborted) stale.value = true
        } finally {
          if (!lifetime.signal.aborted) {
            timer = setTimeout(refresh, 1600)
          }
        }
      }
      return refresh()
    },
    { immediate: true }
  )
  return { runs, stale, updated }
}
