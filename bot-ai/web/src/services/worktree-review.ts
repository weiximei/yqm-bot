/** Agent 与 Bot 可共用的本机 worktree 审查接口。确认载荷保留用户看过的提交。
 * @example
 * import { readWorktreeReview } from '@/services/worktree-review'
 * const review = await readWorktreeReview(source.id, target.id, controller.signal)
 */
import { Method, object, request } from './local-request'
import { readReviewLines, type ReviewLine } from './worktree-comments'

/** Git 审查和合并回执状态。 */
export enum WorktreeReviewState {
  /** 待用户确认。 */ Pending = 'pending-review',
  /** 源有改动或在途操作。 */ SourceDirty = 'source-dirty',
  /** 目标有改动或在途操作。 */ TargetDirty = 'target-dirty',
  /** 源或目标仍有工作台任务或终端。 */ InUse = 'in-use',
  /** 目标已经包含源提交。 */ Merged = 'merged',
  /** 合并预检遇到冲突。 */ Conflict = 'conflict'
}

/** 分支检出的确认信息。 */
export interface WorktreeBranch {
  /** Git 检出根目录。 */ directory: string
  /** 本地分支名。 */ branch: string
  /** 当前完整提交 ID。 */ commit: string
}

/** 同仓库内可作为合并目标的已登记检出。 */
export interface WorktreeTarget extends WorktreeBranch {
  /** 本机登记身份。 */ id: string
}

/** Go 返回的审查、阻塞或合并结果。 */
export interface WorktreeReview {
  /** 当前状态。 */ state: WorktreeReviewState
  /** 源检出。 */ source: WorktreeBranch
  /** 目标检出。 */ target: WorktreeBranch
  /** 确认时回传的分支与目录绑定。 */ key: string
  /** 有界的已提交差异。 */ diff: string
  /** 修改前侧的真实 merge base，摘要或确认回执无 patch 时为空。 */ baseCommit: string
  /** 服务端核验的新增和删除行。 */ lines: ReviewLine[]
  /** 差异超过预览上限。 */ diffLimited: boolean
  /** Git 报告的冲突路径。 */ conflicts: string[]
}

/** 校验分支和提交字段。
 * @param raw Go 返回的分支字段。
 * @returns 可展示的分支数据。
 * @throws 响应字段未知。
 */
function readBranch(raw: unknown): WorktreeBranch {
  const value = object(raw)
  if (
    typeof value?.directory !== 'string' ||
    typeof value.branch !== 'string' ||
    typeof value.commit !== 'string'
  ) {
    throw new Error('本机服务返回了无法识别的 Git 分支')
  }
  return { directory: value.directory, branch: value.branch, commit: value.commit }
}

/** 校验审查结果，阻止未识别状态进入确认界面。
 * @param raw 未验证回执。
 * @returns 审查或合并的完整公开快照。
 * @throws 状态或字段无效。
 */
function readReview(raw: unknown): WorktreeReview {
  const value = object(raw)
  const state = Object.values(WorktreeReviewState).find((item) => item === value?.state)
  const conflicts: unknown = value?.conflicts ?? []
  if (
    !state ||
    typeof value?.key !== 'string' ||
    typeof value.diff !== 'string' ||
    typeof value.diffLimited !== 'boolean' ||
    !Array.isArray(conflicts) ||
    !conflicts.every((file): file is string => typeof file === 'string')
  ) {
    throw new Error('本机服务返回了无法识别的 Git 审查结果')
  }
  return {
    state,
    source: readBranch(value.source),
    target: readBranch(value.target),
    key: value.key,
    diff: value.diff,
    baseCommit: typeof value.baseCommit === 'string' ? value.baseCommit : '',
    lines: readReviewLines(value.lines),
    diffLimited: value.diffLimited,
    conflicts
  }
}

/** 列出源任务所在仓库的本地目标检出。
 * @param sourceId 源工作区身份。
 * @param signal 关闭审查或切换任务时取消。
 * @returns 真实目标分支及其路径。
 * @throws 目录无法核验或响应格式有误。
 */
export async function readWorktreeTargets(
  sourceId: string,
  signal: AbortSignal
): Promise<WorktreeTarget[]> {
  const url = `/api/v1/settings/workspaces/${encodeURIComponent(sourceId)}/git/targets`
  const raw = await request(url, Method.Get, signal, undefined, 15_000)
  if (!Array.isArray(raw)) throw new Error('无法读取本地目标分支')
  return raw.map((entry: unknown) => {
    const item = object(entry)
    if (typeof item?.id !== 'string') throw new Error('目标工作区身份无效')
    return { id: item.id, ...readBranch(item) }
  })
}

/** 读取源工作区与目标目录的审查内容。
 * @param sourceId 已登记独立工作区的编号。
 * @param targetId 已登记目标检出的编号。
 * @param signal 关闭或切换目标时取消请求。
 * @param summary 任务卡只请求状态和提交，省略差异。
 * @returns 只读审查快照。
 * @throws 请求失败或响应无效。
 */
export async function readWorktreeReview(
  sourceId: string,
  targetId: string,
  signal: AbortSignal,
  summary = false
): Promise<WorktreeReview> {
  const url = `/api/v1/settings/workspaces/${encodeURIComponent(sourceId)}/git/review?targetId=${encodeURIComponent(targetId)}${summary ? '&summary=true' : ''}`
  return readReview(await request(url, Method.Get, signal, undefined, 15_000))
}

/** 用户确认后提交已核验快照。浏览器取消只结束读取，后续可复检。
 * @param sourceId 已登记独立工作区的编号。
 * @param targetId 确认中的目标编号。
 * @param review 用户已查看的两个提交与分支。
 * @param signal 组件生命周期取消信号。
 * @returns 已合并、冲突或目标已变化前的阻塞结果。
 * @throws 请求失败、确认过期或响应无效。
 */
export async function confirmWorktreeMerge(
  sourceId: string,
  targetId: string,
  review: WorktreeReview,
  signal: AbortSignal
): Promise<WorktreeReview> {
  const url = `/api/v1/settings/workspaces/${encodeURIComponent(sourceId)}/git/merge`
  return readReview(
    await request(
      url,
      Method.Post,
      signal,
      {
        targetId,
        key: review.key,
        sourceCommit: review.source.commit,
        targetCommit: review.target.commit
      },
      40_000
    )
  )
}
