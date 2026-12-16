/** 公共 MCP 设置的同源 API。调用方释放页面读取，服务端保存配置与最近的检查结果。 */
import { z } from 'zod'
import { ruleSchema, type McpRules } from './mcp-center'
import { Method, object, request } from './local-request'

/** MCP 传输协议值，与 Go 设置接口一致。 */
export enum McpTransport {
  /** 随二进制交付，无外部地址。 */ Builtin = 'builtin',
  /** 远程 HTTP MCP。 */ Http = 'streamable-http',
  /** 用户显式启动的本机命令。 */ Stdio = 'stdio'
}

/** 最近完成的协议检查结果，缺省为未检查。 */
export enum McpCheckState {
  /** 已完成握手及适用的 tools/list。 */ Available = 'available',
  /** 上游拒绝授权。 */ NeedsAuth = 'needs-auth',
  /** 检查失败或超时。 */ Unavailable = 'unavailable'
}

/** 连接与工作空间使用偏好，值为 Go 登记的 ID。 */
export interface McpScope {
  /** 显式排除的 AI 连接。 */ disabledConnections: string[]
  /** 跟随后续新增时为排除项，否则为选中项。 */ workspaceIds: string[]
  /** 是否继承以后登记的工作空间。 */ futureWorkspaces: boolean
}

/** 可编辑的公开配置，和仅写入的凭据。 */
export interface McpDraft {
  /** 用户可见的连接名。 */ name: string
  /** 目录条目标识，手动添加时为空。 */ catalogId?: string
  /** 选定传输。 */ transport: McpTransport
  /** 远程 HTTP 地址，stdio 时为空。 */ url?: string
  /** 本机程序，远程连接时为空。 */ command?: string
  /** 已分隔的参数，保持顺序。 */ args?: string[]
  /** 使用范围草稿。 */ scope: McpScope
  /** 替换凭据的全量值，未填写时省略，空对象清空。 */ secrets?: Record<string, string>
}

/** 最近一次实际协议连接的公开摘要。 */
export interface McpCheck {
  /** 内置提供者的稳定包名。 */ packageId?: string
  /** 内置声明和资源的完整摘要。 */ packageDigest?: string
  /** 官方版本。 */ packageVersion?: string
  /** 固定逐次授权的工具名。 */ approval?: string[]
  /** 只读声明摘要。 */ descriptions?: Record<string, string>
  /** 成功清单的不可变摘要，旧配置可能缺失。 */ digests?: Record<string, string>
  /** 清单只列出部分工具。 */ truncated?: boolean
  /** 由 Go 返回的诊断状态。 */ state: McpCheckState
  /** 完成时间，Unix 毫秒。 */ time: number
  /** 工具名列表，检查失败后可能是上次成功的记录。 */ tools: string[]
  /** 可公开的错误提示。 */ message?: string
}

/** 已保存服务器和数据库修订，秘密值永远不在读模型返回。 */
export interface McpServer extends Omit<McpDraft, 'secrets'> {
  /** 仅通过授权入口更新。 */ rules?: McpRules
  /** 稳定服务器身份。 */ id: string
  /** 修改配置时使用的乐观锁。 */ revision: number
  /** 公共设置里的启停状态。 */ enabled: boolean
  /** 已保存的认证头或环境变量名。 */ secretNames: string[]
  /** 最近一次协议检查结果。 */ check?: McpCheck
}

/** 粘贴预览的独立项目。 */
export interface McpImportItem {
  /** 可修改的草稿。 */ draft: McpDraft
  /** 单项解析错误。 */ error?: string
  /** 已存在的同名服务器 ID。 */ existingId?: string
}

/** MCP 设置 API 的固定资源路径。 */
const path = '/api/v1/settings/mcp-servers'

/** 验证字符串列表，兼容 Go 空切片的 JSON null。
 * @param value 服务返回的字段。
 * @returns 字符串列表。
 * @throws 字段格式无效。
 */
function strings(value: unknown): string[] {
  if (value == null) return []
  if (!Array.isArray(value) || !value.every((part): part is string => typeof part === 'string'))
    throw new Error('MCP 列表字段无效')
  return value
}

/** 读取可选字符串并拦截不兼容响应。
 * @param value 服务返回的字段。
 * @returns 空值或字符串。
 * @throws 字段类型不一致。
 */
