/** 逐行批注的同源接口。所有存储和接收身份由 Go 校验，浏览器取消仅停止等待。
 * @example
 * import { readReviewComments } from '@/services/worktree-comments'
 * const page = await readReviewComments({ sourceId, targetId }, controller.signal)
 */
import { Method, object, request } from './local-request'

/** 已提交变更的两侧。 */
export enum ReviewSide {
  /** 删除行所属的 merge base。 */ Before = 'before',
  /** 新增行所属的源提交。 */ After = 'after'
}

/** 审查历史在两份登记检出内共享。 */
export interface ReviewPair {
  /** 源任务工作区 UUID。 */ sourceId: string
  /** 目标检出 UUID。 */ targetId: string
}

/** 批注冻结时看到的 Git 快照。 */
export interface ReviewVersion {
  /** Git 检出与分支绑定。 */ key: string
  /** 新文件提交。 */ sourceCommit: string
  /** 比较目标提交。 */ targetCommit: string
  /** 旧文件的 merge base。 */ baseCommit: string
}

/** 可被核验的新增或删除行。 */
export interface ReviewAnchor {
  /** 选中侧的完整 Git 路径。 */ path: string
  /** 代码差异所在侧。 */ side: ReviewSide
  /** 从 1 开始的代码行号。 */ line: number
}

/** Go 由有界 patch 生成的行索引。 */
export interface ReviewLine extends ReviewAnchor {
  /** 0 基的 patch 行序。 */ patchIndex: number
  /** 文件列表中的路径，重命名时优先使用新路径。 */ displayPath: string
  /** 服务端采集的原始代码片段。 */ snippet: string
}

/** 一条已保存意见及其编辑版本。 */
export interface ReviewReference {
  /** 持久批注 UUID。 */ id: string
  /** 以 1 开始的修订。 */ revision: number
}

/** 真实执行入口。 */
export enum ReviewRecipientKind {
  /** 原 Agent 聊天。 */ Agent = 'agent',
  /** Bot 原会话或群回复成员。 */ Bot = 'bot',
  /** 原生终端。 */ Terminal = 'terminal',
  /** 无法确定执行入口，使用复制。 */ Clipboard = 'clipboard'
}

/** 从工作台入口记录的稳定身份。 */
export interface ReviewRecipient {
  /** 实际接收入口。 */ kind: ReviewRecipientKind
  /** 会话、Bot 或真实 PTY 的身份。 */ id?: string
  /** Bot 原会话。 */ conversationId?: string
  /** Bot 任务卡所挂的原回复。 */ replyId?: string
  /** 终端连接 ID 或固定品牌。 */ connection?: string
  /** 已归档的原生会话。 */ archiveId?: string
}

/** 原会话实际受理的回执。 */
export interface ReviewReceipt {
  /** 与原轮次相同的稳定 ID。 */ batchId: string
  /** 原会话的实际来源。 */ recipient: ReviewRecipient
  /** Agent 历史中本轮后一轮的排他游标。 */ before?: string
  /** Bot 本轮用户消息的显示序号。 */ sequence?: number
}

/** 跨工作台保留的逐行意见。 */
export interface ReviewComment extends ReviewReference {
  /** 已核验的 Git 比较版本。 */ version: ReviewVersion
  /** 当时明确选择的差异侧、路径及行号。 */ anchor: ReviewAnchor
  /** Git 提取的代码片段。 */ snippet: string
  /** 用户保存的纯文本。 */ text: string
  /** 用户是否已复核关闭。 */ resolved: boolean
  /** 实际发送成功后存在。 */ receipt?: ReviewReceipt
}

/** 有限的批注写入动作。 */
export enum ReviewCommentAction {
  /** 新建或更新。 */ Save = 'save',
  /** 删除未发送的意见。 */ Remove = 'remove',
  /** 标记已解决。 */ Resolve = 'resolve',
  /** 重新打开已解决的意见。 */ Reopen = 'reopen'
}

/** 写入一条新批注、编辑或改变复核状态。 */
export interface ReviewChange extends ReviewReference {
  /** 选择明确动作。 */ action: ReviewCommentAction
  /** 创建或编辑时为当前版本。 */ version?: ReviewVersion
  /** 创建或编辑时为所选位置。 */ anchor?: ReviewAnchor
  /** 创建或编辑时为用户填写的正文。 */ text?: string
}

/** 待预览的已选意见及不可变发送目标。 */
export interface ReviewSelection {
  /** 本批的重试 UUID。 */ id: string
  /** 本批共同的审查快照。 */ version: ReviewVersion
  /** 明确勾选的意见版本。 */ entries: ReviewReference[]
  /** 记录的原入口。 */ recipient: ReviewRecipient
}

