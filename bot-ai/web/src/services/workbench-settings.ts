/** Go 公共设置同源 API。Web 管理草稿，服务端负责校验、连接检查和 SQLite 保存。
 * @example
 * import { readAI, saveAI, listWorkspaces } from '@/services/workbench-settings'
 * const current = await readAI(signal)
 * await saveAI(current, { ...current.preferences, model: '' }, signal)
 * const workspaces = await listWorkspaces(signal)
 */
import { AiProvider } from '@/pages/bot/types'
import { SettingsConnection } from './conversation-settings'
import { Method, object, request } from './local-request'

/** 内置 CLI 常用档位，供连接尚未保存时选择初始偏好；已连接的能力来自目录。 */
export enum Effort {
  /** 工具或模型默认。 */ Default = '',
  /** 低。 */ Low = 'low',
  /** 中。 */ Medium = 'medium',
  /** 高。 */ High = 'high',
  /** 超高。 */ XHigh = 'xhigh',
  /** 无显式推理。 */ None = 'none',
  /** 最小。 */ Minimal = 'minimal',
  /** 最大。 */ Max = 'max',
  /** 极高。 */ Ultra = 'ultra'
}

/** 连接状态检查的公开结果。 */
export enum AIDiagnostic {
  /** 当前尚未检查。 */ Pending = '',
  /** Go 没有可用连接配置。 */ Unavailable = 'unavailable',
  /** 所需程序尚未安装或启动路径不存在。 */ Missing = 'missing',
  /** 已读取 HTTP 配置。 */ Configured = 'configured',
  /** CLI 确认已登录。 */ Authenticated = 'authenticated',
  /** CLI 明确报告未登录。 */ SignedOut = 'signed-out',
  /** 工具未确认登录。 */ Failed = 'check-failed'
}

/** Go 返回的公开检查快照，不含原始程序输出。 */
export interface AIDiagnosticView {
  /** 工具诊断终态。 */ status: AIDiagnostic
  /** 工具版本，无法确认时为空字符串。 */ version: string
  /** Go 完成检查的 RFC 3339 时间。 */ checkedAt: string
}

/** 本机探测确认的处理范围，旧服务省略该值时走完整安装。 */
export enum AIInstallComponent {
  /** 复用 CLI，只准备适配器及所需运行时。 */ Adapter = 'adapter',
  /** 复用现有程序入口，只补齐运行时。 */ Runtime = 'runtime',
  /** 本机已有可用入口，可直接使用。 */ Existing = 'existing'
}

/** 当前平台的安装范围和本地版本。 */
export interface AIReleaseView {
  /** 待安装组件的稳定版本，已有入口时为空。 */ latest: string
  /** 当前运行配置确认的工具版本，未知时为空。 */ installed: string
  /** 当前版本是否落后于稳定版。 */ updateAvailable: boolean
  /** 由工作台安装的版本，从未安装时为空。 */ managed: string
  /** 待处理组件，省略时表示完整安装。 */ component?: AIInstallComponent
}

/** 可保存在连接配置或由对话发送覆盖的模型选项。 */
export interface AIPreferences {
  /** 模型 ID，空串沿用服务启动配置。 */ model: string
  /** CLI 原始档位标识，空串使用工具默认。 */ effort: string
}

/** Go 返回的连接偏好和版本。 */
export interface AISettings {
  /** 服务实际启动的接入方式。 */ mode: SettingsConnection
  /** 启动配置中的默认模型，空串代表工具默认。 */ defaultModel: string
  /** 设置修订，未保存时为 0。 */ version: number
  /** 当前保存的选项。 */ preferences: AIPreferences
}

/** 服务配置中的一个本机工具。 */
export interface AIConnection {
  /** 固定工具品牌。 */ provider: AiProvider
  /** ACP、HTTP 或未配置。 */ mode: SettingsConnection
  /** 连接存在且用户已启用。 */ enabled: boolean
}

