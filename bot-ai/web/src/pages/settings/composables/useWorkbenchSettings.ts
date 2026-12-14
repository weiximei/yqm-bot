import { computed, onScopeDispose, ref, shallowRef, watch, type Ref } from 'vue'
import { AiProvider } from '@/pages/bot/types'
import type { AgentProvider } from '@/services/agent'
import { retryCLIInspection } from '@/services/cli-inspection'
import { SettingsConnection } from '@/services/conversation-settings'
import {
  Effort,
  readAICatalog,
  readAIConnections,
  updateAIConnection,
  type AICatalog,
  type AIConnections,
  type AIConnectionChange,
  checkAI,
  listWorkspaces,
  readAI,
  saveAI,
  saveWorkspace,
  type AIPreferences,
  type AISettings,
  type Workspace
} from '@/services/workbench-settings'
import { AIInspectionState, type AIInspectionStates } from '../types'

/** 设置页的草稿状态。草稿跨分类和工作台保留，由 Go 确认写入后替换版本。
 * 由弹窗实例调用一次。离开 AI 分类取消诊断，卸载时释放所有请求。分类之间分别报告错误。
 * @param aiVisible 当前弹窗的 AI 分类是否可见，用于自动检查已配置连接。
 * @example
 * import { ref } from 'vue'
 * import { useWorkbenchSettings } from '@/pages/settings/composables/useWorkbenchSettings'
 * const aiVisible = ref(true)
 * const state = useWorkbenchSettings(aiVisible)
 * await state.loadAI()
 */
