import { computed, onScopeDispose, ref, watch, type Ref } from 'vue'
import {
  checkAIProfile,
  readAIProfiles,
  saveAIProfiles,
  type AIProfile,
  type AIProfileSettings,
  type AITrustChallenge
} from '@/services/ai-profiles'
import { AIDiagnostic, type AIDiagnosticView } from '@/services/workbench-settings'
import { SettingsConnection } from '@/services/conversation-settings'

/** 命名连接编辑中的显式确认操作。 */
export enum ProfileConfirmation {
  /** 提交外部工具前核对程序与参数。 */ Trust = 'trust',
  /** 从草稿移除连接。 */ Remove = 'remove',
  /** 丢弃草稿并读取已保存设置。 */ Reload = 'reload'
}

/** 编辑器当前需要用户确认的动作。 */
export type ProfileDecision =
  | {
      /** 信任本次配置。 */ action: ProfileConfirmation.Trust
      /** Go 绑定本次草稿的挑战。 */ challenge: AITrustChallenge
    }
  | {
      /** 从草稿移除。 */ action: ProfileConfirmation.Remove
      /** 将被移除的连接 ID。 */ id: string
      /** 可核对的连接名。 */ name: string
    }
  | { /** 确认重新读取。 */ action: ProfileConfirmation.Reload }

/** 生成独立编辑副本，避免表单更新同时改变已确认记录。
 * @param settings 当前版本的连接配置。
 * @returns 与原对象隔离的配置及子数组。
 */
function copySettings(settings: AIProfileSettings): AIProfileSettings {
  return {
    ...settings,
    profiles: settings.profiles.map((item) => ({
      ...item,
      args: [...item.args],
      preferences: { ...item.preferences },
      environment: item.environment.map((variable) => ({ ...variable }))
    }))
  }
}

/** 按连接名比较规则忽略头尾空格和大小写。
 * @param value 用户输入或服务返回的展示名称。
 * @returns 用于去重和占用检查的比较值。
 */
function normalizedName(value: string): string {
  return value.trim().toLowerCase()
}

/** 保存整个弹窗生命周期内的连接草稿。切分类或关闭设置暂停只读检查，
 * 编辑内容和凭据输入仅在当前工作台内存保留。
 * @param visible AI 设置分类是否可见。
 * @param onSaved Go 确认配置后刷新目录的入口。
 * @returns 统一列表、编辑草稿及受控操作。
 * @example
 * const profiles = useNamedAIProfiles(aiVisible, refreshDirectory)
 * profiles.edit(id)
 */
