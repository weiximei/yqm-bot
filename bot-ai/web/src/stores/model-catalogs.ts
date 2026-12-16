/** Bot 与 Agent 共用的模型和思考等级目录。工作台按已启用连接后台批量预读。
 * 命名连接可使用不同网关与凭据，目录按连接隔离，同一连接的所有对话共享结果。
 * 每次只启动一条模型目录查询，应用关闭时取消等待。
 * @example
 * import { useModelCatalogsStore } from '@/stores/model-catalogs'
 * import { AiProvider } from '@/pages/bot/types'
 * const models = useModelCatalogsStore()
 * await models.preload([{ provider: AiProvider.Codex }])
 * const catalog = models.cached({ provider: AiProvider.Codex }, 'gpt-5')
 */
import { feedbackSettings, FeedbackStatus } from '@/services/feedback-model'
import { defineStore } from 'pinia'
import { onScopeDispose, shallowReactive, shallowRef } from 'vue'
import type { AiProvider } from '@/pages/bot/types'
import { readAIProfileCatalog } from '@/services/ai-profiles'
import { retryCLIInspection } from '@/services/cli-inspection'
import { readAICatalog, type AICatalog, type AIOption } from '@/services/workbench-settings'

/** 已保存的模型目录连接身份。 */
export interface ModelCatalogConnection {
  /** 固定 CLI 品牌。 */ provider: AiProvider
  /** 命名连接 UUID，缺省表示固定品牌。 */ connectionId?: string
  /** 命名连接的公开启动配置和默认模型快照，变化时重读目录。 */ configuration?: string
}

/** 目录查询的结算状态。没有记录表示尚未完成。 */
export enum ModelCatalogState {
  /** CLI 已返回目录，空数组也是成功。 */ Ready = 'ready',
  /** 此次查询失败，可从模型菜单重试。 */ Failed = 'failed'
}

/** 查询成功或失败后的显示数据。 */
type ModelCatalogProbe =
  | {
      /** 已确认返回目录。 */ state: ModelCatalogState.Ready
      /** Go 返回的模型及档位。 */ catalog: AICatalog
    }
  | {
      /** 目录探测失败。 */ state: ModelCatalogState.Failed
      /** 可展示的失败原因。 */ message: string
    }

/** 队列中的批量预读或单模型补查。 */
interface CatalogQuery {
  /** 要读取的连接及其最近确认的启动配置。 */ connection: ModelCatalogConnection
  /** 单模型补查的标识，空串表示连接默认模型。 */ model: string
  /** 是否读取全量逐模型档位。 */ allModels: boolean
}

/** 标识固定品牌或命名连接。
 * @param connection 已保存的连接身份。
 * @returns 连接的目录键。
 */
export function modelConnectionKey(connection: ModelCatalogConnection): string {
  return connection.connectionId || connection.provider
}

/** 生成按连接及模型读取的缓存键。
 * @param connection 目录所属的已保存连接。
 * @param model 模型原始标识，空串对应工具默认。
 * @returns 独立于显示名称的稳定键。
 */
export function modelCatalogKey(connection: ModelCatalogConnection, model: string): string {
  return JSON.stringify([modelConnectionKey(connection), model])
}