/** Go 保存的连接状态及默认工具。 */
export interface AIConnections {
  /** 可使用的默认工具，暂无启用工具时为空串。 */ defaultProvider: AiProvider | ''
  /** 用于检测其他窗口更新的修订。 */ version: number
  /** 各个固定品牌的配置状态。 */ connections: AIConnection[]
}

/** 用户的一次明确连接设置变更。 */
export type AIConnectionChange = { enabled: boolean } | { makeDefault: true }

/** 适配器真实返回的公开选项。 */
export interface AIOption {
  /** 保存时传递给适配器的值。 */ value: string
  /** 适配器提供的显示名称。 */ label: string
}

/** Go 返回的模型目录来源，避免把配置或别名当成已授权能力。 */
export enum AIModelSource {
  /** 已选工具公开选项。 */ Tool = 'tool',
  /** 本机连接或网关模型配置。 */ Configuration = 'configuration',
  /** 供应商别名，实际权限待验证。 */ Aliases = 'aliases'
}

/** 当前工具公开的模型以及指定模型对应的思考等级。 */
export interface AICatalog {
  /** 目录来源，不公开时为空。 */ source?: AIModelSource
  /** ACP 显式报告的模型，暂不支持时为空数组。 */ models: AIOption[]
  /** 当前模型公开的等级，暂不支持时为空数组。 */ efforts: AIOption[]
  /** CLI 探测当前模型时使用的档位，未公开时省略。 */ currentEffort?: string
  /** 批量探测确认的逐模型档位，缺少模型表示本次未确认。 */ modelEfforts?: Record<
    string,
    AIModelEfforts
  >
}

/** 某个模型真实公开的思考档位，可为空。 */
export interface AIModelEfforts {
  /** CLI 确认的等级和显示标签。 */ efforts: AIOption[]
  /** 当前值仍在目录时提供原始标识。 */ currentEffort?: string
}

/** 已保存空间或带临时 UUID 的新增表单。 */
export interface Workspace {
  /** 稳定本机 UUID。 */ id: string
  /** 版本，首次提交使用 0。 */ version: number
  /** 名称，最多 40 个 UTF-16 单元。 */ name: string
  /** 当前机器的绝对目录。 */ root: string
  /** Go 为独立工作区保存的任务身份。 */ worktree?: WorkspaceWorktree
}

/** 已登记的独立任务关联到原项目及创建时的基准。 */
export interface WorkspaceWorktree {
  /** 原登记项目。 */ projectId: string
  /** 独立分支名。 */ branch: string
  /** 创建时的完整提交。 */ base: string
}

/** 可在页内选择器中进入的一条直接子目录。 */
export interface WorkspaceDirectoryEntry {
  /** 界面显示的目录名。 */ name: string
  /** Go 生成的本机绝对路径。 */ path: string
}

/** Go 一次读取的一层目录，选择完成前不写入工作空间注册表。 */
export interface WorkspaceDirectory {
  /** 当前目录规范化后的绝对路径。 */ path: string
  /** 上一级绝对路径，卷根目录为空串。 */ parent: string
  /** 本次显示的直接子目录，空目录时为空数组。 */ directories: WorkspaceDirectoryEntry[]
  /** Windows 本机盘符的绝对根路径，其他平台为空数组。 */ volumes: string[]
  /** 当前层只展示部分结果时为 true。 */ truncated: boolean
}

/** Go 正在使用已登记目录或重叠目录的模型轮次数。 */
export interface WorkspaceActivity {
  /** Bot 活动数，0 表示没有活动。 */ bot: number
  /** Agent 活动数，0 表示没有活动。 */ agent: number
}

/** 当前 Go 设置接口前缀。 */
const path = '/api/v1/settings'

/** 只核对档位标识的传输格式，实际可选值以 CLI 目录为准。
 * @param value Go 返回的档位标识，默认值为空串。
 * @returns 是否可作为档位的原始标识。
 */
