import { onScopeDispose, ref, shallowRef } from 'vue'
import type { HistoryPreview } from '@/services/conversation-history'

/** 按排他游标加载某一条会话的预览正文，调用方负责确定会话归属和错误提示。 */
type PreviewLoader = (before: string, signal: AbortSignal) => Promise<HistoryPreview>

/** 两个历史抽屉共用的预览分页。只缓存当前页正文，其他页只留游标。
 * @example
 * import { useHistoryPreviewPages } from '@/composables/useHistoryPreviewPages'
 * import { readHistoryPreview } from '@/services/conversation-history'
 * const history = useHistoryPreviewPages()
 * await history.open((before, signal) => readHistoryPreview(entry.id, signal, before))
 * await history.older()
 */
export function useHistoryPreviewPages() {
  /** 当前页内容，未选会话时为空。 */ const detail = shallowRef<HistoryPreview>()
  /** 较新页面的游标，最后一项对应紧邻的较新页。 */ const newerCursors = shallowRef<string[]>([])
  /** 当前页开始使用的排他游标，空串对应最新页。 */ let cursor = ''
  /** 当前会话的读取函数，返回列表时释放。 */ let loader: PreviewLoader | undefined
  /** 只保留最后一次正文请求。 */ let request: AbortController | undefined
  /** 当前页请求的结果，后台刷新在手动翻页结束后使用新游标。 */ let reading:
    | Promise<boolean>
    | undefined
  /** 首次读取、换页和已有页刷新共用的请求状态。 */ const loading = ref(false)

  /** 读取正文并原子更新当前页和游标。失败恢复原页。
   * @param before 本次要读取的页游标。
   * @param trail 成功后可以返回的较新页游标。
   * @returns 当前请求成功时为 true，取消或替换时为 false。
   * @throws 当前请求的读取失败。
   */
  function load(before: string, trail: string[]): Promise<boolean> {
    if (!loader) return Promise.resolve(false)
    request?.abort()
    const controller = new AbortController()
    request = controller
    loading.value = true
    reading = readPage(loader, before, trail, controller)
    return reading
  }

  /** 读取并替换当前页，已取消时忽略迟到的结果。
   * @param read 当前会话的读取函数。
   * @param before 本次要读取的页游标。
   * @param trail 成功后可以返回的较新页游标。
   * @param controller 当前请求的取消控制器。
   * @returns 当前请求成功时为 true，取消或替换时为 false。
   * @throws 当前请求的读取失败。
   */
  async function readPage(
    read: PreviewLoader,
    before: string,
    trail: string[],
    controller: AbortController
  ): Promise<boolean> {
    try {
      const page = await read(before, controller.signal)
      if (controller.signal.aborted) return false
      cursor = before
      newerCursors.value = trail
      detail.value = page
      return true
    } catch (failure) {
      if (controller.signal.aborted) return false
      throw failure
    } finally {
      if (request === controller) loading.value = false
    }
  }

  /** 打开明确选择的会话，从最新一页开始。
   * @param read 读取该会话正文的函数。
   * @returns 最新页是否成功显示。
   * @throws 当前请求的读取失败。
   */
  function open(read: PreviewLoader): Promise<boolean> {
    loader = read
    return load('', [])
  }

  /** 请求更早页，当前页成功后加入返回路径。
   * @returns 更早页是否成功显示。
   * @throws 当前请求的读取失败。
   */
  function older(): Promise<boolean> {
    const before = detail.value?.nextBefore
    return before && !loading.value
      ? load(before, [...newerCursors.value, cursor])
      : Promise.resolve(false)
  }

  /** 返回最近访问的较新页，读取当前已保存的数据。
   * @returns 较新页是否成功显示。
   * @throws 当前请求的读取失败。
   */
  function newer(): Promise<boolean> {
    const before = newerCursors.value.at(-1)
    return before !== undefined && !loading.value
      ? load(before, newerCursors.value.slice(0, -1))
      : Promise.resolve(false)
  }

  /** 保持页位置，同步当前会话的最新持久化状态。
   * @returns 当前页是否已经刷新。
   * @throws 当前请求的读取失败。
   */
  async function refresh(): Promise<boolean> {
    const owner = loader
    if (loading.value) await reading?.catch(() => false)
    if (owner !== loader || !detail.value || loading.value) return false
    return load(cursor, newerCursors.value)
  }

  /** 关闭预览，取消读取并释放当前页正文。 */
  function reset(): void {
    request?.abort()
    request = undefined
    reading = undefined
    loader = undefined
    cursor = ''
    newerCursors.value = []
    detail.value = undefined
    loading.value = false
  }

  onScopeDispose(reset)
  return { detail, newerCursors, loading, open, older, newer, refresh, reset }
}