export function useWorkbenchSettings(aiVisible: Readonly<Ref<boolean>>) {
  /** 弹窗组件生命周期的取消信号。 */
  const lifetime = new AbortController()
  onScopeDispose(() => lifetime.abort())
  /** 已确认的启停清单和默认值。 */
  const aiConnections = shallowRef<AIConnections>()
  /** 最近确认写入的动作。 */
  const aiNotice = ref('')
  /** 当前品牌的真实 ACP 目录，尚未成功读取时为空。 */
  const catalog = shallowRef<AICatalog>()
  /** 一个弹窗只等待最后一次 ACP 探测。 */
  const catalogBusy = ref(false)
  /** 目录错误单独显示，启停和切换仍可操作。 */
  const catalogError = ref('')
  /** 目录按品牌和模型缓存，用户可显式重查。 */
  const catalogs = new Map<string, AICatalog>()
  /** 当前目录探测实例，切换品牌或模型时取消旧请求。 */
  let catalogRequest: AbortController | undefined
  /** 最近成功的 AI 服务设置。 */
  const ai = shallowRef<AISettings>()
  /** 可编辑模型副本，通过显式保存提交。 */
  const aiDraft = ref<AIPreferences>()
  /** 正在管理的品牌。 */
  const aiProvider = ref<AgentProvider>(AiProvider.Codex)
  /** 暂存每种品牌的服务修订和未提交草稿。 */
  const aiCache = new Map<AgentProvider, { settings?: AISettings; draft?: AIPreferences }>()
  /** AI 设置是否正在读取或写入。后台登录检查不占用此状态。 */
  const aiBusy = ref(false)
  /** AI 写入失败提示，保留编辑副本。 */
  const aiError = ref('')
  /** 已配置品牌，按固定品牌去重，将并发上限限制在 Go 公开的品牌集合。 */
  const installedProviders = computed(() => [
    ...new Set(
      aiConnections.value?.connections.filter(({ mode }) => mode).map(({ provider }) => provider)
    )
  ])
  /** 各品牌最后一次完成的诊断，按品牌保留，切换编辑目标时仍可展示。 */
  const inspectionResults = shallowRef<AIInspectionStates>({})
  /** 此轮仍在等待 Go 返回的品牌。 */
  const inspectingProviders = shallowRef<readonly AgentProvider[]>([])
  /** 可见性范围内的诊断请求，离开分类后中止。 */
  let inspectionRequest: AbortController | undefined
  /** 检查状态由 Go 回执与这一轮的进度共同决定。 */
  const diagnostics = computed(() => {
    const states = { ...inspectionResults.value }
    for (const provider of inspectingProviders.value) states[provider] = AIInspectionState.Checking
    return states
  })
  /** 只在整轮检查中防止重复点击诊断按钮。 */
  const inspecting = computed(() => inspectingProviders.value.length > 0)
  /** 已保存的空间目录，空数组表示成功读取且尚无空间。 */
  const spaces = ref<Workspace[]>()
  /** 当前实例的编辑副本，含暂未保存的新空间。 */
  const workspaceDrafts = ref<Workspace[]>([])
  /** 用户在弹窗选中的空间 UUID，空串表示未选择。 */
  const selectedId = ref('')
  /** 空间写入或读取期间锁定重复操作。 */
  const workspaceBusy = ref(false)
  /** 空间读取或保存的最新错误。 */
  const workspaceError = ref('')
  /** 当前空间最近一次保存回执的文案。 */
  const workspaceNotice = ref('')
  /** 当前编辑空间，尚未新增或读取时为空。 */
  const selectedSpace = computed(() =>
    workspaceDrafts.value.find((item) => item.id === selectedId.value)
  )
  /** AI 当前草稿与已保存记录的差异。 */
  const aiDirty = computed(
    () =>
      aiDraft.value !== undefined &&
      ai.value !== undefined &&
      (aiDraft.value.model !== ai.value.preferences.model ||
        aiDraft.value.effort !== ai.value.preferences.effort)
  )
  /** 当前空间是否有待保存的编辑。 */
  const workspaceDirty = computed(() => {
    const selected = selectedSpace.value
    if (!selected) return false
    const saved = spaces.value?.find((item) => item.id === selected.id)
    return !saved || saved.name !== selected.name || saved.root !== selected.root
  })

  /** AI 操作共用超时、失败反馈和防重入。
   * @param action 本次服务动作。
   * @returns 请求和状态处理结束。
   */
  async function withAI(action: () => Promise<void>): Promise<void> {
    if (aiBusy.value) return
    aiBusy.value = true
    aiError.value = ''
    aiNotice.value = ''
    try {
      await action()
    } catch (failure) {
      if (!lifetime.signal.aborted)
        aiError.value = failure instanceof Error ? failure.message : 'AI 设置操作失败'
    } finally {
      aiBusy.value = false
    }
  }

  /** 空间操作共用失败和生命周期处理。
   * @param action 本次服务动作。
   * @returns 请求和状态处理结束。
   */
  async function withWorkspace(action: () => Promise<void>): Promise<void> {
    if (workspaceBusy.value) return
    workspaceBusy.value = true
    workspaceError.value = ''
    workspaceNotice.value = ''
    try {
      await action()
    } catch (failure) {
      if (!lifetime.signal.aborted)
        workspaceError.value = failure instanceof Error ? failure.message : '工作空间操作失败'
    } finally {
      workspaceBusy.value = false
    }
  }

  /** 首次进入分类或加载失败后读取 AI 偏好。
   * @returns 本次读操作结束。
   */
  async function loadAI(): Promise<void> {
    await withAI(async () => {
      if (!aiConnections.value) {
        const roster = await readAIConnections(lifetime.signal)
        if (lifetime.signal.aborted) return
        aiConnections.value = roster
        if (roster.defaultProvider) aiProvider.value = roster.defaultProvider
      }
      const result = await readAI(lifetime.signal, aiProvider.value)
      if (lifetime.signal.aborted) return
      ai.value = result
      aiDraft.value = { ...result.preferences }
    })
  }

  /** 切换管理的工具，保留另一个品牌的编辑副本。
   * @param provider 用户明确选择的连接。
   * @returns 首次加载的连接完成。
   */
  async function selectAI(provider: AgentProvider): Promise<void> {
    if (provider === aiProvider.value || aiBusy.value) return
    aiCache.set(aiProvider.value, {
      settings: ai.value,
      draft: aiDraft.value
    })
    aiProvider.value = provider
    const cached = aiCache.get(provider)
    ai.value = cached?.settings
    aiDraft.value = cached?.draft
    aiError.value = ''
    if (!ai.value) await loadAI()
  }

  /** 切换模型后，清除新模型无法使用的未提交等级，缓存结果也遵守同样规则。
   * @param available 当前模型已确认的选项。
   * @param model 查询时的草稿模型 ID，空值代表工具默认。
   */
  function reconcileDraftEffort(available: AICatalog, model: string): void {
    const draft = aiDraft.value
    if (
      draft?.effort &&
      model !== ai.value?.preferences.model &&
      !available.efforts.some((option) => option.value === draft.effort)
    )
      aiDraft.value = { ...draft, effort: Effort.Default }
  }

  /** 读取选定品牌及模型的实际能力，探测额度暂满时短时重试，可随选择取消。
   * @param force 是否忽略已有目录缓存。
   * @returns 最近一次目录查询结束。
   */
  async function loadCatalog(force = false): Promise<void> {
    catalogRequest?.abort()
    catalogRequest = undefined
    catalogBusy.value = false
    catalogError.value = ''
    if (ai.value?.mode !== SettingsConnection.ACP) {
      catalog.value = undefined
      return
    }
    const provider = aiProvider.value
    const model = aiDraft.value?.model ?? ''
    const baseKey = provider + ':'
    const key = baseKey + model
    const cached = catalogs.get(key)
    if (!force && cached) {
      catalog.value = cached
      reconcileDraftEffort(cached, model)
      return
    }
    const controller = new AbortController()
    catalogRequest = controller
    const signal = AbortSignal.any([controller.signal, lifetime.signal])
    catalog.value = catalogs.get(baseKey)
    catalogBusy.value = true
    try {
      const base =
        (!force && catalogs.get(baseKey)) ||
        (await retryCLIInspection(() => readAICatalog(provider, '', signal), signal))
      if (signal.aborted) return
      catalogs.set(baseKey, base)
      catalog.value = base
      if (model && !base.models.some((option) => option.value === model)) {
        catalogError.value = '已保存的模型不在当前目录中，请选择可用模型或恢复工具默认。'
        catalog.value = { models: base.models, efforts: [] }
        return
      }
      const result = model
        ? await retryCLIInspection(() => readAICatalog(provider, model, signal), signal)
        : base
      if (signal.aborted) return
      catalog.value = result
      catalogs.set(key, result)
      reconcileDraftEffort(result, model)
    } catch (failure) {
      if (!signal.aborted)
        catalogError.value = failure instanceof Error ? failure.message : '无法读取模型目录'
    } finally {
      if (catalogRequest === controller) {
        catalogBusy.value = false
        catalogRequest = undefined
      }
    }
  }

  watch([aiProvider, () => ai.value?.mode, () => aiDraft.value?.model], () => loadCatalog())

  /** 离开 AI 分类时停止仍在等待的诊断，保留已完成的结果。 */
  function cancelAIInspection(): void {
    inspectionRequest?.abort()
    inspectionRequest = undefined
    inspectingProviders.value = []
  }

  /** 并行执行固定品牌的只读诊断。每项独立更新，失败不会覆盖其他品牌的结果。
   * @param provider 明确指定的品牌，省略时检查所有已配置连接。
   * @returns 本轮检查完成或已取消。
   */
  async function inspectAIConnections(provider?: AgentProvider): Promise<void> {
    if (!aiVisible.value || inspectionRequest) return
    const brands = provider
      ? installedProviders.value.filter((brand) => brand === provider)
      : installedProviders.value
    if (!brands.length) return
    const controller = new AbortController()
    inspectionRequest = controller
    inspectingProviders.value = brands
    const signal = AbortSignal.any([controller.signal, lifetime.signal])
    try {
      await Promise.all(
        brands.map(async (brand) => {
          const result = await checkAI(signal, brand).catch(() => AIInspectionState.RequestFailed)
          if (signal.aborted) return
          inspectionResults.value = { ...inspectionResults.value, [brand]: result }
          inspectingProviders.value = inspectingProviders.value.filter((item) => item !== brand)
        })
      )
    } finally {
      if (inspectionRequest === controller) cancelAIInspection()
    }
  }

  // 启停和默认工具写入不改变已安装品牌，因此不会重启正在进行的检查。
  watch(
    () => (aiVisible.value ? installedProviders.value.join(',') : ''),
    (brands, _, onCleanup) => {
      if (!brands) return
      onCleanup(cancelAIInspection)
      return inspectAIConnections()
    },
    { immediate: true }
  )

  /** 重新读取清单并检查已添加的工具。
   * @returns 本次连接检查和目录刷新结束。
   */
  async function refreshAI(): Promise<void> {
    if (!ai.value) {
      aiConnections.value = undefined
      await loadAI()
    }
    if (!ai.value) return
    await withAI(async () => {
      const roster = await readAIConnections(lifetime.signal)
      if (lifetime.signal.aborted) return
      aiConnections.value = roster
    })
    if (aiVisible.value) await Promise.all([inspectAIConnections(), loadCatalog(true)])
  }

  /** 立即保存本机连接的明确启停或默认选择，保留模型设置草稿。
   * @param provider 被管理的固定品牌。
   * @param change 本次用户操作。
   * @param followDefault 总览跟随 Go 选定的默认工具，展开区保持正在管理的连接。
   * @returns Go 确认后的更新结束。
   */
  async function changeConnection(
    provider: AgentProvider,
    change: AIConnectionChange,
    followDefault = true
  ): Promise<void> {
    if (aiBusy.value || !aiConnections.value) return
    const current = aiConnections.value
    let saved = false
    await withAI(async () => {
      try {
        const updated = await updateAIConnection(current, provider, change, lifetime.signal)
        if (lifetime.signal.aborted) return
        aiConnections.value = updated
        saved = true
      } catch (failure) {
        if (!lifetime.signal.aborted) {
          const latest = await readAIConnections(lifetime.signal).catch(() => undefined)
          if (latest && !lifetime.signal.aborted) aiConnections.value = latest
        }
        throw failure
      }
    })
    if (!saved) return
    const next = aiConnections.value?.defaultProvider
    if (followDefault && next) await selectAI(next)
    aiNotice.value =
      'makeDefault' in change
        ? '默认 AI 已保存。'
        : change.enabled
          ? '连接已启用。'
          : '连接已停用。'
  }

  /** 保存 AI 设置。发生版本冲突时保留草稿，可用取消重新读取。
   * @returns 本次写操作结束。
   */
  async function commitAI(): Promise<void> {
    const current = ai.value
    const draft = aiDraft.value
    if (!current || !draft || !aiDirty.value) return
    await withAI(async () => {
      const result = await saveAI(current, { ...draft }, lifetime.signal, aiProvider.value)
      if (lifetime.signal.aborted) return
      ai.value = result
      aiDraft.value = { ...result.preferences }
      aiNotice.value = '模型设置已保存。'
    })
  }

  /** 丢弃当前 AI 草稿并重新读取服务设置。失败时仍保留已有服务快照。
   * @returns 重新加载完成。
   */
  async function cancelAI(): Promise<void> {
    if (ai.value) aiDraft.value = { ...ai.value.preferences }
    await loadAI()
  }

  /** 首次进入或读取失败后加载空间，不创建默认磁盘目录。
   * @returns 本次读取结束。
   */
  async function loadSpaces(): Promise<void> {
    await withWorkspace(async () => {
      const result = await listWorkspaces(lifetime.signal)
      if (lifetime.signal.aborted) return
      spaces.value = result
      workspaceDrafts.value = result.map((item) => ({ ...item }))
      selectedId.value = result[0]?.id ?? ''
    })
  }

  /** 更换当前编辑空间，保留之前未保存的副本。
   * @param id 已存在的空间身份。
   */
  function selectSpace(id: string): void {
    selectedId.value = id
    workspaceError.value = ''
    workspaceNotice.value = ''
  }

  /** 准备一个可取消的空间副本，暂时无服务写入。 */
  function createSpace(): void {
    if (!spaces.value || workspaceDrafts.value.length >= 50) return
    const draft = { id: crypto.randomUUID(), version: 0, name: '', root: '' }
    workspaceDrafts.value.push(draft)
    selectSpace(draft.id)
  }

  /** 替换当前编辑内容。
   * @param draft 子区块传回的完整草稿。
   */
  function setWorkspace(draft: Workspace): void {
    workspaceDrafts.value = workspaceDrafts.value.map((item) =>
      item.id === draft.id ? draft : item
    )
  }

  /** 取消当前空间草稿；已保存项从服务恢复最新版本，其余草稿仍保留。
   * @returns 需要读取现存版本时等待查询结束。
   */
  async function cancelWorkspace(): Promise<void> {
    const draft = selectedSpace.value
    if (!draft) return
    if (draft.version === 0) {
      workspaceDrafts.value = workspaceDrafts.value.filter((item) => item.id !== draft.id)
      selectSpace(workspaceDrafts.value[0]?.id ?? '')
      return
    }
    await withWorkspace(async () => {
      const result = await listWorkspaces(lifetime.signal)
      if (lifetime.signal.aborted) return
      spaces.value = result
      const saved = result.find((item) => item.id === draft.id)
      if (saved) setWorkspace({ ...saved })
    })
  }

  /** 保存当前工作空间，成功后采用 Go 返回的 ID、版本与已规范化目录。
   * @returns 本次写操作结束。
   */
  async function commitWorkspace(): Promise<void> {
    const draft = selectedSpace.value
    if (!draft || !spaces.value || !workspaceDirty.value) return
    await withWorkspace(async () => {
      const saved = await saveWorkspace({ ...draft }, lifetime.signal)
      if (lifetime.signal.aborted || !spaces.value) return
      spaces.value = [...spaces.value.filter((item) => item.id !== saved.id), saved]
      setWorkspace({ ...saved })
      workspaceNotice.value = '工作空间已保存。'
    })
  }

  return {
    ai,
    aiProvider,
    aiConnections,
    aiNotice,
    catalog,
    catalogBusy,
    catalogError,
    loadCatalog,
    changeConnection,
    selectAI,
    aiDraft,
    aiBusy,
    aiError,
    aiDirty,
    diagnostics,
    inspecting,
    inspectAIConnections,
    loadAI,
    refreshAI,
    commitAI,
    cancelAI,
    spaces,
    selectedSpace,
    workspaceDrafts,
    workspaceBusy,
    workspaceError,
    workspaceDirty,
    workspaceNotice,
    loadSpaces,
    selectSpace,
    setWorkspace,
    createSpace,
    cancelWorkspace,
    commitWorkspace
  }
}