function optionalString(value: unknown): string | undefined {
  if (value == null) return undefined
  if (typeof value !== 'string') throw new Error('MCP 文本字段无效')
  return value
}

/** 解码服务返回的公开配置或导入草稿。
 * @param raw 未验证的配置。
 * @returns 类型化的配置。
 * @throws 缺少字段或传输未知。
 */
function decodeDraft(raw: unknown): McpDraft {
  const data = object(raw)
  const scope = object(data?.scope)
  if (
    typeof data?.name !== 'string' ||
    (data.transport !== McpTransport.Http &&
      data.transport !== McpTransport.Stdio &&
      data.transport !== McpTransport.Builtin) ||
    typeof scope?.futureWorkspaces !== 'boolean'
  )
    throw new Error('MCP 配置响应无效')
  return {
    name: data.name,
    transport: data.transport,
    catalogId: optionalString(data.catalogId),
    url: optionalString(data.url),
    command: optionalString(data.command),
    args: strings(data.args),
    scope: {
      disabledConnections: strings(scope.disabledConnections),
      workspaceIds: strings(scope.workspaceIds),
      futureWorkspaces: scope.futureWorkspaces
    }
  }
}

/** 验证单个读模型。
 * @param raw JSON 服务响应。
 * @returns 已保存服务器。
 * @throws 缺少必需字段或检查状态无效。
 */
function decodeServer(raw: unknown): McpServer {
  const data = object(raw)
  if (
    typeof data?.id !== 'string' ||
    typeof data.revision !== 'number' ||
    !Number.isSafeInteger(data.revision) ||
    data.revision < 1 ||
    typeof data.enabled !== 'boolean'
  )
    throw new Error('MCP 服务器响应无效')
  let check: McpCheck | undefined
  if (data.check !== undefined) {
    const result = object(data.check)
    if (
      !result ||
      typeof result.time !== 'number' ||
      (result.state !== McpCheckState.Available &&
        result.state !== McpCheckState.NeedsAuth &&
        result.state !== McpCheckState.Unavailable)
    )
      throw new Error('MCP 检查状态无效')
    check = {
      state: result.state,
      packageVersion: optionalString(result.packageVersion),
      packageId: optionalString(result.packageId),
      packageDigest: optionalString(result.packageDigest),
      approval: strings(result.approval),
      descriptions: z.record(z.string(), z.string()).optional().parse(result.descriptions),
      digests: z.record(z.string(), z.string()).optional().parse(result.digests),
      truncated: z.boolean().optional().parse(result.truncated),
      time: result.time,
      tools: strings(result.tools),
      message: optionalString(result.message)
    }
  }
  return {
    ...decodeDraft(data),
    id: data.id,
    revision: data.revision,
    enabled: data.enabled,
    secretNames: strings(data.secretNames),
    rules: z.record(z.string(), ruleSchema).optional().parse(data.rules),
    check
  }
}

/** 把已保存记录转成明确的写入形状，省略读模型字段与秘密。
 * @param server 最新读模型。
 * @returns 独立草稿。
 */
export function editMcpServer(server: McpServer): McpDraft {
  return decodeDraft(server)
}

/** 设置总览及服务启动检查状态。 */
export interface McpOverview {
  /** 已保存服务器与最近一次协议检查。 */ servers: McpServer[]
  /** 是否仍在后台检查已启用的 HTTP 服务器。 */ startupChecking: boolean
}

/** 读取服务器列表与正在进行的启动检查。
 * @param signal 可见性或刷新生命周期的取消信号。
 * @returns 已保存服务器和同一服务实例的启动检查状态。
 * @throws 请求失败或响应无效。
 * @example
 * import { readMcpOverview } from '@/services/mcp-servers'
 * const overview = await readMcpOverview(new AbortController().signal)
 */
export async function readMcpOverview(signal: AbortSignal): Promise<McpOverview> {
  const raw = object(await request(path + '/overview', Method.Get, signal))
  if (!Array.isArray(raw?.servers) || typeof raw.startupChecking !== 'boolean')
    throw new Error('MCP 服务器总览响应无效')
  return { servers: raw.servers.map(decodeServer), startupChecking: raw.startupChecking }
}

