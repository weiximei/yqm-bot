/** 本机命名 AI 连接的同源接口。读取只返回凭据保存状态，保存提交整个草稿。
 * @example
 * import { readAIProfiles } from '@/services/ai-profiles'
 * const settings = await readAIProfiles(new AbortController().signal)
 */
import { SettingsConnection } from './conversation-settings'
import { LocalRequestError, Method, object, request } from './local-request'
import {
  decodeAICatalog,
  isConnectionProvider,
  type AICatalog,
  isEffort,
  parseAIDiagnostic,
  type AIDiagnosticView,
  type AIPreferences
} from './workbench-settings'
import type { AiProvider } from '@/pages/bot/types'
import type { DirectoryAgent } from './ai-agent-directory'

/** 一个有独立保存状态的连接环境变量。 */
export interface AIProfileEnvironment {
  /** Go 允许的变量名。 */ name: string
  /** Go 已加密保存该项。 */ stored: boolean
  /** 新输入的值，未填写时沿用已保存的值。 */ value?: string
}

/** 命名连接的受控草稿和公开投影。 */
export interface AIProfile {
  /** 稳定 UUID。 */ id: string
  /** 全局唯一显示名。 */ name: string
  /** 工具品牌。 */ provider: AiProvider
  /** CLI 协议或历史中已停用的旧接入协议。 */ mode:
    | SettingsConnection.ACP
    | SettingsConnection.AppServer
    | SettingsConnection.SDK
  /** 是否可以用于新执行。 */ enabled: boolean
  /** 本机工具绝对路径，空串为自动。 */ command: string
  /** 外部连接逐项传给进程的启动参数。 */ args: string[]
  /** 只写的凭据输入和已保存状态。 */ environment: AIProfileEnvironment[]
  /** 默认模型和思考等级。 */ preferences: AIPreferences
}

/** 一次版本化的整套命名连接设置。 */
export interface AIProfileSettings {
  /** 保存修订，首次为 0。 */ revision: number
  /** 新会话默认的连接 ID，空串沿用品牌默认。 */ defaultId: string
  /** 所有命名连接。 */ profiles: AIProfile[]
  /** Go 返回的品牌占用名，提交时忽略。 */ reservedNames: string[]
}

/** 读取并校验一条连接的公开字段。
 * @param raw 不可信响应数据。
 * @returns 去除额外字段后的连接投影。
 * @throws 字段或枚举无效时抛错。
 */
function parseProfile(raw: unknown): AIProfile {
  const row = object(raw)
  const preferences = object(row?.preferences)
  if (
    !row ||
    typeof row.id !== 'string' ||
    typeof row.name !== 'string' ||
    !isConnectionProvider(row.provider) ||
    (row.mode !== SettingsConnection.ACP &&
      row.mode !== SettingsConnection.AppServer &&
      row.mode !== SettingsConnection.SDK) ||
    typeof row.enabled !== 'boolean' ||
    typeof row.command !== 'string' ||
    typeof preferences?.model !== 'string' ||
    !isEffort(preferences.effort)
  )
    throw new Error('AI 连接格式无效')
  const args: unknown[] = Array.isArray(row.args) ? row.args : []
  const environment: unknown[] = Array.isArray(row.environment) ? row.environment : []
  return {
    id: row.id,
    name: row.name,
    provider: row.provider,
    mode: row.mode,
    enabled: row.enabled,
    command: row.command,
    args: args.map((arg) => {
      if (typeof arg !== 'string') throw new Error('启动参数格式无效')
      return arg
    }),
    environment: environment.map((raw) => {
      const item = object(raw)
      if (typeof item?.name !== 'string' || typeof item.stored !== 'boolean')
        throw new Error('环境变量格式无效')
      return { name: item.name, stored: item.stored }
    }),
    preferences: { model: preferences.model, effort: preferences.effort }
  }
}

/** 读取设置快照的修订及连接列表。
 * @param raw 不可信响应数据。
 * @returns 可编辑的版本化设置。
 * @throws 格式无效时抛错。
 */
function parseSettings(raw: unknown): AIProfileSettings {
  const data = object(raw)
  if (
    typeof data?.revision !== 'number' ||
    typeof data.defaultId !== 'string' ||
    !Array.isArray(data.profiles)
  )
    throw new Error('命名连接设置格式无效')
  return {
    revision: data.revision,
    defaultId: data.defaultId,
    profiles: data.profiles.map(parseProfile),
    reservedNames: Array.isArray(data.reservedNames)
      ? data.reservedNames.filter((name): name is string => typeof name === 'string')
      : []
  }
}

/** 命名连接设置的实际 Go 路径。 */
const path = '/api/v1/settings/ai/profiles'

/** 在本机打开程序选择窗口，Go 核对文件与连接品牌。
 * @param provider 当前连接的品牌。
 * @param signal 编辑器关闭或取消时结束请求。
 * @returns 所选绝对路径，取消返回空串。
 * @throws 对话框无法打开、路径不符合条件或服务请求失败。
 */
