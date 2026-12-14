import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import type { Ref } from 'vue'
import type { AiProvider } from '@/pages/bot/types'
import {
  AIInstallComponent,
  readAIRelease,
  type AIReleaseView
} from '@/services/workbench-settings'
import {
  readDirectoryRelease,
  type AgentDirectoryEntry,
  type DirectoryAgent,
  type DirectoryMutation
} from '@/services/ai-agent-directory'
import {
  readToolOperation,
  startToolOperation,
  ToolOperationPhase,
  type ToolOperation,
  type ToolOperationTimes
} from '@/services/ai-tool-operations'
import { AIReleasePhase, type AIInspectionStates } from '../types'

/** 当前选中的安装操作，在公共设置的挂载周期内保持。 */
export interface AIReleaseTask {
  /** 由 Go 发行版注册表支持的品牌。 */ provider: AiProvider
  /** 从完整目录发起时，保存该工具的独立目录身份。 */ agent?: AgentDirectoryEntry
  /** 从 Go 恢复时，即使目录还没加载也能定位同一工具。 */ agentId?: DirectoryAgent
  /** 从 Go 恢复的目录名称。 */ name?: string
  /** 固定目录中的官方工具文档。 */ guide?: string
  /** 已确认的 CLI 或适配器版本。 */ version?: string
  /** 后台任务安装范围，确认前以发行视图为准。 */ component?: AIInstallComponent
  /** Go 已受理的任务 ID，确认前为空。 */ operationId?: string
  /** Go 记录的操作日志时间，确认前为空。 */ times?: ToolOperationTimes
  /** Go 已完成发布及可选连接添加结果。 */ result?: DirectoryMutation
  /** 已装工具更新，或者首次安装。 */ update: boolean
  /** 当前查询或安装阶段。 */ phase: AIReleasePhase
  /** 本次授权使用的已核验版本。 */ release?: AIReleaseView
  /** Go 请求失败时的可显示说明。 */ error?: string
  /** 状态查询短暂失败时提示重连，Go 仍持有任务。 */ trackingError?: string
}

/** AI 设置内部共享发行视图，诊断和版本查询各自更新。 */
export type AIReleaseVersions = Partial<Record<AiProvider, AIReleaseView>>

/** 协调 AI 设置的版本查询和安装。诊断完成后按品牌查询版本，最多等于固定品牌数量。
 * 切出设置取消只读查询，已确认的安装随工作台外壳保持，卸载才释放。
 * @param visible AI 设置或环境检测是否可见。
 * @param diagnostics Go 诊断快照。
 * @param refresh 安装发布后重新检查连接的入口。
 * @param monitor 环境检测是否需要发现其他页签发起的安装，省略时仅接续已有任务。
 * @returns 版本清单、任务状态及打开、执行和重试操作。
 * @example
 * const releases = useAIReleases(aiVisible, diagnostics, refreshAI)
 * await releases.review(AiProvider.Codex, true)
 */
