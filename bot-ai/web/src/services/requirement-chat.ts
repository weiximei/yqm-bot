/** AI 测试项目内的需求会话接口。写请求沿用本机同源校验，后台分析独立于当前页面。
 * @example
 * import { requirementChat } from '@/services/requirement-chat'
 * const history = await requirementChat.list(projectId, signal)
 */
import { Method, request } from './local-request'
import { array, choice, integer, record, string } from './testing'
import { TestCaseDraftField, type TestCaseDraftGap } from './testing-types'
import { isEffort, type AIPreferences } from './workbench-settings'

/** 章节或回答的持久处理进度。 */
export enum RequirementProgress {
  /** 已接收并等待处理。 */ Queued = 'queued',
  /** 已结算。 */ Ready = 'ready',
  /** 本项失败。 */ Failed = 'failed'
}

/** 测试点的业务确认状态。 */
export enum RequirementPointState {
  /** 有明确候选预期。 */ Candidate = 'candidate',
  /** 需继续澄清。 */ Clarify = 'clarify',
  /** 用户确认，可以生成。 */ Confirmed = 'confirmed'
}

/** 测试点的用例核对状态。 */
export enum RequirementResult {
  /** 未提交生成。 */ None = 'none',
  /** 排队生成或核对。 */ Generating = 'generating',
  /** 已复用现有用例。 */ Existing = 'existing',
  /** 已保存草稿。 */ Draft = 'draft',
  /** 草稿有缺项。 */ Incomplete = 'incomplete',
  /** 失败且可单项重试。 */ Failed = 'failed'
}

/** 文件内容及来源预览的类别。 */
export enum RequirementSourceKind {
  /** 可按行定位的文本。 */ Text = 'text',
  /** 原型图片。 */ Image = 'image'
}

/** 会话列表中可安全读取的索引。 */
export interface RequirementSummary {
  /** Go 分配的稳定 ID。 */ id: string
  /** 文件或正文生成的标题。 */ title: string
  /** 保存时的 ISO 时间。 */ updated: string
  /** 归属项目。 */ projectId: string
  /** 已关联的开发任务。 */ taskId?: string
}

/** 人员的真实提交及回复处理状态。 */
export interface RequirementMessage {
  /** 幂等消息身份。 */ id: string
  /** 用户原话。 */ text: string
  /** 指向的测试点，空表示资料提交。 */ replyTo?: string
  /** 已保存的原件 ID。 */ sourceIds: string[]
  /** 毫秒级提交时间。 */ created: number
  /** 最近状态。 */ progress: RequirementProgress
  /** 可公开失败提示。 */ error?: string
}

/** 被用户指定的文件或粘贴的需求正文。 */
export interface RequirementSource {
  /** 会话内文件身份。 */ id: string
  /** 所属提交。 */ messageId: string
  /** 用户选择的文件名。 */ name: string
  /** 已校验的媒体类别。 */ kind: RequirementSourceKind
  /** 无法登记时的原因。 */ error?: string
}

/** 可单独重试的原文分段。 */
export interface RequirementSection {
  /** 分段身份。 */ id: string
  /** 原件身份。 */ sourceId: string
  /** 标题或分段名称。 */ title: string
  /** 原文起始行，从一开始，图片为零。 */ line: number
  /** 最近保存的分析进度。 */ progress: RequirementProgress
  /** 分析失败的公开原因。 */ error?: string
}