export function isEffort(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    (value === Effort.Default ||
      (value.trim().length > 0 &&
        !/\p{Cc}/u.test(value) &&
        new TextEncoder().encode(value).length <= 160))
  )
}

/** 校验 Go 返回的工具配置品牌。
 * @param value 未解析的协议值。
 * @returns 是否为工作台支持的固定工具。
 */
export function isConnectionProvider(value: unknown): value is AiProvider {
  return Object.values(AiProvider).some((provider) => value === provider)
}

/** 校验传输中的连接清单及版本。
 * @param raw Go 的响应对象。
 * @returns 可用于展示和管理的配置快照。
 * @throws 连接清单格式无效。
 */
function decodeConnections(raw: unknown): AIConnections {
  const data = object(raw)
  if (
    !data ||
    typeof data.version !== 'number' ||
    !Number.isSafeInteger(data.version) ||
    data.version < 0 ||
    (data.defaultProvider !== '' && !isConnectionProvider(data.defaultProvider)) ||
    !Array.isArray(data.connections)
  )
    throw new Error('AI 连接列表响应无效')
  const connections = data.connections.map((item: unknown): AIConnection => {
    const entry = object(item)
    const mode = Object.values(SettingsConnection).find((value) => value === entry?.mode)
    if (
      !entry ||
      !isConnectionProvider(entry.provider) ||
      mode === undefined ||
      typeof entry.enabled !== 'boolean'
    )
      throw new Error('AI 连接状态无效')
    return { provider: entry.provider, mode, enabled: entry.enabled }
  })
  return { connections, version: data.version, defaultProvider: data.defaultProvider }
}

/** 解码适配器返回的单组可选项。
 * @param raw Go 的模型或等级数组。
 * @returns 公开的选项值和名称。
 * @throws 目录格式无效。
 */
function decodeAIOptions(raw: unknown): AIOption[] {
  if (!Array.isArray(raw)) throw new Error('CLI 目录响应无效')
  return raw.map((item: unknown) => {
    const option = object(item)
    if (
      !option ||
      typeof option.value !== 'string' ||
      !option.value ||
      (option.label !== undefined && typeof option.label !== 'string')
    )
      throw new Error('CLI 模型或等级选项无效')
    return { value: option.value, label: option.label?.trim() ? option.label : option.value }
  })
}

/** 读取真实连接和新建对话默认工具。
 * @param signal 调用方生命周期。
 * @returns 已配置、启用和默认状态。
 * @throws 网络或响应格式错误。
 */
export async function readAIConnections(signal: AbortSignal): Promise<AIConnections> {
  return decodeConnections(await request(path + '/ai/connections', Method.Get, signal))
}

/** 保存一个工具的启停或默认状态。
 * @param current 已读取的连接清单。
 * @param provider 需要处理的品牌。
 * @param change 用户选择的一次操作。
 * @param signal 调用方生命周期。
 * @returns Go 确认后的连接清单。
 * @throws 版本冲突、请求或响应编解码失败。
 */
export async function updateAIConnection(
  current: AIConnections,
  provider: AiProvider,
  change: AIConnectionChange,
  signal: AbortSignal
): Promise<AIConnections> {
  return decodeConnections(
    await request(path + '/ai/connections', Method.Put, signal, {
      version: current.version,
      provider,
      ...change
    })
  )
}

/** 请求真实的 ACP 模型和等级目录。此操作建立临时会话，允许较长的握手预算。
 * @param provider 当前编辑的本机品牌。
 * @param model 指定模型，空串使用连接默认。
 * @param signal 此次探测的取消信号。
 * @param allModels 是否同批读取逐模型档位，默认只读指定模型。
 * @returns 经过校验的真实可选值。
 * @throws 探测、校验或响应失败。
 */
export async function readAICatalog(
  provider: AiProvider,
  model: string,
  signal: AbortSignal,
  allModels = false
): Promise<AICatalog> {
  return decodeAICatalog(
    await request(
      path + '/ai/catalog?provider=' + provider,
      Method.Post,
      signal,
      { model, allModels },
      50000
    )
  )
}

