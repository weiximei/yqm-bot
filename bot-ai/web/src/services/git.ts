/** Git 能力的同源 API，供公共设置和独立工作区入口共用。Go 负责程序发现、安装和目录校验。
 * @example
 * import { readGit } from '@/services/git'
 * const git = await readGit(new AbortController().signal, savedWorkspace.id)
 */
import { Method, object, request } from './local-request'

/** 本机 Git 实际检测结果。 */
export enum GitAvailability {
  /** 已执行并取得版本。 */ Available = 'available',
  /** 本机服务尚未找到可用 Git。 */ Missing = 'missing',
  /** Git 无法启动或无法识别。 */ CheckFailed = 'check-failed'
}

/** 已登记项目的 worktree 准备情况。 */
export enum GitRepositoryState {
  /** 有基准提交且可查询 worktree。 */ Ready = 'ready',
  /** 登记目录已失效。 */ DirectoryUnavailable = 'directory-unavailable',
  /** 目录不在可工作的 Git 检出内。 */ NotRepository = 'not-repository',
  /** 仓库尚无基准提交。 */ NoCommit = 'no-commit',
  /** Git 无法验证仓库。 */ CheckFailed = 'check-failed'
}

/** 平台安装操作的阶段。 */
export enum GitInstallPhase {
  /** 正在启动或运行安装器。 */ Installing = 'installing',
  /** 已发起系统安装，等待实际就绪。 */ WaitingSystem = 'waiting-system',
  /** 已经复检确认可用。 */ Installed = 'installed',
  /** 安装、等待或复检失败。 */ Failed = 'failed'
}

/** 最近一次安装结果，由本机 Go 服务保存到进程退出。 */
export interface GitInstallation {
  /** 当前状态，已完成与失败为终态。 */ phase: GitInstallPhase
  /** 进度或说明，空串表示无需提示。 */ message: string
}

/** Go 探测后的本机及所选项目状态。 */
export interface GitView {
  /** 进程当前能确认的 Git 状态。 */ status: GitAvailability
  /** Git 程序路径，未找到时为空串。 */ path: string
  /** Git 版本，未核验时为空串。 */ version: string
  /** 当前已登记项目的结果，未检查时省略。 */ repository?: GitRepositoryState
  /** 已登记目录位于检出本地分支的独立 worktree。 */ linkedWorktree: boolean
  /** 当前平台可从工作台发起安装。 */ canInstall: boolean
  /** 当前进程的最近安装状态。 */ installation?: GitInstallation
}

/** 校验后台安装快照并规范化可选提示。
 * @param raw Go 返回的未知结构。
 * @returns 已识别的后台安装状态。
 * @throws 阶段未知或提示类型异常。
 */
function installation(raw: unknown): GitInstallation {
  const data = object(raw)
  const phase = Object.values(GitInstallPhase).find((value) => value === data?.phase)
  if (!phase || (data?.message !== undefined && typeof data.message !== 'string')) {
    throw new Error('本机服务返回了无法识别的 Git 安装状态')
  }
  return { phase, message: data?.message ?? '' }
}

/** 读取 Git 能力，并根据已登记项目身份附加仓库检查。
 * @param signal 关闭界面或更换项目时取消请求。
 * @param workspaceId 省略时仅读取本机 Git 状态。
 * @returns 已校验的 Git 检查结果和安装快照。
 * @throws 请求失败、取消或响应字段不受支持。
 */
export async function readGit(signal: AbortSignal, workspaceId?: string): Promise<GitView> {
  const path = workspaceId
    ? `/api/v1/settings/workspaces/${encodeURIComponent(workspaceId)}/git`
    : '/api/v1/settings/git'
  const data = object(await request(path, Method.Get, signal))
  const status = Object.values(GitAvailability).find((value) => value === data?.status)
  const repository = Object.values(GitRepositoryState).find((value) => value === data?.repository)
  if (
    !status ||
    typeof data?.canInstall !== 'boolean' ||
    (data.path !== undefined && typeof data.path !== 'string') ||
    (data.version !== undefined && typeof data.version !== 'string') ||
    (data.linkedWorktree !== undefined && typeof data.linkedWorktree !== 'boolean') ||
    (data.repository !== undefined && !repository)
  ) {
    throw new Error('本机服务返回了无法识别的 Git 检查结果')
  }
  return {
    status,
    path: data.path ?? '',
    version: data.version ?? '',
    repository,
    linkedWorktree: data.linkedWorktree === true,
    canInstall: data.canInstall,
    installation: data.installation === undefined ? undefined : installation(data.installation)
  }
}

/** 用户确认后发起平台安装；取消等待不撤销 Go 已登记的安装。
 * @param signal 当前页面的请求取消信号。
 * @returns 已登记的安装状态。
 * @throws 未受理、连接失败、取消或回执格式错误。
 */
export async function installGit(signal: AbortSignal): Promise<GitInstallation> {
  return installation(await request('/api/v1/settings/git/install', Method.Post, signal, {}))
}