/** 可追溯到章节、确认与用例的测试点。 */
export interface RequirementPoint {
  /** 跨入口保持稳定的测试点。 */ id: string
  /** 规则所在分段。 */ sectionId: string
  /** 测试点名称。 */ title: string
  /** 业务模块。 */ module?: string
  /** 原话或图片可见内容。 */ evidence: string
  /** 原件起始行，图片为零。 */ line: number
  /** 候选或已确认预期。 */ expected: string
  /** 本轮具体需要补充的问题。 */ question?: string
  /** 用户确认状态。 */ state: RequirementPointState
  /** 本轮用户回复。 */ replyId?: string
  /** 被采纳的用户回复。 */ confirmationId?: string
  /** 需要一起核对的冲突测试点。 */ conflictPointId?: string
  /** 后台生成结果。 */ result: RequirementResult
  /** 失败或待补齐的当前原因。 */ resultHint?: string
  /** 已保存草稿实际缺少的字段。 */ draftGaps?: TestCaseDraftGap[]
  /** 用例或提案 ID。 */ assetId?: string
  /** 已保存的用例名称。 */ assetName?: string
  /** 修订前的原用例。 */ priorAssetId?: string
  /** 本次规则更正前的验收预期。 */ priorExpected?: string
  /** 业务规则版本，独立会话提交生成后由任务核对维护。 */ ruleRevision?: number
  /** 外部工作台的确认原话。 */ correctionSource?: string
  /** 外部确认所在工作台，空表示本会话。 */ correctionKind?: string
  /** 外部确认所在窗口。 */ correctionSession?: string
  /** 外部确认的具体消息 ID，手工补录时为空。 */ correctionMessage?: string
}

/** 本次需求操作所用的受限连接及可选的会话覆盖。 */
export interface RequirementModelSelection {
  /** 内置品牌或命名连接 ID，空串跟随工作台默认连接。 */ connection: string
  /** 选中连接的显式模型和档位，省略时使用该连接保存的偏好。 */ preferences?: AIPreferences
}

/** 需求会话当前快照，分析进度和结果由 Go 持久化。 */
export interface RequirementSession extends RequirementSummary, RequirementModelSelection {
  /** 用于确认和生成时的乐观版本。 */ revision: number
  /** 用户实际提交的消息。 */ messages: RequirementMessage[]
  /** 保存及逐项失败的文件。 */ sources: RequirementSource[]
  /** 实际分析分段。 */ sections: RequirementSection[]
  /** 确认可回溯的测试点。 */ points: RequirementPoint[]
}

/** 一次资料或回答提交，文件内容由异步文件读取器编码。 */
export interface RequirementSubmission extends RequirementModelSelection {
  /** 稳定提交 ID，网络失败可复用。 */ id: string
  /** 用户输入。 */ text: string
  /** 可选的回复测试点。 */ replyTo: string
  /** 用户明确选取的文件。 */ attachments: Array<{
    /** 文件名。 */ name: string
    /** Base64 编码的原始字节。 */ data: string
  }>
}

/**
 * 校验可缺省的字符串。
 * @param value 待校验的字段。
 * @returns 仅允许字符串或缺省。
 */
const optionalText = (value: unknown): boolean => value === undefined || string(value)

/**
 * 校验可缺省的版本或行号。
 * @param value 待校验的字段。
 * @returns 仅允许非负整数或缺省。
 */
const optionalInteger = (value: unknown): boolean => value === undefined || integer(value)

/** 校验旧会话可省略的模型偏好快照。
 * @param value Go 返回的模型和档位字段。
 * @returns 缺省或包含两个原始字符串时有效。
 */
function optionalPreferences(value: unknown): boolean {
  return value === undefined || record({ model: string, effort: isEffort })(value)
}