export function useNamedAIProfiles(visible: Readonly<Ref<boolean>>, onSaved: () => Promise<void>) {
  /** 最近确认的读回副本。 */
  const saved = ref<AIProfileSettings>()
  /** 正在编辑的整套连接配置。 */
  const draft = ref<AIProfileSettings>()
  /** 当前管理连接的 ID，空值表示未展开。 */
  const selectedId = ref('')
  /** 只读检查快照按连接归属。 */
  const diagnostics = ref<Record<string, AIDiagnosticView>>({})
  /** 进行中的检查身份。 */
  const checking = ref<string[]>([])
  /** 等待 Go 写入。 */
  const saving = ref(false)
  /** 整体读取状态。 */
  const loading = ref(false)
  /** 公开错误和保存回执。 */
  const error = ref('')
  const notice = ref('')
  /** 当前需要显示的确认弹窗。 */
  const decision = ref<ProfileDecision>()
  /** 跨弹窗打开保留写入的生命周期。 */
  const life = new AbortController()
  /** 离开 AI 分类停止只读检查，防止旧请求覆盖新值。 */
  let checks = new AbortController()

  /** 真实表单未提交状态。 */
  const dirty = computed(
    () => !!draft.value && JSON.stringify(draft.value) !== JSON.stringify(saved.value)
  )
  /** 列表显示当前可恢复的草稿。 */
  const profiles = computed(() => draft.value?.profiles ?? saved.value?.profiles ?? [])
  /** 已从 Go 读取配置，且草稿未达到每个工作台 20 条的上限。 */
  const canAdd = computed(() => !!saved.value && !busy.value && profiles.value.length < 20)
  /** 从 Go 读取的品牌占用名按统一比较规则索引。 */
  const reservedNames = computed(() => new Set(saved.value?.reservedNames.map(normalizedName)))
  /** 校验整个草稿，避免未展开连接的重名被保存。 */
  const nameProblems = computed(() => {
    const counts = new Map<string, number>()
    const problems = new Map<string, string>()
    const savedNames = new Map(
      saved.value?.profiles.map((item) => [item.id, normalizedName(item.name)])
    )
    for (const item of profiles.value) {
      const name = normalizedName(item.name)
      counts.set(name, (counts.get(name) ?? 0) + 1)
    }
    for (const item of profiles.value) {
      const name = normalizedName(item.name)
      if (!name) problems.set(item.id, '请输入连接名称。')
      else if (reservedNames.value.has(name) && savedNames.get(item.id) !== name)
        problems.set(item.id, '此名称已由品牌占用，请为连接另取名称。')
      else if ((counts.get(name) ?? 0) > 1) problems.set(item.id, '此连接名称已存在，请另取名称。')
    }
    return problems
  })
  /** 控制保存入口的即时校验状态。 */
  const hasNameProblems = computed(() => nameProblems.value.size > 0)
  /** 当前表单使用草稿中的项目。 */
  const selected = computed(() => draft.value?.profiles.find(({ id }) => id === selectedId.value))
  /** 阻止保存未完成时更改同一份草稿。 */
  const busy = computed(() => loading.value || saving.value)

  /** 为新增草稿选择当前可用的最小正整数编号。
   * @param brand 品牌的连接命名前缀。
   * @returns 可直接编辑的初始名称。
   */
  function suggestName(brand: string): string {
    const used = new Set([
      ...reservedNames.value,
      ...profiles.value.map((item) => normalizedName(item.name))
    ])
    let number = 1
    while (used.has(normalizedName(`${brand} ${number}`))) number++
    return `${brand} ${number}`
  }

  /** 取消旧修订的检查并开启独立批次。 */
  function resetChecks(): void {
    checks.abort()
    checks = new AbortController()
    checking.value = []
  }

  /** 检查一条已保存连接。请求只读已保存配置。
   * @param id 确认存在的连接身份。
   * @returns 本次检查的公开结果，取消时为空。
   */
  async function check(id: string): Promise<AIDiagnosticView | undefined> {
    if (
      checking.value.includes(id) ||
      !saved.value?.profiles.some((item) => item.id === id && item.mode === SettingsConnection.ACP)
    )
      return diagnostics.value[id]
    const signal = checks.signal
    checking.value = [...checking.value, id]
    try {
      const result = await checkAIProfile(id, signal)
      if (!signal.aborted) diagnostics.value[id] = result
      return signal.aborted ? undefined : result
    } catch {
      if (!signal.aborted)
        diagnostics.value[id] = { status: AIDiagnostic.Failed, version: '', checkedAt: '' }
      return undefined
    } finally {
      if (!signal.aborted) checking.value = checking.value.filter((item) => item !== id)
    }
  }

  /** 按最多三条并发检查已保存连接。
   * @returns 当前批次已完成或取消。
   */
  async function checkAll(): Promise<void> {
    if (!visible.value) return
    const current = checks
    const queue = saved.value?.profiles.map(({ id }) => id) ?? []
    /** 从有限队列中领取当前连接。 */
    async function worker(): Promise<void> {
      while (queue.length && !current.signal.aborted) {
        const id = queue.shift()
        if (id) await check(id)
      }
    }
    await Promise.all(Array.from({ length: Math.min(3, queue.length) }, worker))
  }

  /** 读取 Go 的当前快照，保留未保存草稿。
   * @param discard 是否已明确确认丢弃草稿。
   * @returns 读取顺序及列表状态处理结束。
   */
  async function load(discard = false): Promise<void> {
    if (busy.value) return
    loading.value = true
    error.value = ''
    try {
      const result = await readAIProfiles(life.signal)
      if (life.signal.aborted) return
      const preserve = !discard && dirty.value
      if (preserve && result.revision !== draft.value?.revision)
        error.value = '已保存的连接已变更，请重新读取后再保存。'
      if (saved.value?.revision !== result.revision) {
        resetChecks()
        diagnostics.value = {}
      }
      saved.value = result
      if (!preserve && draft.value) draft.value = copySettings(result)
      if (!profiles.value.some((item) => item.id === selectedId.value)) selectedId.value = ''
    } catch (failure) {
      if (!life.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法读取命名连接'
    } finally {
      loading.value = false
    }
    void checkAll()
  }

  /** 打开某条连接或空的命名连接编辑区。
   * @param id 要编辑的已保存或草稿身份。
   */
  function edit(id = ''): void {
    if (!draft.value && saved.value) draft.value = copySettings(saved.value)
    selectedId.value = id || selectedId.value || draft.value?.profiles[0]?.id || ''
  }

  /** 还原已保存快照并清理本次输入。 */
  function discard(): void {
    draft.value = saved.value && copySettings(saved.value)
    decision.value = undefined
    notice.value = ''
    error.value = ''
    if (!profiles.value.some((item) => item.id === selectedId.value)) selectedId.value = ''
  }

  /** 持久化当前草稿，Go 可要求用户确认这次的启动配置。
   * @param token 用户确认的草稿签名。
   * @returns 本次操作及目录更新是否已完成。
   */
  async function save(token?: string): Promise<void> {
    if (!draft.value || busy.value || hasNameProblems.value) return
    const settings = copySettings(draft.value)
    settings.profiles = settings.profiles.map((item) => ({
      ...item,
      args: item.args.filter(Boolean),
      environment: item.environment.map(({ name, stored, value }) =>
        stored && !value ? { name, stored } : { name, stored, value }
      )
    }))
    saving.value = true
    error.value = ''
    notice.value = ''
    try {
      const result = await saveAIProfiles(settings, life.signal, token)
      if (life.signal.aborted) return
      if ('token' in result) {
        if (visible.value) decision.value = { action: ProfileConfirmation.Trust, challenge: result }
        return
      }
      resetChecks()
      diagnostics.value = {}
      saved.value = result
      draft.value = copySettings(result)
      notice.value = '命名连接已保存'
      await onSaved()
      void checkAll()
    } catch (failure) {
      if (!life.signal.aborted)
        error.value = failure instanceof Error ? failure.message : '无法保存命名连接'
    } finally {
      saving.value = false
    }
  }

  /** 提示重读会丢弃草稿，没有未保存内容时直接重读。 */
  function requestReload(): void {
    if (dirty.value) decision.value = { action: ProfileConfirmation.Reload }
    else void load(true)
  }

  /** 第一次移除请求只打开确认弹窗。
   * @param profile 用户指向的连接。
   */
  function requestRemove(profile: AIProfile): void {
    if (!draft.value || profile.id === draft.value.defaultId) return
    decision.value = { action: ProfileConfirmation.Remove, id: profile.id, name: profile.name }
  }

  /** 执行弹窗已确认的操作，移除保留在草稿直到保存。
   * @returns 当前确认已处理。
   */
  async function confirm(): Promise<void> {
    const pending = decision.value
    decision.value = undefined
    if (!pending) return
    if (pending.action === ProfileConfirmation.Trust) await save(pending.challenge.token)
    else if (pending.action === ProfileConfirmation.Reload) await load(true)
    else if (draft.value && draft.value.defaultId !== pending.id) {
      draft.value.profiles = draft.value.profiles.filter((item) => item.id !== pending.id)
      selectedId.value = draft.value.profiles[0]?.id ?? ''
    }
  }

  watch(
    visible,
    (active) => {
      if (active) return load()
      resetChecks()
      decision.value = undefined
    },
    { immediate: true }
  )
  onScopeDispose(() => {
    life.abort()
    checks.abort()
  })

  return {
    saved,
    draft,
    profiles,
    canAdd,
    selected,
    selectedId,
    diagnostics,
    checking,
    busy,
    saving,
    error,
    notice,
    nameProblems,
    hasNameProblems,
    suggestName,
    dirty,
    decision,
    edit,
    discard,
    load,
    save,
    check,
    requestReload,
    requestRemove,
    confirm
  }
}

/** 设置页持有的命名连接编辑契约。 */
export type NamedAIProfilesState = ReturnType<typeof useNamedAIProfiles>
