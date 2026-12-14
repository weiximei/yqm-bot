import { computed, onScopeDispose, ref, watch, type Ref } from 'vue'
import {
  addDirectoryAgent,
  readAgentDirectory,
  readDirectoryRelease,
  type AgentDirectoryEntry
} from '@/services/ai-agent-directory'
import type { AIDiagnosticView, AIReleaseView } from '@/services/workbench-settings'

/** 各目录身份最近一次成功查询的诊断结果。 */
export type DirectoryChecks = Partial<Record<AgentDirectoryEntry['id'], AIDiagnosticView>>

/** 有可比较本机版本的目录发行信息。 */
export type DirectoryUpdates = Partial<Record<AgentDirectoryEntry['id'], AIReleaseView>>

/** 读取 Go 的本机目录并处理明确添加。离开 AI 分类取消读取，已确认的保存等待 Go 返回。
 * @param visible AI 分类是否可见。
 * @returns 目录、区块反馈、刷新与添加方法。
 * @example
 * const { entries, refresh } = useAgentDirectory(aiVisible)
 * await refresh()
 */
export function useAgentDirectory(visible: Readonly<Ref<boolean>>) {
  /** Go 最近一次成功返回的目录，含已保存连接身份。 */
  const entries = ref<AgentDirectoryEntry[]>([])
  /** 已添加工具的官方版本关系，查询失败时为空。 */
  const updates = ref<DirectoryUpdates>({})
  /** 加载或添加失败的可见原因。 */
  const error = ref('')
  /** 是否正在等待本机目录。 */
  const loading = ref(false)
  /** 单次明确添加的待保存状态。 */
  const adding = ref(false)
  /** 控制区块按钮的统一繁忙状态。 */
  const busy = computed(() => loading.value || adding.value)
  /** 随设置宿主卸载清理未结束的添加。 */
  const life = new AbortController()
  /** 只读请求可随列表刷新替换。 */
  let query: AbortController | undefined

  /** 在一个有界队列中检查目录工具可比较的版本。
   * @param agents 本次目录快照。
   * @param signal 目录刷新或退出时取消。
   * @returns 当前批次的已添加工具均已处理。
   */
  async function inspect(agents: AgentDirectoryEntry[], signal: AbortSignal): Promise<void> {
    const queue = agents.filter((agent) => !!agent.profileId && !agent.builtIn)
    updates.value = {}
    /** 依次执行单个工作项，限制外部进程和发行源查询数量。
     * @returns 该队列处理到末尾或收到取消信号。
     */
    async function worker(): Promise<void> {
      while (!signal.aborted) {
        const agent = queue.shift()
        if (!agent) return
        if (!agent.version) continue
        try {
          const release = await readDirectoryRelease(agent.id, signal)
          if (!signal.aborted) updates.value[agent.id] = release
        } catch {
          // 发行源失败不影响独立的本机安装及连接状态。
        }
      }
    }
    await Promise.all(Array.from({ length: Math.min(3, queue.length) }, worker))
  }

  /** 重新读取本机目录，保留上次成功的结果直到回读完成。
   * @returns 本次目录查询已结束。
   */
  async function refresh(): Promise<void> {
    if (!visible.value || life.signal.aborted) return
    query?.abort()
    const controller = new AbortController()
    query = controller
    loading.value = true
    error.value = ''
    try {
      const result = await readAgentDirectory(controller.signal)
      if (!controller.signal.aborted) {
        entries.value = result
        void inspect(result, controller.signal)
      }
    } catch (failure) {
      if (!controller.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法读取 Agent 目录'
    } finally {
      if (query === controller) loading.value = false
    }
  }

  /** 请求 Go 添加已安装工具，回读成功后展示管理入口。
   * @param agent 用户选择的现有目录项。
   * @returns 已保存的连接身份，失败时为空。
   */
  async function add(agent: AgentDirectoryEntry): Promise<string> {
    if (busy.value || !agent.canAdd) return ''
    adding.value = true
    error.value = ''
    try {
      const result = await addDirectoryAgent(agent.id, life.signal)
      await refresh()
      return result.profileId
    } catch (failure) {
      if (!life.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法添加 Agent'
      return ''
    } finally {
      adding.value = false
    }
  }

  watch(
    visible,
    (active) => {
      if (active) return refresh()
      query?.abort()
      loading.value = false
    },
    { immediate: true }
  )
  onScopeDispose(() => {
    life.abort()
    query?.abort()
  })
  return { entries, updates, error, busy, refresh, add }
}
