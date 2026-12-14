/** 工作台启动时按品牌预读 CLI 命令。Bot 和 Agent 的新轮次可用最新的完整快照更新缓存。
 * 固定品牌和同品牌命名连接共享目录，外部连接未声明具体品牌时按连接隔离。
 * 全局一次只探测一个目录，关闭工作台时 stop() 取消读取。
 * @example
 * import { useCLICommandsStore } from '@/stores/cli-commands'
 * const commands = useCLICommandsStore()
 * await commands.preloadEnabled()
 * commands.confirmSessionCommands(connection, event.commands)
 */
import { defineStore } from 'pinia'
import { onScopeDispose, ref, shallowReactive, shallowRef } from 'vue'
import { AiProvider } from '@/pages/bot/types'
import { readAIProfiles, type AIProfileSettings } from '@/services/ai-profiles'
import { SettingsConnection } from '@/services/conversation-settings'
import {
  readCLICommands,
  type NativeCommand,
  type NativeCommandConnection
} from '@/services/native-conversation'
import { readAIConnections, type AIConnections } from '@/services/workbench-settings'
import { useModelCatalogsStore } from './model-catalogs'

/** 生成 CLI 品牌目录地址。外部类型可容纳不同 CLI，仅在已知品牌时共享目录。
 * @param connection Go 已确认的品牌和连接。
 * @returns 固定品牌或独立外部连接的目录键。
 */
export function cliCommandKey(connection: NativeCommandConnection): string {
  return connection.provider === AiProvider.External
    ? connection.provider + '/' + (connection.connectionId ?? '')
    : connection.provider
}

/** 比对两份 CLI 快照的成员、顺序和展示文字。内容相同时保留原数组，避免刷新列表。
 * @param previous 最近一次确认的完整目录，未取得目录时为空。
 * @param incoming 当前 CLI 返回的完整目录，空数组表示清空。
 * @returns 应继续使用的目录引用。
 */
export function reconcileCLICommands(
  previous: readonly NativeCommand[] | undefined,
  incoming: readonly NativeCommand[]
): readonly NativeCommand[] {
  if (
    previous?.length === incoming.length &&
    previous.every(
      (command, index) =>
        command.name === incoming[index].name &&
        (command.description ?? '') === (incoming[index].description ?? '') &&
        (command.hint ?? '') === (incoming[index].hint ?? '')
    )
  )
    return previous
  return incoming
}

