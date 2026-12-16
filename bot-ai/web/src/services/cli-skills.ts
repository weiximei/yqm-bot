/** 当前 CLI 的 Skill 只读目录查询，复用本机请求适配器与有界重试。
 * @example
 * const catalog = await readCLISkills(connection, { workspaceId: project.id }, signal)
 */
import { retryCLIInspection } from './cli-inspection'
import { Method, object, request } from './local-request'
import { isCLIInvocationName, type NativeCommandConnection } from './native-conversation'

/** 定位已登记项目或 Bot 历史配置，Go 负责读取真实目录。 */
export interface CliSkillScope {
  /** Agent 项目或 Bot 独立工作区 ID。 */ workspaceId?: string
  /** Bot 当前明确选择的回复者 ID。 */ botId?: string
  /** Bot 历史会话的归属 ID，单聊可省略。 */ ownerId?: string
  /** 活动 Bot 历史会话 ID，首次对话为空。 */ conversationId?: string
}

/** Skill 数据的实际生产者。 */
export enum CliSkillSource {
  /** 原生 CLI 的结构化目录。 */ Native = 'native',
  /** 本机文件发现，可缺少远端及内置项。 */ Local = 'local',
  /** 当前连接没有已接入的 Skill 目录。 */ Unavailable = 'unavailable'
}

/** 聊天资源实际配置的位置。 */
export enum ChatResourceOrigin {
  /** CLI 原生目录。 */ CLI = 'cli',
  /** 随本机服务发布的官方能力。 */ Builtin = 'builtin',
  /** 平台设置。 */ Platform = 'platform',
  /** 已登记项目。 */ Project = 'project'
}

/** 只读的单项 Skill 及其草稿调用文本。 */
export interface CliSkill {
  /** CLI 中的稳定原生名称。 */ name: string
  /** 原生说明，可为空。 */ description?: string
  /** 受校验的原生调用文本。 */ insert: string
  /** 可核验的配置来源，旧服务字段缺省时沿用 CLI。 */ origin?: ChatResourceOrigin
  /** 可选的资料显示名，和调用标识分开。 */ displayName?: string
}

/** 当前聊天有权使用的 MCP 服务器引用。 */
export interface ChatMCPSuggestion {
  /** 设置里的公开名称。 */ name: string
  /** 使用稳定服务器标识的工作台引用。 */ insert: string
  /** 服务器设置所属来源。 */ origin: ChatResourceOrigin
}

/** 当前连接与目录发现的 Skill。 */
export interface CliSkillCatalog {
  /** 目录的实际来源。 */ source: CliSkillSource
  /** 已校验的全量候选。 */ skills: CliSkill[]
  /** 匹配本次聊天范围的 MCP 目录。 */ mcp: ChatMCPSuggestion[]
}

/** 校验外部 Skill 目录项，限制可插入输入框的内容为 CLI 引用。
 * @param value 尚未校验的目录项。
 * @returns 是否符合公开 Skill 契约。
 */
function isSkill(value: unknown): value is CliSkill {
  const entry = object(value)
  return (
    typeof entry?.name === 'string' &&
    typeof entry.insert === 'string' &&
    (entry.origin === ChatResourceOrigin.Platform || entry.origin === ChatResourceOrigin.Builtin
      ? /^[A-Za-z0-9_][A-Za-z0-9_.:-]{0,79}$/.test(entry.name) &&
        entry.insert === '$' + entry.origin + ':' + entry.name
      : isCLIInvocationName(entry.name) &&
        ['$', '/', '/skill:', '@'].some((prefix) => entry.insert === prefix + entry.name)) &&
    (entry.origin === undefined ||
      Object.values(ChatResourceOrigin).some((kind) => kind === entry.origin)) &&
    (entry.displayName === undefined || typeof entry.displayName === 'string') &&
    (entry.description === undefined || typeof entry.description === 'string')
  )
}

/** 校验 Go 返回的聊天 MCP 资源标识和出处。
 * @param value 未校验的目录条目。
 * @returns 是否可作为受控引用插入草稿。
 */
function isMCP(value: unknown): value is ChatMCPSuggestion {
  const entry = object(value)
  return (
    typeof entry?.name === 'string' &&
    typeof entry.insert === 'string' &&
    /^\$mcp:platform_[a-f0-9]{32}$/.test(entry.insert) &&
    entry.origin === ChatResourceOrigin.Platform
  )
}

/** 读取当前工作区与连接的 Skill，不发起对话。
 * @param connection 当前连接及模型覆盖。
 * @param scope 要读取的已登记身份，省略时查找工具的全局配置。
 * @param signal 关闭建议、切换连接或卸载时取消。
 * @returns 当前 CLI 的公开目录及来源。
 * @throws 目录无法读取、请求取消或响应不符合契约。
 * @example const result = await readCLISkills(connection, undefined, signal)
 */
export async function readCLISkills(
  connection: NativeCommandConnection,
  scope: CliSkillScope | undefined,
  signal: AbortSignal
): Promise<CliSkillCatalog> {
  const result = object(
    await retryCLIInspection(
      () =>
        request(
          '/api/v1/settings/ai/skills?provider=' + encodeURIComponent(connection.provider),
          Method.Post,
          signal,
          { connectionId: connection.connectionId ?? '', model: connection.model ?? '', ...scope },
          15_000
        ),
      signal
    )
  )
  const source = result?.source
  const mcp = result?.mcp ?? []
  if (
    (source !== CliSkillSource.Native &&
      source !== CliSkillSource.Local &&
      source !== CliSkillSource.Unavailable) ||
    !Array.isArray(result?.skills) ||
    !result.skills.every(isSkill) ||
    !Array.isArray(mcp) ||
    !mcp.every(isMCP)
  )
    throw new Error('CLI Skill 目录格式无效')
  return { source, skills: result.skills, mcp }
}