/** 解析粘贴内容供预览，不执行命令。
 * @param text 用户提供的 URL、命令或 JSON。
 * @param signal 预览取消信号。
 * @returns 独立的草稿及重复、失败标记。
 * @throws 界面可展示的请求或解析错误。
 */
export async function parseMcpConfig(text: string, signal: AbortSignal): Promise<McpImportItem[]> {
  const raw = await request(path + '/parse', Method.Post, signal, { text })
  if (!Array.isArray(raw)) throw new Error('MCP 预览响应无效')
  return raw.map((value: unknown) => {
    const entry = object(value)
    const error = optionalString(entry?.error)
    const data = object(entry?.draft)
    const draft: McpDraft = error
      ? {
          name: optionalString(data?.name) || '未命名配置',
          transport: McpTransport.Http,
          scope: { disabledConnections: [], workspaceIds: [], futureWorkspaces: true }
        }
      : decodeDraft(data)
    const secrets = object(data?.secrets)
    if (secrets && !error) {
      draft.secrets = {}
      for (const [key, secret] of Object.entries(secrets)) {
        if (typeof secret !== 'string') throw new Error('MCP 预览凭据无效')
        Object.defineProperty(draft.secrets, key, {
          value: secret,
          enumerable: true,
          writable: true,
          configurable: true
        })
      }
    }
    return { draft, error, existingId: optionalString(entry?.existingId) }
  })
}

/** 把确认过的草稿在 SQLite 中一次性添加。
 * @param drafts 已选的有效草稿。
 * @param enabled 是否开启全批连接。
 * @param signal 写操作信号。
 * @returns 已落库的服务器。
 * @throws 校验、重复或本机服务故障。
 */
export async function addMcpServers(
  drafts: McpDraft[],
  enabled: boolean,
  signal: AbortSignal
): Promise<McpServer[]> {
  const raw = await request(path, Method.Post, signal, { drafts, enabled })
  if (!Array.isArray(raw)) throw new Error('新增 MCP 服务器响应无效')
  return raw.map(decodeServer)
}

/** 保存现有服务器的配置、开关或范围。
 * @param server 含最新修订的读模型。
 * @param draft 相对该修订编辑的完整草稿。
 * @param enabled 新开关状态。
 * @param signal 写操作信号。
 * @returns 保存后的配置。
 * @throws 配置冲突、校验或请求错误。
 */
export async function updateMcpServer(
  server: McpServer,
  draft: McpDraft,
  enabled: boolean,
  signal: AbortSignal
): Promise<McpServer> {
  return decodeServer(
    await request(serverPath(server), Method.Put, signal, {
      draft,
      enabled,
      revision: server.revision
    })
  )
}

/** 删除用户已确认的数据。
 * @param server 包含被确认修订的服务器。
 * @param signal 写操作信号。
 * @throws 修订冲突或失败。
 */
export async function removeMcpServer(server: McpServer, signal: AbortSignal): Promise<void> {
  await request(serverPath(server), Method.Delete, signal, { revision: server.revision })
}

/** 发起实际 MCP 协议握手与工具读取，超时预算高于 Go 的检查时限。
 * @param server 当前需要检查的服务器。
 * @param signal 页面退出或取消时中止连接。
 * @returns 持久化的检查结果。
 * @throws 请求或配置修订失败。
 */
export async function checkMcpServer(server: McpServer, signal: AbortSignal): Promise<McpServer> {
  return decodeServer(
    await request(
      serverPath(server) + '/check',
      Method.Post,
      signal,
      { revision: server.revision },
      18000
    )
  )
}

/** 生成单服务器资源路径。
 * @param server 已验证的资源身份。
 * @returns URL 安全的路径。
 */
function serverPath(server: McpServer): string {
  return path + '/' + encodeURIComponent(server.id)
}

/** 以所见版本保存完整策略。
 * @param server 当前设置。
 * @param rules 已确认授权。
 * @param signal 详情生命周期。
 * @returns 新修订。
 * @throws 保存冲突或请求失败。
 */
export async function saveMcpRules(server: McpServer, rules: McpRules, signal: AbortSignal) {
  return decodeServer(
    await request(
      '/api/v2/mcp/servers/' + encodeURIComponent(server.id) + '/policy',
      Method.Put,
      signal,
      { expectedRevision: server.revision, rules }
    )
  )
}
