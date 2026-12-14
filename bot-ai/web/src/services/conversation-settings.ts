/** Bot 会话设置的同源适配器，Go 校验会话、策略和保存版本。
 * @example
 * import { readConversationSettings, saveConversationSettings } from '@/services/conversation-settings'
 * const view = await readConversationSettings(botId, conversationId, signal)
 * await saveConversationSettings(botId, view, { ...view.settings, context: false }, signal)
 */
import { Method, object, request } from './local-request'

/** 沿用 Desktop 的会话级回复风格。 */
export enum BotReplyStyle {
  /** 默认简洁清晰。 */ Concise = 'concise',
  /** 解释细节。 */ Detailed = 'detailed',
  /** 分主题组织内容。 */ Structured = 'structured'
}

/** 会话文件访问策略。 */
export enum BotFileAccess {
  /** 默认沿用当前本机连接自己的工具和审批。 */ Native = 'native',
  /** 保留 Claude 和 Codex ACP 的受限文本策略。 */ ReadOnly = 'read-only'
}

/** Go 当前配置的文本连接方式。 */
export enum SettingsConnection {
  /** 旧服务的 CLI 协议值。 */ CLI = 'cli',
  /** 通过 ACP 连接本机 CLI。 */ ACP = 'acp',
  /** Codex 原生 App Server，只在显式选择的命名连接中使用。 */ AppServer = 'app-server',
  /** 官方 SDK，运行时由 Go 管理。 */ SDK = 'sdk',
  /** 通过兼容 HTTP 接口。 */ HTTP = 'http',
  /** 未配置文本连接。 */ Unavailable = ''
}

/** 本轮后续消息使用的会话偏好。 */
export interface ConversationSettings {
  /** 补充指令，空串表示沿用 Bot 指令，最多 20,000 个 UTF-16 单元。 */
  instructions: string
  /** 回复风格，默认简洁清晰。 */
  style: BotReplyStyle
  /** 是否携带此会话历史，默认 true。 */
  context: boolean
  /** 覆盖已登记的工作目录，空串跟随 Bot 默认。 */
  directory: string
  /** 后续回复的工具策略，默认使用原生工具。 */
  fileAccess: BotFileAccess
}

/** Go 已登记的候选工作目录。 */
interface WorkspaceChoice {
  /** 提供该目录的助手名称。 */ name: string
  /** 本机绝对路径。 */ path: string
}

/** 会话设置面板显示的数据和提交所需的版本。 */
export interface ConversationSettingsView {
  /** 当前会话 ID，空串表示尚未建会话。 */ conversationId: string
  /** 服务返回的非负会话设置版本。 */ version: number
  /** 已保存设置或初始默认值。 */ settings: ConversationSettings
  /** Go 返回的已登记候选目录。 */ workspaces: WorkspaceChoice[]
  /** 当前连接支持已登记的本机工作目录。 */ localWorkspace: boolean
  /** 当前连接支持受限文本，群聊由支持的成员应用此策略。 */ restrictedTools: boolean
  /** 当前服务连接方式。 */ mode: SettingsConnection
  /** 配置的模型名，空串为连接默认模型。 */ model: string
}

/** 创建重置用的编辑副本，只有保存后才会写入。
 * @returns 本地默认表单。
 * @example
 * const defaults = createConversationDefaults()
 */
export function createConversationDefaults(): ConversationSettings {
  return {
    instructions: '',
    style: BotReplyStyle.Concise,
    context: true,
    directory: '',
    fileAccess: BotFileAccess.Native
  }
}

/** 确认同源响应含完整的设置、能力与工作区列表。
 * @param raw 本机 API 返回的未知对象。
 * @returns 已核对的会话设置。
 * @throws 响应字段或业务值无效。
 */
function validate(raw: unknown): ConversationSettingsView {
  const view = object(raw)
  const settings = object(view?.settings)
  const style = settings?.style
  const mode = view?.mode
  if (
    typeof view?.conversationId !== 'string' ||
    typeof view.version !== 'number' ||
    !Number.isSafeInteger(view.version) ||
    view.version < 0 ||
    typeof view.localWorkspace !== 'boolean' ||
    typeof view.restrictedTools !== 'boolean' ||
    typeof view.model !== 'string' ||
    (mode !== SettingsConnection.CLI &&
      mode !== SettingsConnection.ACP &&
      mode !== SettingsConnection.AppServer &&
      mode !== SettingsConnection.SDK &&
      mode !== SettingsConnection.HTTP &&
      mode !== SettingsConnection.Unavailable) ||
    !Array.isArray(view.workspaces) ||
    typeof settings?.instructions !== 'string' ||
    (style !== BotReplyStyle.Concise &&
      style !== BotReplyStyle.Detailed &&
      style !== BotReplyStyle.Structured) ||
    typeof settings.context !== 'boolean' ||
    typeof settings.directory !== 'string' ||
    (settings.fileAccess !== BotFileAccess.Native && settings.fileAccess !== BotFileAccess.ReadOnly)
  )
    throw new Error('对话设置响应无效')
  const workspaces = view.workspaces.map((raw: unknown) => {
    const item = object(raw)
    if (typeof item?.name !== 'string' || typeof item?.path !== 'string' || !item.path)
      throw new Error('工作目录响应无效')
    return { name: item.name, path: item.path }
  })
  return {
    conversationId: view.conversationId,
    version: view.version,
    workspaces,
    localWorkspace: view.localWorkspace,
    restrictedTools: view.restrictedTools,
    mode,
    model: view.model,
    settings: {
      instructions: settings.instructions,
      style,
      context: settings.context,
      directory: settings.directory,
      fileAccess: settings.fileAccess
    }
  }
}

/** 读取当前会话偏好。空会话只读取默认值。
 * @param botId 当前 Bot 或群聊 ID。
 * @param conversationId 当前会话 ID，首会话前传空串。
 * @param signal 面板或页面生命周期的取消信号。
 * @returns Go 已确认的偏好和版本。
 * @throws 会话读取失败、取消或响应无效。
 */
export async function readConversationSettings(
  botId: string,
  conversationId: string,
  signal: AbortSignal
): Promise<ConversationSettingsView> {
  const query = new URLSearchParams({ conversationId })
  return validate(
    await request(
      `/api/v1/bots/${encodeURIComponent(botId)}/conversation-settings?${query}`,
      Method.Get,
      signal
    )
  )
}

/** 按已读取的会话及版本保存完整设置。
 * @param botId 当前 Bot 或群聊 ID。
 * @param current 打开面板时的设置快照及会话锁。
 * @param settings 编辑后的全部设置。
 * @param signal 页面失效时取消等待的信号。
 * @returns Go 保存后的设置及实际会话 ID。
 * @throws 保存、版本冲突、取消或返回校验失败。
 */
export async function saveConversationSettings(
  botId: string,
  current: ConversationSettingsView,
  settings: ConversationSettings,
  signal: AbortSignal
): Promise<ConversationSettingsView> {
  return validate(
    await request(
      `/api/v1/bots/${encodeURIComponent(botId)}/conversation-settings`,
      Method.Put,
      signal,
      {
        conversationId: current.conversationId,
        version: current.version,
        settings
      }
    )
  )
}
