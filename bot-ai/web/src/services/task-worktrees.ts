/** Bot 和 Agent 共用的任务工作区请求，传输稳定项目身份，不传执行目录。
 * @example
 * import { readTaskBases } from '@/services/task-worktrees'
 * const bases = await readTaskBases(project.id, new AbortController().signal)
 */
import { LocalRequestError, Method, object, request } from './local-request'
import { decodeWorkspace, type Workspace } from './workbench-settings'

/** Go 在开始执行前核验的实际占用目录。 */
export interface WorkspaceConflict {
  /** 触发冲突的真实目录。 */ directory: string
  /** 从已登记项目启动时的身份。 */ workspaceId?: string
}

/** 工作区的业务错误码。 */
enum WorkspaceErrorCode {
  /** 需要确认创建独立工作区。 */ Occupied = 'workspace-occupied'
}

/** 将普通请求或流式启动的 409 解码为独立工作区确认。
 * @param failure 本地请求抛出的异常。
 * @returns 服务端确认的目录占用，其他错误返回空。
 * @example
 * const conflict = readWorkspaceConflict(failure)
 * if (conflict) openIsolationForm(conflict)
 */
export function readWorkspaceConflict(failure: unknown): WorkspaceConflict | undefined {
  if (!(failure instanceof LocalRequestError) || failure.status !== 409) return
  const body = object(failure.response)
  if (
    body?.code !== WorkspaceErrorCode.Occupied ||
    typeof body.directory !== 'string' ||
    !body.directory
  )
    return
  return {
    directory: body.directory,
    workspaceId: typeof body.workspaceId === 'string' ? body.workspaceId : undefined
  }
}

/** 从占用的目录或任务找到可创建新检出的来源项目。
 * @param projects Go 返回的现有登记。
 * @param conflict 服务端核验的冲突。
 * @returns 原项目 ID，尚未登记时为空。
 */
export function worktreeSourceFor(
  projects: readonly Workspace[],
  conflict: WorkspaceConflict
): string {
  const item =
    projects.find((entry) => entry.id === conflict.workspaceId) ??
    projects.find((entry) => entry.root === conflict.directory)
  return item?.worktree?.projectId ?? item?.id ?? ''
}

/** Go 从当前仓库读出的可选提交。 */
export interface TaskBase {
  /** 分支显示名。 */ name: string
  /** 完整提交 ID。 */ commit: string
}

/** 独立工作区启动方式。 */
export enum TaskLaunch {
  /** 打开 Agent 聊天。 */ Chat = 'chat',
  /** 打开 Agent 终端。 */ Terminal = 'terminal',
  /** 随 Bot 草稿发送。 */ Send = 'send'
}

/** 获取工作树的基准选择。
 * @param id 登记项目 UUID。
 * @param signal 项目切换和关闭时取消。
 * @returns 已核验的本机分支。
 * @throws 请求失败或协议无效。
 */
export async function readTaskBases(id: string, signal: AbortSignal): Promise<TaskBase[]> {
  const raw = await request(
    '/api/v1/settings/workspaces/' + encodeURIComponent(id) + '/git/bases',
    Method.Get,
    signal,
    undefined,
    16_000
  )
  if (!Array.isArray(raw)) throw new Error('无法读取基准分支')
  return raw.map((entry: unknown) => {
    const item = object(entry)
    if (typeof item?.name !== 'string' || typeof item.commit !== 'string')
      throw new Error('基准分支格式无效')
    return { name: item.name, commit: item.commit }
  })
}

/** 创建已登记的独立目录。相同任务 ID 用于断线重试。
 * @param projectId 来源项目身份。
 * @param id 本次操作的 UUID。
 * @param name 用户填写的任务名。
 * @param base 已确认的基准提交。
 * @param signal 浏览器等待取消信号。
 * @returns 可用于 Bot、Agent 和终端的登记工作区。
 * @throws 创建未确认或回执无效。
 */
export async function createTaskWorktree(
  projectId: string,
  id: string,
  name: string,
  base: string,
  signal: AbortSignal
): Promise<Workspace> {
  return decodeWorkspace(
    await request(
      '/api/v1/settings/workspaces/' + encodeURIComponent(projectId) + '/git/worktrees',
      Method.Post,
      signal,
      { id, name, base },
      55_000
    )
  )
}

/** 根据登记身份在系统文件管理器打开目录。
 * @param id 工作空间编号。
 * @param signal 调用方取消信号。
 * @returns 本机服务已接受打开动作。
 * @throws 目录失效或系统无法打开。
 */
export async function revealTaskWorkspace(id: string, signal: AbortSignal): Promise<void> {
  await request(
    '/api/v1/settings/workspaces/' + encodeURIComponent(id) + '/reveal',
    Method.Post,
    signal,
    {}
  )
}

/** 确认清理已登记的任务检出，保留分支与历史。
 * @param id 受管任务身份。
 * @param signal 调用方取消信号。
 * @returns 服务已确认清理。
 * @throws 工作区正在使用、有本地改动或无法核验。
 */
export async function removeTaskWorkspace(id: string, signal: AbortSignal): Promise<void> {
  await request(
    '/api/v1/settings/workspaces/' + encodeURIComponent(id) + '/git/remove',
    Method.Post,
    signal,
    {},
    35_000
  )
}