export async function chooseAIProgram(provider: AiProvider, signal: AbortSignal): Promise<string> {
  const result = object(
    await request(
      `${path}/choose-program`,
      Method.Post,
      signal,
      { provider, mode: SettingsConnection.ACP },
      125_000
    )
  )
  if (typeof result?.path !== 'string') throw new Error('所选程序路径格式无效')
  return result.path
}

/** 为任意目录 Agent 读取 Go 探测到的启动模板，尚未保存连接。
 * @param tool 已校验的目录身份。
 * @param signal 编辑区关闭时取消请求。
 * @returns 带命名前缀、CLI 路径和参数的初始配置。
 * @throws Go 无法读取或返回无效模板。
 */
export async function readAIProfileTemplate(
  tool: DirectoryAgent,
  signal: AbortSignal
): Promise<AIProfile> {
  return parseProfile(
    await request(`/api/v1/settings/ai/directory/${tool}/draft`, Method.Get, signal)
  )
}

/** 读取启停、默认连接和凭据保存状态。
 * @param signal 页面或操作的取消信号。
 * @returns 已保存的设置副本。
 * @throws 请求或解码失败。
 */
export async function readAIProfiles(signal: AbortSignal): Promise<AIProfileSettings> {
  return parseSettings(await request(path, Method.Get, signal))
}

/** 需要明确授权的连接启动设置。 */
export interface AITrustLaunch {
  /** 当前连接显示名。 */ name: string
  /** Go 将使用的绝对程序路径。 */ command: string
  /** 按顺序执行的参数列表。 */ args: string[]
  /** 会启动用户指定的外部程序。 */ external: boolean
  /** 需要确认的变量名，永远不含值。 */ variables: string[]
}

/** 服务要求用户确认本次外部程序配置的保存结果。 */
export interface AITrustChallenge {
  /** 与这份草稿版本绑定的服务签名。 */ token: string
  /** 真实将变更的启动配置。 */ launches: AITrustLaunch[]
}

/** 校验 Go 的启动配置信任确认。
 * @param raw 预条件响应。
 * @returns 一次可展示的确认请求。
 * @throws 响应无法校验时停止提交。
 */
function decodeTrust(raw: unknown): AITrustChallenge {
  const data = object(raw)
  if (typeof data?.token !== 'string' || !Array.isArray(data.launches))
    throw new Error('外部程序确认响应无效')
  return {
    token: data.token,
    launches: data.launches.map((entry: unknown) => {
      const item = object(entry)
      if (
        typeof item?.name !== 'string' ||
        typeof item.command !== 'string' ||
        !Array.isArray(item.args)
      )
        throw new Error('外部程序确认响应无效')
      return {
        name: item.name,
        command: item.command,
        external: item.external === true,
        variables: Array.isArray(item.variables)
          ? item.variables.filter((variable): variable is string => typeof variable === 'string')
          : [],
        args: item.args.map((arg: unknown) => {
          if (typeof arg !== 'string') throw new Error('外部程序确认参数无效')
          return arg
        })
      }
    })
  }
}

/** 通过 Go 校验并提交整个草稿。需要信任外部程序时先返回确认挑战。
 * @param input 当前修订和完整待保存草稿。
 * @param signal 当前操作的取消信号。
 * @param trustToken 用户已经核对时带回的签名。
 * @returns 保存后的快照或待确认的外部程序。
 * @throws 输入、修订冲突或请求失败。
 */
export async function saveAIProfiles(
  input: AIProfileSettings,
  signal: AbortSignal,
  trustToken?: string
): Promise<AIProfileSettings | AITrustChallenge> {
  try {
    const { revision, defaultId, profiles } = input
    return parseSettings(
      await request(path, Method.Put, signal, { revision, defaultId, profiles, trustToken })
    )
  } catch (failure) {
    if (failure instanceof LocalRequestError && failure.status === 428)
      return decodeTrust(failure.response)
    throw failure
  }
}

/** 加载这条连接实际公开的模型和等级。
 * @param id 已保存的连接身份。
 * @param model 想探测的当前模型，空值取工具默认。
 * @param signal 能力探测的取消信号。
 * @param allModels 是否同批读取逐模型档位，默认只读指定模型。
 * @returns Go 返回的目录。
 * @throws 工具或服务无法完成探测。
 */
export async function readAIProfileCatalog(
  id: string,
  model: string,
  signal: AbortSignal,
  allModels = false
): Promise<AICatalog> {
  return decodeAICatalog(
    await request(
      path + '/' + encodeURIComponent(id) + '/catalog',
      Method.Post,
      signal,
      { model, allModels },
      50_000
    )
  )
}

/** 读取指定已保存命名连接的实际版本与登录状态。
 * @param id Go 保存的稳定连接 UUID。
 * @param signal 当前展示区域的取消信号。
 * @returns 本次只读诊断结果。
 * @throws 请求、存储或解码失败。
 */
export async function checkAIProfile(id: string, signal: AbortSignal): Promise<AIDiagnosticView> {
  return parseAIDiagnostic(
    await request(path + '/' + encodeURIComponent(id) + '/check', Method.Post, signal, {}, 16_000)
  )
}