/** 品牌预读状态和已确认的连接清单，由所有聊天输入框共享。 */
export const useCLICommandsStore = defineStore('cli-commands', () => {
  /** 复用同一份启用清单启动全局模型及档位预读。 */
  const modelCatalogs = useModelCatalogsStore()
  /** 按品牌保存的最新成功目录，空数组表示当前 CLI 暂未公布命令。 */
  const catalogs = shallowReactive(new Map<string, readonly NativeCommand[]>())
  /** 品牌目录读取失败时的公开提示。 */
  const failures = shallowReactive(new Map<string, string>())
  /** 需要预读的品牌队列，按启用顺序一项一项执行。 */
  const queued = shallowReactive(new Set<string>())
  /** 正在读取目录的品牌键，空值表示没有在途探测。 */
  const active = shallowRef<string>()
  /** 启动时是否仍在确认已启用的连接清单。 */
  const discovering = ref(false)
  /** 各品牌可用于读取命令的启用连接，固定连接优先。 */
  let targets = new Map<string, NativeCommandConnection[]>()
  /** 最近一次确认的固定品牌配置，尚未拿到清单时为空。 */
  let fixedSettings: AIConnections | undefined
  /** 最近一次确认的命名连接配置，尚未拿到清单时为空。 */
  let namedSettings: AIProfileSettings | undefined
  /** 当前品牌探测的取消入口。 */
  let inspection: AbortController | undefined
  /** 工作台启动时读取连接清单的取消入口。 */
  let inventory: AbortController | undefined

  /** 判断目录是否等待启动清单或已排队。
   * @param key 当前品牌目录键。
   * @returns 是否有预计将返回的目录。
   */
  function loading(key: string): boolean {
    return discovering.value || active.value === key || queued.has(key)
  }

  /** 按内容更新目录，清除同一品牌最近一次探测的错误。
   * @param key 已确认连接的目录键。
   * @param commands Go 校验后的完整目录。
   * @returns 缓存中继续使用的目录引用。
   */
  function publish(key: string, commands: readonly NativeCommand[]): readonly NativeCommand[] {
    const previous = catalogs.get(key)
    const next = reconcileCLICommands(previous, commands)
    if (next !== previous) catalogs.set(key, next)
    failures.delete(key)
    return next
  }

  /** 接收新轮次的完整命令快照，避免较晚完成的临时探测覆盖它。
   * @param connection 发送轮次时确认的 CLI 连接。
   * @param commands 本次会话上报的完整目录。
   * @returns 该会话可使用的快照，与共享目录相同时复用其引用。
   */
  function confirmSessionCommands(
    connection: NativeCommandConnection,
    commands: readonly NativeCommand[]
  ): readonly NativeCommand[] {
    const key = cliCommandKey(connection)
    const known = connection.connectionId ? namedSettings : fixedSettings
    if (
      known &&
      !targets
        .get(key)
        ?.some((item) => (item.connectionId || '') === (connection.connectionId || ''))
    )
      return commands
    const next = publish(key, commands)
    queued.delete(key)
    if (active.value === key) inspection?.abort()
    return next
  }

  /** 在同品牌启用连接中尝试有效目录。一条连接探测失败时尝试同品牌下一条。
   * @param key 当前品牌目录键。
   * @param signal 当前探测的生命周期。
   * @returns 目录已保存或可用连接已尝试完毕。
   */
  async function inspect(key: string, signal: AbortSignal): Promise<void> {
    const tried = new Set<string | undefined>()
    let failure = ''
    while (!signal.aborted) {
      const connection = targets.get(key)?.find((item) => !tried.has(item.connectionId))
      if (!connection) break
      tried.add(connection.connectionId)
      try {
        const commands = await readCLICommands(connection, signal)
        if (signal.aborted) return
        if (!targets.get(key)?.some((item) => item.connectionId === connection.connectionId))
          continue
        publish(key, commands)
        return
      } catch (error) {
        failure = error instanceof Error ? error.message : 'CLI 命令读取失败'
      }
    }
    if (!signal.aborted && targets.has(key) && failure) failures.set(key, failure)
  }

  /** 串行探测品牌。排队期间连接清单变化时，执行者读取最新候选。
   * @returns 队列清空或已由当前执行者处理。
   */
  async function drain(): Promise<void> {
    if (active.value) return
    for (const key of queued) {
      queued.delete(key)
      const controller = new AbortController()
      inspection = controller
      active.value = key
      try {
        await inspect(key, controller.signal)
      } finally {
        inspection = undefined
        active.value = undefined
      }
    }
  }

  /** 接收 Go 确认过的启用清单，按品牌去重，补查新启用且还没有目录的品牌。
   * @param brands 固定品牌快照，省略时保留上次的固定品牌配置。
   * @param profiles 命名连接快照，省略时保留上次的命名连接配置。
   * @returns 目录读取完成或已交给当前执行者。
   */
  async function confirmEnabled(
    brands?: AIConnections,
    profiles?: AIProfileSettings
  ): Promise<void> {
    if (brands && brands.version >= (fixedSettings?.version ?? 0)) fixedSettings = brands
    if (profiles && profiles.revision >= (namedSettings?.revision ?? 0)) namedSettings = profiles

    const fixed =
      fixedSettings?.connections.filter(
        (item) => item.enabled && item.mode === SettingsConnection.ACP
      ) ?? []
    const first = fixedSettings?.defaultProvider
    fixed.sort((left, right) => Number(right.provider === first) - Number(left.provider === first))
    const named =
      namedSettings?.profiles
        .filter((item) => item.enabled && item.mode === SettingsConnection.ACP)
        .map(({ provider, id, command, args, environment, preferences }) => ({
          provider,
          connectionId: id,
          configuration: JSON.stringify([command, args, environment, preferences.model])
        })) ?? []
    const next = new Map<string, NativeCommandConnection[]>()
    for (const connection of [...fixed, ...named]) {
      const key = cliCommandKey(connection)
      const entries = next.get(key)
      if (entries) entries.push(connection)
      else next.set(key, [connection])
    }

    const previous = targets
    targets = next
    for (const key of previous.keys()) {
      if (next.has(key)) continue
      catalogs.delete(key)
      failures.delete(key)
      queued.delete(key)
      if (active.value === key) inspection?.abort()
    }
    for (const [key, candidates] of next) {
      if (catalogs.has(key) || queued.has(key)) continue
      if (active.value === key && !inspection?.signal.aborted) continue
      const alreadyEnabled = previous.get(key)
      const hasNewConnection = candidates.some(
        (candidate) => !alreadyEnabled?.some((item) => item.connectionId === candidate.connectionId)
      )
      if (hasNewConnection) {
        failures.delete(key)
        queued.add(key)
      }
    }
    await Promise.all([drain(), modelCatalogs.preload([...fixed, ...named])])
  }

  /** 工作台启动时读取已启用的模板与命名连接，同品牌只预读一个成功目录。
   * @returns 清单读取完成，且目录查询已处理或交给当前执行者。
   */
  async function preloadEnabled(): Promise<void> {
    inventory?.abort()
    const controller = new AbortController()
    inventory = controller
    discovering.value = true
    const [brands, profiles] = await Promise.allSettled([
      readAIConnections(controller.signal),
      readAIProfiles(controller.signal)
    ])
    if (controller.signal.aborted) return
    inventory = undefined
    discovering.value = false
    await confirmEnabled(
      brands.status === 'fulfilled' &&
        (!fixedSettings || brands.value.version > fixedSettings.version)
        ? brands.value
        : undefined,
      profiles.status === 'fulfilled' &&
        (!namedSettings || profiles.value.revision > namedSettings.revision)
        ? profiles.value
        : undefined
    )
  }

  /** 关闭工作台时取消清单与目录读取，并释放等待队列。 */
  function stop(): void {
    inventory?.abort()
    inventory = undefined
    discovering.value = false
    queued.clear()
    inspection?.abort()
    modelCatalogs.stop()
  }

  onScopeDispose(stop)
  return {
    catalogs,
    failures,
    loading,
    preloadEnabled,
    confirmEnabled,
    confirmSessionCommands,
    stop
  }
})