export function useAIReleases(
  visible: Readonly<Ref<boolean>>,
  diagnostics: Readonly<Ref<AIInspectionStates>>,
  refresh: () => Promise<void>,
  monitor?: Readonly<Ref<boolean>>
) {
  /** 仅缓存成功查询结果，诊断失败不假定有更新。 */
  const versions = shallowRef<AIReleaseVersions>({})
  /** 保持最近一次打开的确认记录或正在执行的安装。 */
  const task = ref<AIReleaseTask>()
  /** 是否正在提交、等待 Go 空闲或执行已确认的安装。 */
  const installing = computed(
    () =>
      task.value?.phase === AIReleasePhase.Waiting || task.value?.phase === AIReleasePhase.Running
  )
  /** 查询和安装使用不同的取消边界，取消浏览器等待不停止 Go。 */
  const life = new AbortController()
  /** 已经操作或展示过的 Go 任务，避免关闭终态后被重新打开。 */
  let observedOperation = ''
  /** 后台任务状态读取定时器，只有实际存在待处理任务时运行。 */
  let trackingTimer: ReturnType<typeof setTimeout> | undefined
  /** 每个品牌至多保留一次自动版本查询。 */
  const pending = new Map<AiProvider, AbortController>()
  /** 用户进入确认页时直接读取该发行版。 */
  let reviewRequest: AbortController | undefined
  onScopeDispose(() => {
    life.abort()
    clearTimeout(trackingTimer)
    for (const request of pending.values()) request.abort()
    reviewRequest?.abort()
  })

  /** 将 Go 的真实阶段投影到同一安装详情。
   * @param status 从待跟踪的 Go 任务获取的状态。
   * @returns 成功时完成清单复查。
   */
  async function applyOperation(status: ToolOperation): Promise<void> {
    const current = task.value
    const prior =
      current?.provider === status.provider && current.agentId === status.agent
        ? current
        : undefined
    observedOperation = status.id
    const phases = {
      [ToolOperationPhase.Waiting]: AIReleasePhase.Waiting,
      [ToolOperationPhase.Running]: AIReleasePhase.Running,
      [ToolOperationPhase.Done]: AIReleasePhase.Done,
      [ToolOperationPhase.Failed]: AIReleasePhase.Failed
    }
    task.value = {
      operationId: status.id,
      provider: status.provider,
      agent: prior?.agent?.id === status.agent ? prior?.agent : undefined,
      agentId: status.agent,
      name: status.name,
      guide: status.guide ?? prior?.guide,
      version: status.version,
      component: status.component,
      update: status.update,
      release: prior?.release,
      phase: phases[status.phase],
      result: status.result,
      error: status.error,
      times: status.times
    }
    if (status.phase === ToolOperationPhase.Done) {
      if (!status.agent && !status.component && task.value.release)
        versions.value = {
          ...versions.value,
          [status.provider]: { ...task.value.release, managed: status.version }
        }
      await refresh().catch(() => {
        // 发布已经确认。清单和诊断各自提示刷新失败。
      })
    }
  }

  /** 接续 Go 对指定操作的下次读取，重连期间绝不擅自重提安装。
   * @param id 当前已受理的任务身份。
   */
  function scheduleTracking(id: string): void {
    clearTimeout(trackingTimer)
    trackingTimer = setTimeout(async () => {
      if (life.signal.aborted || task.value?.operationId !== id) return
      try {
        const status = await readToolOperation(life.signal)
        if (life.signal.aborted) return
        if (status?.id === id) await applyOperation(status)
        else if (task.value?.operationId === id)
          task.value = {
            ...task.value,
            phase: AIReleasePhase.Failed,
            error: '本地服务已无此任务记录，请重新检查本机版本。'
          }
      } catch {
        if (!life.signal.aborted && task.value?.operationId === id)
          task.value = {
            ...task.value,
            trackingError: '暂时无法读取任务状态，正在重新连接本机服务。'
          }
      }
      if (!life.signal.aborted && installing.value && task.value?.operationId === id)
        scheduleTracking(id)
    }, 1000)
  }

  watch(
    [visible, () => monitor?.value ?? false],
    ([active, observing], _, onCleanup) => {
      if (!active) return
      const controller = new AbortController()
      let timer: ReturnType<typeof setTimeout> | undefined
      onCleanup(() => {
        controller.abort()
        clearTimeout(timer)
      })
      /** 读取其他页签已受理的任务，保护本页尚待确认的选择。
       * @returns 本轮读取和后续调度已结算。
       */
      async function restore(): Promise<void> {
        const prior = task.value
        try {
          if (
            !installing.value &&
            prior?.phase !== AIReleasePhase.Loading &&
            prior?.phase !== AIReleasePhase.Confirm
          ) {
            const status = await readToolOperation(controller.signal)
            if (
              !controller.signal.aborted &&
              task.value === prior &&
              status &&
              (status.id !== observedOperation || (observing && !prior))
            ) {
              await applyOperation(status)
              if (installing.value) scheduleTracking(status.id)
            }
          }
        } catch {
          // 常规清单请求独立显示离线反馈，下一次可见时继续查询。
        } finally {
          if (observing && !controller.signal.aborted) timer = setTimeout(restore, 3000)
        }
      }
      return restore()
    },
    { immediate: true }
  )

  watch([visible, diagnostics], ([active, states], [wasActive, previous]) => {
    if (!active) {
      for (const request of pending.values()) request.abort()
      pending.clear()
      versions.value = {}
      return
    }
    for (const key of Object.keys(states) as AiProvider[]) {
      const diagnostic = states[key]
      if (wasActive && diagnostic === previous?.[key]) continue
      pending.get(key)?.abort()
      if (typeof diagnostic !== 'object' || !diagnostic.version) {
        if (versions.value[key]) versions.value = { ...versions.value, [key]: undefined }
        continue
      }
      const request = new AbortController()
      pending.set(key, request)
      void readAIRelease(key, request.signal)
        .then((release) => {
          if (visible.value && diagnostics.value[key] === diagnostic && !request.signal.aborted)
            versions.value = { ...versions.value, [key]: release }
        })
        .catch(() => {
          // 发行源暂时不可用时继续展示独立的本机诊断。
        })
        .finally(() => {
          if (pending.get(key) === request) pending.delete(key)
        })
    }
  })

  /** 打开确认页，按需读取最新稳定版。正在安装时只允许重开当前任务。
   * @param provider 用户选择的已支持品牌。
   * @param update 入口是否来自已安装工具。
   * @param agent 目录入口对应的 Agent，省略时沿用固定品牌安装。
   * @param agentId 从后台恢复的目录身份，缺省沿用 agent。
   * @returns 确认状态或原因已显示。
   */
  async function review(
    provider: AiProvider,
    update: boolean,
    agent?: AgentDirectoryEntry,
    agentId = agent?.id
  ): Promise<void> {
    if (installing.value) return
    reviewRequest?.abort()
    const controller = new AbortController()
    reviewRequest = controller
    const name =
      agent?.name ?? (agentId && task.value?.agentId === agentId ? task.value.name : undefined)
    const guide =
      agent?.guide ?? (agentId && task.value?.agentId === agentId ? task.value.guide : undefined)
    const next = { provider, agent, agentId, name, guide, update }
    task.value = { ...next, phase: AIReleasePhase.Loading }
    try {
      const release = agentId
        ? await readDirectoryRelease(agentId, controller.signal)
        : await readAIRelease(provider, controller.signal)
      if (controller.signal.aborted) return
      if (!agentId) versions.value = { ...versions.value, [provider]: release }
      task.value = { ...next, release, phase: AIReleasePhase.Confirm }
    } catch (failure) {
      if (!controller.signal.aborted)
        task.value = {
          ...next,
          phase: AIReleasePhase.Failed,
          error: failure instanceof Error ? failure.message : '无法读取发行版本'
        }
    }
  }

  /** 只提交当前已经显示的版本。查询失败时重取版本，仍由用户确认。
   * @returns 安装或版本重试完成。
   */
  async function confirm(): Promise<void> {
    const current = task.value
    if (!current || installing.value) return
    if (current.phase === AIReleasePhase.Failed) {
      await review(current.provider, current.update, current.agent, current.agentId)
      return
    }
    if (
      !current.release ||
      current.phase !== AIReleasePhase.Confirm ||
      current.release.component === AIInstallComponent.Existing
    )
      return
    if (current.update && !current.agentId && current.release.managed === current.release.latest)
      return
    task.value = { ...current, phase: AIReleasePhase.Running }
    try {
      const status = await startToolOperation(
        {
          provider: current.provider,
          agent: current.agentId,
          version: current.release.latest,
          component: current.release.component,
          update: current.update
        },
        life.signal
      )
      if (life.signal.aborted) return
      await applyOperation(status)
      if (installing.value) scheduleTracking(status.id)
    } catch (failure) {
      if (!life.signal.aborted)
        task.value = {
          ...current,
          phase: AIReleasePhase.Failed,
          error: failure instanceof Error ? failure.message : '未能确认本机服务是否收到安装请求'
        }
      return
    }
  }

  /** 返回前取消仅用于确认页的查询，正在安装的任务继续执行。 */
  function leave(): void {
    reviewRequest?.abort()
    if (!installing.value) task.value = undefined
  }

  return { versions, task, installing, review, confirm, leave }
}