/** 读取 Go 已确认的模型、思考等级与来源。
 * @param raw 未验证的接口响应。
 * @returns 可展示的目录。
 */
export function decodeAICatalog(raw: unknown): AICatalog {
  const data = object(raw)
  const rawModelEfforts = object(data?.modelEfforts)
  return {
    models: decodeAIOptions(data?.models),
    ...decodeModelEfforts(data),
    modelEfforts:
      rawModelEfforts &&
      Object.fromEntries(
        Object.entries(rawModelEfforts).map(([model, value]) => [
          model,
          decodeModelEfforts(object(value))
        ])
      ),
    source: Object.values(AIModelSource).find((source) => source === data?.source)
  }
}

/** 核对模型档位及当前值。
 * @param raw Go 返回的模型档位对象。
 * @returns 可用于选择的档位。
 * @throws 档位列表结构不符合契约。
 */
function decodeModelEfforts(raw: Record<string, unknown> | undefined): AIModelEfforts {
  const efforts = decodeAIOptions(raw?.efforts).filter((option) => isEffort(option.value))
  return {
    efforts,
    currentEffort: efforts.find((option) => option.value === raw?.currentEffort)?.value
  }
}

/** 把未知 JSON 校验成可编辑的 AI 设置。
 * @param raw Go 响应。
 * @returns 完整连接偏好。
 * @throws 结构或语义无效。
 */
function decodeAI(raw: unknown): AISettings {
  const data = object(raw)
  const preferences = object(data?.preferences)
  if (
    !data ||
    typeof data.version !== 'number' ||
    !Number.isSafeInteger(data.version) ||
    data.version < 0 ||
    typeof data.defaultModel !== 'string' ||
    !Object.values(SettingsConnection).some((mode) => mode === data.mode) ||
    !preferences ||
    typeof preferences.model !== 'string' ||
    !isEffort(preferences.effort)
  ) {
    throw new Error('AI 设置响应无效')
  }
  return {
    mode: data.mode as SettingsConnection,
    defaultModel: data.defaultModel,
    version: data.version,
    preferences: { model: preferences.model, effort: preferences.effort }
  }
}

/** 校验目录响应，防止遗失空间身份。
 * @param raw 未知 JSON。
 * @returns Go 保存的空间。
 * @throws 结构无效。
 */
export function decodeWorkspace(raw: unknown): Workspace {
  const value = object(raw)
  if (
    typeof value?.id !== 'string' ||
    typeof value.name !== 'string' ||
    typeof value.root !== 'string' ||
    typeof value.version !== 'number' ||
    !Number.isSafeInteger(value.version) ||
    value.version < 1
  )
    throw new Error('工作空间响应无效')
  const worktree = object(value.worktree)
  if (
    value.worktree !== undefined &&
    (typeof worktree?.projectId !== 'string' ||
      typeof worktree.branch !== 'string' ||
      typeof worktree.base !== 'string')
  )
    throw new Error('独立工作区响应无效')
  return {
    id: value.id,
    name: value.name,
    root: value.root,
    version: value.version,
    worktree:
      typeof worktree?.projectId === 'string' &&
      typeof worktree.branch === 'string' &&
      typeof worktree.base === 'string'
        ? { projectId: worktree.projectId, branch: worktree.branch, base: worktree.base }
        : undefined
  }
}

/** 读取当前 AI 偏好，不调用外部工具。
 * @param signal 调用生命周期。
 * @param provider 要读取的工具品牌，默认 Codex。
 * @returns Go 当前设置。
 * @throws 读取或响应校验失败。
 */
export async function readAI(
  signal: AbortSignal,
  provider = AiProvider.Codex
): Promise<AISettings> {
  return decodeAI(await request(path + '/ai?provider=' + provider, Method.Get, signal))
}