/** 持久预览和原对话输入内容。 */
export interface ReviewBatch extends ReviewSelection {
  /** Go 根据快照生成的纯文本原文。 */ text: string
  /** 工作者所在源分支。 */ branch: string
  /** 已核验接收者名称。 */ name: string
  /** 原群聊名称，单聊省略。 */ groupName?: string
}

/** 单页历史。 */
export interface ReviewCommentPage {
  /** 此页中原始意见及回执。 */ items: ReviewComment[]
  /** 可读取更早记录的游标。 */ before?: number
}

/** 读取一个必需的服务端字符串。
 * @param value 未验证响应字段。
 * @returns 实际字符串。
 * @throws 字段类型不符。
 */
function string(value: unknown): string {
  if (typeof value !== 'string') throw new Error('批注响应中缺少文本字段')
  return value
}

/** 读取一个正整数。
 * @param value 服务端数值。
 * @param minimum 最小值，行号和版本从 1 开始。
 * @returns 可安全用于定位和比较的整数。
 * @throws 无效数值。
 */
function integer(value: unknown, minimum = 1): number {
  if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < minimum)
    throw new Error('批注响应中包含无效行号或修订')
  return value
}

/** 核对历史或 diff 返回的 Git 行侧。
 * @param raw JSON 行定位。
 * @returns 具有合法侧和行号的锚点。
 * @throws 响应不符合行定位契约。
 */
function anchor(raw: unknown): ReviewAnchor {
  const value = object(raw)
  const side = value?.side
  if (side !== ReviewSide.Before && side !== ReviewSide.After) throw new Error('无法识别批注差异侧')
  return { side, path: string(value?.path), line: integer(value?.line) }
}

/** 核对 diff 提供的权威锚点，省略字段表示该结果不含预览。
 * @param raw patch 行索引列表。
 * @returns 具备有效锚点的差异行。
 * @throws 索引无效。
 */
export function readReviewLines(raw: unknown): ReviewLine[] {
  if (raw === undefined) return []
  if (!Array.isArray(raw)) throw new Error('无法读取 Git 差异行')
  return raw.map((item: unknown) => {
    const value = object(item)
    return {
      ...anchor(value),
      patchIndex: integer(value?.patchIndex, 0),
      displayPath: string(value?.displayPath),
      snippet: string(value?.snippet)
    }
  })
}

/** 解析回执与预览中的比较版本。
 * @param raw Go 返回的版本对象。
 * @returns 四项版本身份。
 * @throws 缺少任意身份。
 */
function version(raw: unknown): ReviewVersion {
  const value = object(raw)
  return {
    key: string(value?.key),
    sourceCommit: string(value?.sourceCommit),
    targetCommit: string(value?.targetCommit),
    baseCommit: string(value?.baseCommit)
  }
}

/** 检查原入口，保留服务端已经核验的字段。
 * @param raw 未校验的入口描述。
 * @returns 可用于工作台导航的入口身份。
 * @throws 入口未知或字段无效。
 */
function recipient(raw: unknown): ReviewRecipient {
  const value = object(raw)
  const kind = Object.values(ReviewRecipientKind).find((item) => item === value?.kind)
  if (!kind) throw new Error('无法识别原会话入口')
  return {
    kind,
    id: string(value?.id ?? ''),
    conversationId: string(value?.conversationId ?? ''),
    replyId: string(value?.replyId ?? ''),
    connection: string(value?.connection ?? ''),
    archiveId: string(value?.archiveId ?? '')
  }
}

/** 检查实际新轮次的回执。
 * @param raw Go 返回的受理结果。
 * @returns 原会话及轮次。
 * @throws 结构无效。
 */
function receipt(raw: unknown): ReviewReceipt {
  const value = object(raw)
  return {
    batchId: string(value?.batchId),
    recipient: recipient(value?.recipient),
    before: value?.before === undefined ? undefined : string(value.before),
    sequence: value?.sequence === undefined ? undefined : integer(value.sequence)
  }
}

/** 检查列表、选择和暂存中共用的批注引用。
 * @param raw 未校验的记录。
 * @returns 批注 UUID 与修订。
 * @throws 响应不符合修订契约。
 */
function reference(raw: unknown): ReviewReference {
  const value = object(raw)
  return { id: string(value?.id), revision: integer(value?.revision) }
}

/** 安全解析已保存意见。
 * @param raw 未校验的 JSON。
 * @returns 可用于渲染的原始快照。
 * @throws 状态或定位不完整。
 */
function comment(raw: unknown): ReviewComment {
  const value = object(raw)
  if (typeof value?.resolved !== 'boolean') throw new Error('无法识别批注复核状态')
  return {
    ...reference(value),
    version: version(value.version),
    anchor: anchor(value.anchor),
    snippet: string(value.snippet),
    text: string(value.text),
    resolved: value.resolved,
    receipt: value.receipt === undefined ? undefined : receipt(value.receipt)
  }
}