/** 列表和单会话共用的索引字段。 */
const summary = {
  id: string,
  projectId: string,
  title: string,
  updated: string,
  taskId: optionalText
}
/** 校验会话与其中的全部界面输入。 */
const session = record({
  ...summary,
  revision: integer,
  connection: string,
  preferences: optionalPreferences,
  messages: array(
    record({
      id: string,
      text: string,
      replyTo: optionalText,
      sourceIds: array(string),
      created: integer,
      progress: choice(RequirementProgress),
      error: optionalText
    })
  ),
  sources: array(
    record({
      id: string,
      messageId: string,
      name: string,
      kind: choice(RequirementSourceKind),
      error: optionalText
    })
  ),
  sections: array(
    record({
      id: string,
      sourceId: string,
      title: string,
      line: integer,
      progress: choice(RequirementProgress),
      error: optionalText
    })
  ),
  points: array(
    record({
      id: string,
      sectionId: string,
      title: string,
      module: optionalText,
      evidence: string,
      line: integer,
      expected: string,
      question: optionalText,
      state: choice(RequirementPointState),
      replyId: optionalText,
      confirmationId: optionalText,
      conflictPointId: optionalText,
      result: choice(RequirementResult),
      resultHint: optionalText,
      draftGaps: (value) =>
        value === undefined ||
        array(record({ step: integer, field: choice(TestCaseDraftField) }))(value),
      assetId: optionalText,
      assetName: optionalText,
      priorAssetId: optionalText,
      priorExpected: optionalText,
      ruleRevision: optionalInteger,
      correctionSource: optionalText,
      correctionKind: optionalText,
      correctionSession: optionalText,
      correctionMessage: optionalText
    })
  )
})
/** 会话列表仅含可显示索引。 */
const sessions = array(record(summary))

/**
 * 构造已编码的同源会话地址。
 * @param projectId 归属测试项目。
 * @param id 可选会话身份。
 * @returns 查询列表或单一会话的地址。
 */
function endpoint(projectId: string, id?: string): string {
  const project = `/api/v1/testing/projects/${encodeURIComponent(projectId)}/requirement-chats`
  return id ? `${project}/${encodeURIComponent(id)}` : project
}

/**
 * 请求并校验 Go 响应。
 * @param path 同源路径。
 * @param method HTTP 方法。
 * @param signal 页面取消信号。
 * @param validate 预期 JSON 结构。
 * @param body 可选请求数据。
 * @returns 已通过校验的服务快照。
 * @throws 本机请求失败、取消或遇到未知响应结构。
 */
async function checked<T>(
  path: string,
  method: Method,
  signal: AbortSignal,
  validate: (value: unknown) => boolean,
  body?: object
): Promise<T> {
  const value = await request(path, method, signal, body, 15000)
  if (!validate(value)) throw new Error('本机测试服务返回的需求会话格式无效。')
  return value as T
}

