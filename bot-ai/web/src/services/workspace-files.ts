/** 聊天工作区文件 API，通过同源 Go 服务按当前业务身份检索。
 * @example
 * import { searchWorkspaceFiles, WorkspaceFileOwner } from '@/services/workspace-files'
 * const result = await searchWorkspaceFiles({ owner: WorkspaceFileOwner.Agent, id: session.id }, '登录', signal)
 */
import { shallowReactive } from 'vue'
import { LocalRequestError, Method, object, request } from './local-request'

/** 服务据此解析文件所属工作区。 */
export enum WorkspaceFileOwner {
  /** Agent 当前会话。 */ Agent = 'agent',
  /** Bot 单聊或群聊。 */ Bot = 'bot',
  /** 需求转测试所属项目。 */ Requirement = 'requirement'
}

/** 不包含任何目录路径的工作区查找身份。 */
export interface WorkspaceFileScope {
  /** 当前输入区的业务类型。 */ owner: WorkspaceFileOwner
  /** Agent 会话、Bot 或测试项目的 ID。 */ id: string
  /** Bot 历史会话，首轮可省略。 */ conversationId?: string
  /** Bot 草稿已选择的独立任务。 */ worktreeId?: string
}

/** 搜索结果仅提供显示所需的文件名及相对地址。 */
export interface WorkspaceFileEntry {
  /** 当前文件的基础文件名。 */ name: string
  /** 以斜杠分隔的相对路径。 */ path: string
}

/** 当前工作区的搜索结果。 */
export interface WorkspaceFileResult {
  /** 工作区显示名，无绑定为空。 */ workspace: string
  /** 本次可确认的工作区标记，无绑定为空。 */ scope: string
  /** 仅本次查询的结果，最多 40 项。 */ files: WorkspaceFileEntry[]
}

/** 选中快照的界面状态。 */
export enum WorkspaceAttachmentIssue {
  /** 工作区或文件已变更。 */ Changed = 'changed',
  /** 文件已不可读。 */ Unavailable = 'unavailable'
}

/** 仅在本窗口的 File 对象存在期间保留，不影响原附件传输或持久化。 */
interface WorkspaceAttachment {
  /** 文件相对于工作区的路径。 */ path: string
  /** 搜索时解析出的工作区标记。 */ token: string
  /** 内容版本。 */ revision: string
  /** 工作区附件卡的焦点目标。 */ cardId: string
  /** 发送前复核失败时显示的问题。 */ issue?: WorkspaceAttachmentIssue
}

/** 供草稿切换和消息类型适配共同使用的快照元数据，随 File 被回收。 */
const references = shallowReactive(new WeakMap<File, WorkspaceAttachment>())
/** 现有 Go 服务版本化路由根。 */
const endpoint = '/api/v1/chat/workspace-files'

/** 按当前业务身份搜索文件，空查询只解析工作区。
 * @param scope 当前会话或需求项目。
 * @param query 文件名或相对路径。
 * @param signal 关闭或切换查询时取消。
 * @returns 已校验的工作区显示信息和文件列表。
 * @throws 本地服务、取消或响应校验错误。
 */
export async function searchWorkspaceFiles(
  scope: WorkspaceFileScope,
  query: string,
  signal: AbortSignal
): Promise<WorkspaceFileResult> {
  const raw = object(await request(endpoint + '/search', Method.Post, signal, { ...scope, query }))
  if (
    typeof raw?.workspace !== 'string' ||
    typeof raw.scope !== 'string' ||
    !Array.isArray(raw.files)
  )
    throw new Error('项目文件返回格式无效')
  const files = raw.files.map((value: unknown) => {
    const entry = object(value)
    if (typeof entry?.name !== 'string' || typeof entry.path !== 'string')
      throw new Error('项目文件返回格式无效')
    return { name: entry.name, path: entry.path }
  })
  return { workspace: raw.workspace, scope: raw.scope, files }
}

/** 在用户确认时读取快照，并接到各输入框已有的 File 处理方式。
 * @param scope 当前会话或需求项目。
 * @param token 搜索结果的工作区标记。
 * @param entry 用户确认的文件。
 * @param signal 取消读入的信号。
 * @returns 具有版本信息的浏览器文件对象。
 * @throws 读取、格式、会话切换或取消失败。
 */
export async function readWorkspaceFile(
  scope: WorkspaceFileScope,
  token: string,
  entry: WorkspaceFileEntry,
  signal: AbortSignal
): Promise<File> {
  const raw = object(
    await request(endpoint + '/read', Method.Post, signal, {
      ...scope,
      scope: token,
      path: entry.path
    })
  )
  if (
    typeof raw?.data !== 'string' ||
    typeof raw.media !== 'string' ||
    typeof raw.revision !== 'string'
  )
    throw new Error('项目文件返回格式无效')
  const file = new File(
    [Uint8Array.from(atob(raw.data), (character) => character.charCodeAt(0))],
    entry.name,
    { type: raw.media }
  )
  references.set(file, {
    path: entry.path,
    token,
    revision: raw.revision,
    cardId: 'workspace-attachment-' + crypto.randomUUID()
  })
  return file
}

/** 取得工作区附件元数据，系统选择或已保存的附件快照没有此信息。
 * @param file 当前草稿中的文件。
 * @returns 该文件在当前窗口记录的引用。
 */
export function workspaceAttachment(file: File): WorkspaceAttachment | undefined {
  return references.get(file)
}

/** 发送前依序核验尚未受理的工作区文件，普通本机附件沿用原流程。
 * @param scope 当前会话或需求项目。
 * @param files 当前草稿快照。
 * @param signal 上层发送或页面生命周期。
 * @throws 至少一份文件已移动、变更或无法确认；草稿由调用方保留。
 */
export async function verifyWorkspaceFiles(
  scope: WorkspaceFileScope,
  files: readonly File[],
  signal: AbortSignal
): Promise<void> {
  for (const file of files) {
    const item = references.get(file)
    if (!item) continue
    try {
      await request(endpoint + '/read', Method.Post, signal, {
        ...scope,
        scope: item.token,
        path: item.path,
        revision: item.revision
      })
      references.set(file, { ...item, issue: undefined })
    } catch (error) {
      signal.throwIfAborted()
      if (error instanceof LocalRequestError && [404, 409, 422].includes(error.status)) {
        const issue =
          error.status === 409
            ? WorkspaceAttachmentIssue.Changed
            : WorkspaceAttachmentIssue.Unavailable
        references.set(file, { ...item, issue })
      }
      const reason = error instanceof Error ? error.message : '无法确认项目文件，请重试'
      throw new Error(file.name + ' · ' + reason)
    }
  }
}