/** 生成固定的同源 API 路径。
 * @param pair 源和目标登记身份。
 * @param suffix 固定子路由。
 * @param before 历史页游标。
 * @returns 查询路径。
 */
function endpoint(pair: ReviewPair, suffix = '', before?: number): string {
  const query = new URLSearchParams({ targetId: pair.targetId })
  if (before) query.set('before', String(before))
  return `/api/v1/settings/workspaces/${encodeURIComponent(pair.sourceId)}/git/comments${suffix}?${query}`
}

/** 读取工作区的批注历史，包括旧提交。
 * @param pair 当前检出配对。
 * @param signal 抽屉读请求的取消信号。
 * @param before 可选分页游标。
 * @returns 最新的意见和可能存在的下一页。
 * @throws 本机读取或响应验证失败。
 */
export async function readReviewComments(
  pair: ReviewPair,
  signal: AbortSignal,
  before?: number
): Promise<ReviewCommentPage> {
  const value = object(await request(endpoint(pair, '', before), Method.Get, signal))
  if (!Array.isArray(value?.items)) throw new Error('无法读取批注列表')
  return {
    items: value.items.map(comment),
    before: value.before === undefined ? undefined : integer(value.before)
  }
}

/** 保存一条明确的用户操作。
 * @param pair 源和目标登记身份。
 * @param change 版本约束及本次动作。
 * @param signal 离开当前审查时结束等待。
 * @returns 已持久化批注。
 * @throws 内容或版本无效，亦可能是请求失败。
 */
export async function changeReviewComment(
  pair: ReviewPair,
  change: ReviewChange,
  signal: AbortSignal
): Promise<ReviewComment> {
  return comment(await request(endpoint(pair), Method.Post, signal, change, 25_000))
}

/** 保存选中版本和服务端生成的原文供预览。
 * @param pair 源和目标登记身份。
 * @param selection 选中的意见和原入口。
 * @param signal 离开抽屉时取消等待。
 * @returns 已经冻结可交接的预览。
 * @throws 原会话或批注已变化，亦可能是请求失败。
 */
export async function previewReviewComments(
  pair: ReviewPair,
  selection: ReviewSelection,
  signal: AbortSignal
): Promise<ReviewBatch> {
  const value = object(
    await request(endpoint(pair, '/preview'), Method.Post, signal, selection, 25_000)
  )
  if (!Array.isArray(value?.entries)) throw new Error('无法读取批注预览')
  return {
    id: string(value.id),
    entries: value.entries.map(reference),
    version: version(value.version),
    recipient: recipient(value.recipient),
    text: string(value.text),
    branch: string(value.branch),
    name: string(value.name),
    groupName: value.groupName === undefined ? undefined : string(value.groupName)
  }
}

/** 把已经预览的批次送回唯一原会话，重试使用相同批次。
 * @param pair 源和目标登记身份。
 * @param id 持久批次 UUID。
 * @param signal 取消等待，已受理的轮次继续运行。
 * @returns 真实受理回执。
 * @throws 版本变化、原会话不可用或请求失败。
 */
export async function sendReviewComments(
  pair: ReviewPair,
  id: string,
  signal: AbortSignal
): Promise<ReviewReceipt> {
  return receipt(
    await request(
      endpoint(pair, `/${encodeURIComponent(id)}/send`),
      Method.Post,
      signal,
      undefined,
      40_000
    )
  )
}

/** 为差异行建立跨显示模式的稳定查找键。
 * @param value 已核验的原始 Git 行。
 * @returns 包含路径、方向及行号的稳定键。
 */
export function reviewLineKey(value: ReviewAnchor): string {
  return JSON.stringify([value.path, value.side, value.line])
}

/** 判断批注和当前审查是否属于同一比较。
 * @param original 原版本。
 * @param current 当前版本，读取前为空。
 * @returns 四项身份完全一致时为 true。
 */
export function sameReviewVersion(original: ReviewVersion, current?: ReviewVersion): boolean {
  return (
    !!current &&
    original.key === current.key &&
    original.sourceCommit === current.sourceCommit &&
    original.targetCommit === current.targetCommit &&
    original.baseCommit === current.baseCommit
  )
}

/** 查找任务清理前保存过批注的比较目标。
 * @param sourceId 原任务工作区的登记编号。
 * @param signal 历史弹窗关闭时取消等待。
 * @returns 持久批注存在的目标编号列表。
 * @throws 本机历史读取失败或字段无效。
 */
export async function readCommentTargets(sourceId: string, signal: AbortSignal): Promise<string[]> {
  const url = `/api/v1/settings/workspaces/${encodeURIComponent(sourceId)}/git/comments/targets`
  const raw = await request(url, Method.Get, signal)
  if (!Array.isArray(raw)) throw new Error('无法读取历史批注')
  return raw.map(string)
}