/** 保存当前连接的完整模型偏好。
 * @param current 用于版本比对的服务快照。
 * @param preferences 要保存的选项。
 * @param signal 调用生命周期。
 * @param provider 要保存的工具品牌，默认 Codex。
 * @returns 保存后的设置。
 * @throws 连接或版本变化、业务验证失败、连接失败。
 */
export async function saveAI(
  current: AISettings,
  preferences: AIPreferences,
  signal: AbortSignal,
  provider = AiProvider.Codex
): Promise<AISettings> {
  return decodeAI(
    await request(
      path + '/ai?provider=' + provider,
      Method.Put,
      signal,
      {
        mode: current.mode,
        version: current.version,
        preferences
      },
      50000
    )
  )
}

/** 通过 Go 读取一个已配置连接的检查结果。
 * @param signal 检查取消信号。
 * @param provider 要检查的工具品牌。
 * @returns 不含凭据的检查状态。
 * @throws 请求或响应验证失败。
 */
export async function checkAI(
  signal: AbortSignal,
  provider = AiProvider.Codex
): Promise<AIDiagnosticView> {
  return parseAIDiagnostic(
    await request(path + '/ai/check?provider=' + provider, Method.Post, signal, {})
  )
}

/** 校验品牌或命名连接的实际 Go 诊断结果。
 * @param raw 不可信诊断响应数据。
 * @returns 可显示的版本、登录状态和有效时间。
 * @throws 响应格式无效。
 */
export function parseAIDiagnostic(raw: unknown): AIDiagnosticView {
  const data = object(raw)
  const value = Object.values(AIDiagnostic).find((status) => status === data?.status)
  if (
    !value ||
    typeof data?.version !== 'string' ||
    typeof data.checkedAt !== 'string' ||
    !Number.isFinite(Date.parse(data.checkedAt))
  )
    throw new Error('AI 检查响应无效')
  return { status: value, version: data.version, checkedAt: data.checkedAt }
}

/** 获取本机 Go 所识别的当前平台官方发行版。
 * @param provider 固定工具品牌。
 * @param signal 本次查询的取消信号。
 * @returns 可安全显示的稳定版本和当前安装状态。
 * @throws 发行源不可用或协议响应不合法。
 */
export async function readAIRelease(
  provider: AiProvider,
  signal: AbortSignal
): Promise<AIReleaseView> {
  return decodeAIRelease(
    await request(path + '/ai/release?provider=' + provider, Method.Post, signal, {}, 25_000)
  )
}

/** 校验 Go 返回的本机及最新稳定版本。
 * @param raw 尚未校验的发行版 JSON。
 * @returns 可显示的版本关系。
 * @throws 响应格式不匹配。
 */
export function decodeAIRelease(raw: unknown): AIReleaseView {
  const data = object(raw)
  const component = Object.values(AIInstallComponent).find((value) => value === data?.component)
  if (
    typeof data?.latest !== 'string' ||
    typeof data.installed !== 'string' ||
    typeof data.managed !== 'string' ||
    typeof data.updateAvailable !== 'boolean' ||
    (data.component !== undefined && !component)
  )
    throw new Error('AI 发行版本响应无效')
  return {
    latest: data.latest,
    installed: data.installed,
    managed: data.managed,
    updateAvailable: data.updateAvailable,
    component
  }
}

/** 读取已保存的本机工作空间。
 * @param signal 查询取消信号。
 * @returns 经过校验的空间列表。
 * @throws 查询或列表响应不完整。
 */
export async function listWorkspaces(signal: AbortSignal): Promise<Workspace[]> {
  const data = await request(path + '/workspaces', Method.Get, signal)
  if (!Array.isArray(data)) throw new Error('工作空间列表无效')
  return data.map(decodeWorkspace)
}

/** 读取已登记空间的实时目录使用数。请求仅接受已保存的身份。
 * @param workspace 已保存的空间 UUID 和版本。
 * @param signal 当前查看的取消信号。
 * @returns Bot 与 Agent 的有效活动数。
 * @throws 空间不存在、本机服务离线或结果无法校验。
 * @example
 * const usage = await readWorkspaceActivity(workspace, signal)
 */
