/** AI Agent 目录与 Go 命令注册表的浏览器边界。只传目录 ID 与明确选择的版本。
 * @example
 * import { readAgentDirectory } from '@/services/ai-agent-directory'
 * const entries = await readAgentDirectory(new AbortController().signal)
 */
import type { AiProvider } from '@/pages/bot/types'
import { Method, object, request } from './local-request'
import { decodeAIRelease, isConnectionProvider, type AIReleaseView } from './workbench-settings'

/** Figma 目录与 Go 目录契约共用的稳定身份。 */
export enum DirectoryAgent {
  /** OpenAI Codex。 */ Codex = 'codex',
  /** Claude Code。 */ Claude = 'claude',
  /** 旧版独立 Gemini CLI。 */ Gemini = 'gemini',
  /** OpenCode。 */ OpenCode = 'opencode',
  /** GitHub Copilot CLI。 */ Copilot = 'copilot',
  /** Qwen Code。 */ Qwen = 'qwen',
  /** Kimi Code CLI。 */ Kimi = 'kimi',
  /** Pi 及其 ACP 适配器。 */ Pi = 'pi'
}

/** 一个本机工具目录条目，不公开启动参数和凭据。 */
export interface AgentDirectoryEntry {
  /** 目录身份。 */ id: DirectoryAgent
  /** 工具显示名称。 */ name: string
  /** 工具简介。 */ description: string
  /** 既有连接品牌。 */ provider: AiProvider
  /** 发行指南的 HTTPS 链接。 */ guide: string
  /** 安装使用的指定 npm 包，原生渠道为空。 */ package: string
  /** 本机程序可发现。 */ installed: boolean
  /** 已发现 Go 可添加的 ACP 入口。 */ canAdd: boolean
  /** 本机已确认版本，未知时为空。 */ version: string
  /** 连接由已有品牌设置管理。 */ builtIn: boolean
  /** 命名连接 ID，未添加时为空。 */ profileId: string
  /** 已保存程序匹配目录时显示的原生终端授权指引。 */ loginHint?: string
}

/** 单次添加或安装完成后由 Go 返回的连接结果。 */
export interface DirectoryMutation {
  /** 已保存的命名连接。 */ profileId: string
  /** 安装成功、连接待添加时的原因。 */ notice?: string
}

/** 同源目录 API。 */
const directoryPath = '/api/v1/settings/ai/directory'

/** 将 Go 目录解码为已知品牌和操作状态。
 * @param raw 未验证的 API 响应。
 * @returns 可展示的工具和安装状态。
 * @throws 目录项包含未知类型时拒绝显示。
 */
function decodeDirectoryEntry(raw: unknown): AgentDirectoryEntry {
  const data = object(raw)
  const id = Object.values(DirectoryAgent).find((agent) => agent === data?.id)
  if (
    !id ||
    !data ||
    !isConnectionProvider(data.provider) ||
    typeof data.name !== 'string' ||
    typeof data.description !== 'string' ||
    typeof data.guide !== 'string' ||
    !data.guide.startsWith('https://') ||
    typeof data.package !== 'string' ||
    typeof data.installed !== 'boolean' ||
    typeof data.canAdd !== 'boolean' ||
    typeof data.version !== 'string' ||
    typeof data.builtIn !== 'boolean' ||
    typeof data.profileId !== 'string' ||
    (data.loginHint !== undefined && typeof data.loginHint !== 'string')
  )
    throw new Error('Agent 目录响应无效')
  return {
    id,
    name: data.name,
    description: data.description,
    provider: data.provider,
    guide: data.guide,
    package: data.package,
    installed: data.installed,
    canAdd: data.canAdd,
    version: data.version,
    builtIn: data.builtIn,
    profileId: data.profileId,
    loginHint: data.loginHint
  }
}

/** 读取是否安装与是否添加的独立状态。
 * @param signal 当前目录的退出信号。
 * @returns 按 Figma 顺序排列的 Go 工具目录。
 * @throws 服务离线或响应格式错误。
 */
export async function readAgentDirectory(signal: AbortSignal): Promise<AgentDirectoryEntry[]> {
  const rows = await request(directoryPath, Method.Get, signal)
  if (!Array.isArray(rows)) throw new Error('Agent 目录响应无效')
  return rows.map(decodeDirectoryEntry)
}

/** 读取所选 Agent 的稳定安装版本。
 * @param id 目录身份。
 * @param signal 确认页取消信号。
 * @returns 可供确认的版本。
 * @throws 发行源不可用或响应无法解码。
 */
export async function readDirectoryRelease(
  id: DirectoryAgent,
  signal: AbortSignal
): Promise<AIReleaseView> {
  return decodeAIRelease(
    await request(`${directoryPath}/${id}/release`, Method.Post, signal, {}, 25_000)
  )
}

/** 解释 Go 的添加或安装回执。
 * @param raw 未验证的操作响应。
 * @returns 连接身份与部分完成提示。
 * @throws 响应缺少连接身份字段。
 */
function decodeDirectoryMutation(raw: unknown): DirectoryMutation {
  const data = object(raw)
  if (
    typeof data?.profileId !== 'string' ||
    (data.notice !== undefined && typeof data.notice !== 'string')
  )
    throw new Error('Agent 操作结果无效')
  return { profileId: data.profileId, notice: data.notice }
}

/** 添加已在本机发现的工具，Go 解析启动配置并保存。
 * @param id 目录身份。
 * @param signal 目录操作的取消信号。
 * @returns 已保存的命名连接身份。
 * @throws 可执行入口失效、版本冲突或保存失败。
 */
export async function addDirectoryAgent(
  id: DirectoryAgent,
  signal: AbortSignal
): Promise<DirectoryMutation> {
  return decodeDirectoryMutation(
    await request(`${directoryPath}/${id}/add`, Method.Post, signal, {})
  )
}
