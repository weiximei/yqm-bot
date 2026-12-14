import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { listBots } from '@/services/bots'
import { BotKindFilter, BotProviderFilter, type BotListFilter, type BotView } from '../types'

/**
 * 持有 Go 返回的 Bot 列表和当前窗口的选择，界面可在 Go 确认选择后更新当前窗口。
 * 组件在挂载后调用 reload，卸载时取消在途请求。失败保留上次视图并反馈状态。
 * @returns 当前目录、可见结果、窗口选择、加载状态和查询入口。
 * @example
 * import { onMounted } from 'vue'
 * import { useBotLibrary } from '@/pages/bot/composables/useBotLibrary'
 * const library = useBotLibrary()
 * onMounted(library.reload)
 */
export function useBotLibrary() {
  /** 空视图代表尚未获取目录或库为空。 */
  const view = shallowRef<BotView>({ catalog: [], visibleIds: [], selectedId: '', unreadCount: 0 })
  /** 首次读取或手动重试期间为 true。 */
  const loading = ref(true)
  /** 捕获真实读取失败，空串表示可用。 */
  const loadError = ref('')
  /** 与服务器约定一致的默认筛选输入。 */
  let filter: BotListFilter = {
    query: '',
    unreadOnly: false,
    kind: BotKindFilter.All,
    provider: BotProviderFilter.All
  }
  /** 仅最近一次读取可以更新视图。 */
  let pending: AbortController | undefined
  /** 有界合并连续键入，不积压多次网络请求。 */
  let debounce: ReturnType<typeof setTimeout> | undefined
  /** 卸载后忽略尚未完成的写入所触发的刷新。 */
  let disposed = false

  /** 按稳定身份解析 Go 返回的投影。 */
  const index = computed(() => new Map(view.value.catalog.map((item) => [item.id, item])))
  /** 顺序由服务端负责。 */
  const visible = computed(() => view.value.visibleIds.flatMap((id) => index.value.get(id) ?? []))
  /** 当前窗口选中项，首次加载或原项被删除时采用 Go 保存的默认值。 */
  const selectedId = ref('')
  /** 后台活动刷新目录时保留本窗口的选中项，可在筛选范围之外。 */
  const selected = computed(() => index.value.get(selectedId.value))

  /** 读取当前筛选结果，取消旧请求并反馈失败。
   * @returns 读回目录、请求被替换或错误已反馈后完成。
   */
  async function reload(): Promise<void> {
    if (disposed) return
    clearTimeout(debounce)
    pending?.abort()
    const controller = new AbortController()
    pending = controller
    loading.value = view.value.catalog.length === 0
    loadError.value = ''
    try {
      const result = await listBots(filter, controller.signal)
      if (!controller.signal.aborted) {
        view.value = result
        if (!index.value.has(selectedId.value)) selectedId.value = result.selectedId
      }
    } catch (failure) {
      if (!controller.signal.aborted)
        loadError.value = failure instanceof Error ? failure.message : '无法加载 Bot'
    } finally {
      if (pending === controller) {
        loading.value = false
        pending = undefined
      }
    }
  }

  /** 保存筛选输入，合并输入后提交给 Go。
   * @param value 当前用户输入的筛选组合。
   */
  function applyFilter(value: BotListFilter): void {
    if (disposed) return
    filter = { ...value }
    pending?.abort()
    clearTimeout(debounce)
    debounce = setTimeout(reload, 120)
  }

  onScopeDispose(() => {
    disposed = true
    clearTimeout(debounce)
    pending?.abort()
  })

  return { view, index, visible, selectedId, selected, loading, loadError, reload, applyFilter }
}