/** 目录缓存与有界读取队列，隔离同品牌的不同账号和网关。 */
export const useModelCatalogsStore = defineStore('model-catalogs', () => {
  /** 已确认或失败的目录，按连接和模型索引。 */
  const probes = shallowReactive(new Map<string, ModelCatalogProbe>())
  /** 任一启用连接已允许额外调用，供首次使用说明展示。 */
  const feedbackAvailable = shallowRef(false)
  /** 各连接的模型清单，批量加载获得的目录对所有模型共用。 */
  const models = shallowReactive(new Map<string, AIOption[]>())
  /** 待处理任务，键由连接和模型组成，已入队任务可去重。 */
  const queued = shallowReactive(new Map<string, CatalogQuery>())
  /** 当前唯一在途查询，空值为队列空闲。 */
  const active = shallowRef<CatalogQuery>()
  /** 已配置且启用的连接，用于新增预读和停用清理。 */
  let enabled = new Map<string, ModelCatalogConnection>()
  /** 当前在途请求的取消入口。 */
  let inspection: AbortController | undefined

  /** 查找一个已经确认的目录。
   * @param connection 要查看的连接。
   * @param model 当前模型或工具默认。
   * @returns 缓存目录，尚未读取或失败时为空。
   */
  function cached(connection: ModelCatalogConnection, model: string): AICatalog | undefined {
    const result = probes.get(modelCatalogKey(connection, model))
    return result?.state === ModelCatalogState.Ready ? result.catalog : undefined
  }

  /** 判断此连接的整批目录是否正在排队或执行。
   * @param connection 当前要打开的连接。
   * @returns 批量预读是否未结束。
   */
  function preloading(connection: ModelCatalogConnection): boolean {
    const key = modelConnectionKey(connection)
    return (
      (!!active.value?.allModels && modelConnectionKey(active.value.connection) === key) ||
      queued.get(modelCatalogKey(connection, ''))?.allModels === true
    )
  }

  /** 以同一次 CLI 回执同时更新模型列表和已探测的档位。
   * @param query 已完成的请求。
   * @param catalog Go 已验证的实际目录。
   */
  function publish(query: CatalogQuery, catalog: AICatalog): void {
    const { connection, model } = query
    models.set(modelConnectionKey(connection), catalog.models)
    const { modelEfforts, ...base } = catalog
    for (const [id, efforts] of Object.entries(modelEfforts ?? {})) {
      probes.set(modelCatalogKey(connection, id), {
        state: ModelCatalogState.Ready,
        catalog: { ...base, ...efforts }
      })
    }
    probes.set(modelCatalogKey(connection, model), {
      state: ModelCatalogState.Ready,
      catalog: base
    })
  }

  /** 串行启动 CLI 探测，单模型补查优先于尚未开始的后台预读。
   * @returns 队列已处理或已交给当前查询的执行者。
   */
  async function drain(): Promise<void> {
    if (active.value) return
    while (queued.size) {
      const item =
        [...queued].find(([, query]) => !query.allModels) ?? queued.entries().next().value
      if (!item) return
      const [key, query] = item
      const { connection, model, allModels } = query
      active.value = query
      queued.delete(key)
      const controller = new AbortController()
      inspection = controller
      const { signal } = controller
      try {
        const result = await retryCLIInspection(
          () =>
            connection.connectionId
              ? readAIProfileCatalog(connection.connectionId, model, signal, allModels)
              : readAICatalog(connection.provider, model, signal, allModels),
          signal
        )
        if (!signal.aborted) publish(query, result)
        if (!signal.aborted && allModels && !feedbackAvailable.value) {
          const target = connection.connectionId
            ? { connectionId: connection.connectionId }
            : { provider: connection.provider }
          // 旧服务没有表达设置，不能因此清空已加载的主模型目录。
          const view = await feedbackSettings(target, signal).catch(() => undefined)
          if (!signal.aborted && view?.status === FeedbackStatus.Ready)
            feedbackAvailable.value = true
        }
      } catch (error) {
        if (!signal.aborted)
          probes.set(key, {
            state: ModelCatalogState.Failed,
            message: error instanceof Error ? error.message : '无法读取模型目录'
          })
      } finally {
        inspection = undefined
        active.value = undefined
      }
    }
  }

  /** 同步已启用连接，清理停用或启动配置已变更的目录，只预读新增或变化的连接。
   * @param connections Go 已确认的启用连接。
   * @returns 新预读任务已处理或已排队。
   */
  async function preload(connections: readonly ModelCatalogConnection[]): Promise<void> {
    const next = new Map(
      connections.map((connection) => [modelConnectionKey(connection), connection])
    )
    const invalid = new Set<string>()
    for (const [key, previous] of enabled) {
      const current = next.get(key)
      if (
        !current ||
        current.configuration !== previous.configuration ||
        current.provider !== previous.provider
      )
        invalid.add(key)
    }
    for (const key of invalid) models.delete(key)
    for (const key of probes.keys()) {
      const coordinates: unknown = JSON.parse(key)
      if (
        Array.isArray(coordinates) &&
        typeof coordinates[0] === 'string' &&
        invalid.has(coordinates[0])
      )
        probes.delete(key)
    }
    for (const [key, query] of queued) {
      if (invalid.has(modelConnectionKey(query.connection))) queued.delete(key)
    }
    if (active.value && invalid.has(modelConnectionKey(active.value.connection)))
      inspection?.abort()
    for (const [key, connection] of next) {
      const newConnection = !enabled.has(key) || invalid.has(key)
      if (newConnection && (invalid.has(key) || !preloading(connection)))
        queued.set(modelCatalogKey(connection, ''), { connection, model: '', allModels: true })
    }
    enabled = next
    await drain()
  }

  /** 补查未预读成功的当前模型，整批正在进行时复用在途查询。
   * @param selected 浏览器当前选中的连接。
   * @param model 要确认的模型，空串为工具默认。
   * @param retry 为真时允许重试上一次失败。
   * @returns 查询已处理或已交给当前执行者。
   */
  async function ensure(
    selected: ModelCatalogConnection,
    model: string,
    retry = false
  ): Promise<void> {
    const connection = enabled.get(modelConnectionKey(selected)) ?? selected
    const key = modelCatalogKey(connection, model)
    const existing = probes.get(key)
    if (existing && (!retry || existing.state === ModelCatalogState.Ready)) return
    if (
      preloading(connection) ||
      queued.has(key) ||
      (active.value && modelCatalogKey(active.value.connection, active.value.model) === key)
    )
      return
    probes.delete(key)
    queued.set(key, {
      connection,
      model,
      allModels: !model && !models.has(modelConnectionKey(connection))
    })
    await drain()
  }

  /** 工作台关闭后清理未完成的查询。 */
  function stop(): void {
    queued.clear()
    inspection?.abort()
  }

  onScopeDispose(stop)
  return { feedbackAvailable, probes, models, cached, preloading, preload, ensure, stop }
})