/** 项目内的需求会话读写，不等待后台分析完成。 */
export const requirementChat = {
  /**
   * 读取项目最近的会话历史。
   * @param project 归属项目。
   * @param signal 页面取消信号。
   * @returns 会话列表。网络失败时拒绝。
   */
  list: (project: string, signal: AbortSignal) =>
    checked<RequirementSummary[]>(endpoint(project), Method.Get, signal, sessions),
  /**
   * 新建独立会话。
   * @param project 归属项目。
   * @param signal 页面取消信号。
   * @returns 已持久化的新会话。网络失败时拒绝。
   */
  create: (project: string, signal: AbortSignal) =>
    checked<RequirementSession>(endpoint(project), Method.Post, signal, session, {}),
  /**
   * 读取已保存的会话和关联规则。
   * @param project 归属项目。
   * @param id 目标会话。
   * @param signal 页面取消信号。
   * @returns 最近快照。网络失败时拒绝。
   */
  get: (project: string, id: string, signal: AbortSignal) =>
    checked<RequirementSession>(endpoint(project, id), Method.Get, signal, session),
  /**
   * 接收完整资料或用户回答。
   * @param project 归属项目。
   * @param id 目标会话。
   * @param input 本次明确提交的数据。
   * @param signal 页面取消信号。
   * @returns 受理后的快照。失败时拒绝并保留用户输入。
   */
  submit: (project: string, id: string, input: RequirementSubmission, signal: AbortSignal) =>
    checked<RequirementSession>(
      `${endpoint(project, id)}/messages`,
      Method.Post,
      signal,
      session,
      input
    ),
  /**
   * 重试失败章节或回复。
   * @param project 归属项目。
   * @param id 目标会话。
   * @param item 失败项 ID。
   * @param model 本轮受限连接和可选偏好，空连接跟随工作台默认。
   * @param signal 页面取消信号。
   * @returns 入队后的快照。项状态已更新时拒绝。
   */
  retry: (
    project: string,
    id: string,
    item: string,
    model: RequirementModelSelection,
    signal: AbortSignal
  ) =>
    checked<RequirementSession>(
      `${endpoint(project, id)}/retry/${encodeURIComponent(item)}`,
      Method.Post,
      signal,
      session,
      model
    ),
  /**
   * 确认已核对的规则选择。
   * @param project 归属项目。
   * @param id 目标会话。
   * @param revision 用户看到的版本。
   * @param ids 用户明确选择的测试点。
   * @param signal 页面取消信号。
   * @returns 确认后的快照。旧修订时拒绝。
   */
  confirm: (project: string, id: string, revision: number, ids: string[], signal: AbortSignal) =>
    checked<RequirementSession>(`${endpoint(project, id)}/confirm`, Method.Post, signal, session, {
      revision,
      ids
    }),
  /**
   * 批量生成已确认的测试点。
   * @param project 归属项目。
   * @param id 目标会话。
   * @param revision 用户看到的版本。
   * @param ids 用户明确选择的测试点。
   * @param model 本轮受限连接和可选偏好，空连接跟随工作台默认。
   * @param signal 页面取消信号。
   * @returns 入队后的快照。旧修订时拒绝。
   */
  generate: (
    project: string,
    id: string,
    revision: number,
    ids: string[],
    model: RequirementModelSelection,
    signal: AbortSignal
  ) =>
    checked<RequirementSession>(`${endpoint(project, id)}/generate`, Method.Post, signal, session, {
      revision,
      ids,
      ...model
    }),
  /**
   * 创建并原子关联同项目任务。
   * @param project 当前项目。
   * @param id 会话身份。
   * @param name 新任务名称。
   * @param environmentId 已登记的环境。
   * @param signal 取消信号。
   * @returns 已关联会话，环境未知或生成中拒绝。
   */
  createTask: (
    project: string,
    id: string,
    name: string,
    environmentId: string,
    signal: AbortSignal
  ) =>
    checked<RequirementSession>(`${endpoint(project, id)}/task`, Method.Put, signal, session, {
      name,
      environmentId
    }),
  /**
   * 关联同项目开发任务。
   * @param project 归属项目。
   * @param id 目标会话。
   * @param taskId 已存在的开发任务。
   * @param signal 页面取消信号。
   * @returns 关联后的快照。任务不匹配或正在生成时拒绝。
   */
  link: (project: string, id: string, taskId: string, signal: AbortSignal) =>
    checked<RequirementSession>(`${endpoint(project, id)}/task`, Method.Put, signal, session, {
      taskId
    }),
  /**
   * 将已复核的建议稿保存为原用例的新版本。
   * @param project 归属项目。
   * @param id 目标会话。
   * @param point 目标规则。
   * @param ruleRevision 复核时的规则版本。
   * @param draftRevision 复核时的草稿修订。
   * @param signal 页面取消信号。
   * @returns 最新会话。版本变化或草稿待补齐时拒绝。
   */
  apply: (
    project: string,
    id: string,
    point: string,
    ruleRevision: number,
    draftRevision: number,
    signal: AbortSignal
  ) =>
    checked<RequirementSession>(
      `${endpoint(project, id)}/points/${encodeURIComponent(point)}/apply`,
      Method.Post,
      signal,
      session,
      { ruleRevision, draftRevision }
    ),
  /**
   * 构造图片预览、文本读取及下载共用的同源地址。
   * @param project 归属项目。
   * @param id 目标会话。
   * @param source 资料身份。
   * @returns 服务验证过归属的只读文件路径。
   */
  sourceURL: (project: string, id: string, source: string) =>
    `${endpoint(project, id)}/sources/${encodeURIComponent(source)}`
}