export async function readWorkspaceActivity(
  workspace: Pick<Workspace, 'id' | 'version'>,
  signal: AbortSignal
): Promise<WorkspaceActivity> {
  const query = new URLSearchParams({ version: String(workspace.version) })
  const data = object(
    await request(
      path + '/workspaces/' + encodeURIComponent(workspace.id) + '/activity?' + query,
      Method.Get,
      signal
    )
  )
  const bot = data?.bot
  const agent = data?.agent
  if (
    typeof bot !== 'number' ||
    !Number.isSafeInteger(bot) ||
    bot < 0 ||
    typeof agent !== 'number' ||
    !Number.isSafeInteger(agent) ||
    agent < 0
  )
    throw new Error('工作空间占用状态无效')
  return { bot, agent }
}

/** 由 Go 验证并保存指定工作空间。
 * @param draft 受控编辑副本。
 * @param signal 调用取消信号。
 * @returns 保存后的 ID、版本和规范路径。
 * @throws 业务校验、请求或响应验证失败。
 */
export async function saveWorkspace(draft: Workspace, signal: AbortSignal): Promise<Workspace> {
  return decodeWorkspace(await request(path + '/workspaces', Method.Put, signal, draft))
}

/** 登记新的 Agent 项目及其对应测试项目。
 * @param draft 工作空间 UUID、显示名及目录，版本为 0。
 * @param create 是否在所选父目录下创建同名源码目录，打开既有目录时为 false。
 * @param signal 调用方生命周期。
 * @returns 两条业务记录保存后返回工作空间，root 为实际绝对路径。
 * @throws 本机目录不可用、冲突或两条记录中的任一写入失败。
 * @example
 * const project = await registerAgentWorkspace({ id: crypto.randomUUID(), name, root, version: 0 }, false, signal)
 */
export async function registerAgentWorkspace(
  draft: Workspace,
  create: boolean,
  signal: AbortSignal
): Promise<Workspace> {
  return decodeWorkspace(
    await request(path + '/workspaces', create ? Method.Post : Method.Put, signal, {
      ...draft,
      createTestingProject: true
    })
  )
}

/** 读取本机路径下的一层子目录，供工作台内选择项目。
 * @param directory 要查看的本机绝对路径，空串读取用户主目录。
 * @param signal 选择器卸载时取消尚未完成的请求。
 * @returns Go 核验的目录和直接子目录，读取不会登记项目。
 * @throws 目录不可用、请求失败或响应结构无效。
 * @example
 * const home = await browseWorkspaceDirectory('', controller.signal)
 */
export async function browseWorkspaceDirectory(
  directory: string,
  signal: AbortSignal
): Promise<WorkspaceDirectory> {
  const value = object(
    await request(path + '/workspaces/browse-directory', Method.Post, signal, { path: directory })
  )
  if (
    typeof value?.path !== 'string' ||
    !value.path ||
    typeof value.parent !== 'string' ||
    typeof value.truncated !== 'boolean' ||
    !Array.isArray(value.directories)
  )
    throw new Error('本机目录响应无效')

  const volumes = value.volumes ?? []
  if (
    !Array.isArray(volumes) ||
    !volumes.every((root: unknown): root is string => typeof root === 'string' && root.length > 0)
  )
    throw new Error('本机磁盘响应无效')

  const directories = value.directories.map((raw: unknown) => {
    const entry = object(raw)
    if (
      typeof entry?.name !== 'string' ||
      !entry.name ||
      typeof entry.path !== 'string' ||
      !entry.path
    )
      throw new Error('本机子目录响应无效')
    return { name: entry.name, path: entry.path }
  })
  return {
    path: value.path,
    parent: value.parent,
    directories,
    volumes,
    truncated: value.truncated
  }
}
