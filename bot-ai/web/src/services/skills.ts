/** 个人 Skill 库及 Agent 创建流客户端。目录名称由 Go 验证，调用方管理取消信号。
 * @example
 * import { readSkills, readSkill } from '@/services/skills'
 * const skills = await readSkills(signal)
 * if (skills[0]) await readSkill(skills[0].id, signal)
 */
import { Method, object, request } from './local-request'
import { ChatEventKind, postChatStream } from './chat'
import { BotTurnState } from '@/pages/bot/types'
import type { AIConnectionChoice } from './ai-runtime'

/** 已持久化或预览的来源。 */
export enum SkillSource {
  /** 用户从浏览器明确选定的目录。 */ Imported = 'imported',
  /** 当前 Agent 生成的文件。 */ Agent = 'agent'
}

/** 创建任务发往 Go 的两种提示词策略。 */
export enum SkillAction {
  /** 根据上下文提问或确认就绪。 */ Clarify = 'clarify',
  /** 依据核对结果生成完整文件。 */ Generate = 'generate'
}

/** 列表、详情和发布共用的技能元数据。 */
export interface SkillSummary {
  /** 小写 ASCII 目录名。 */ id: string
  /** Markdown 标题或元数据名称。 */ name: string
  /** 技能用途，未提供时为空。 */ description: string
  /** 生成或导入来源。 */ source: SkillSource
  /** 文件修改时间，Unix 毫秒，预览为 0。 */ updatedAt: number
  /** 写入时验证的主文件版本，预览为空。 */ revision: string
}

/** 带可访问文件清单的技能详情。 */
export interface SkillDetail extends SkillSummary {
  /** 根目录下所有可浏览相对路径，主文件优先。 */ files: string[]
}

/** 用户明确授权目录或 Agent 生成产物的发布载荷。 */
export interface SkillPackage {
  /** 目录名和冲突时选择的替代名。 */ id: string
  /** 来源决定列表徽标。 */ source: SkillSource
  /** 待校验文件，保留原字节。 */
  files: {
    /** 以斜杠分隔的相对路径。 */ path: string
    /** 标准 Base64 内容，允许空文件。 */ data: string
  }[]
}

/** 同一个 Skill 任务的真实对话轮次。 */
export interface SkillExchange {
  /** 用户消息。 */ input: string
  /** Agent 的问题或摘要，未完成为空。 */ reply: string
}

/** 本机接口根路径。 */
const endpoint = '/api/v1/settings/skills'
/** Skill 入口文件名及编辑目标。 */
export const skillMainFile = 'SKILL.md'
/** Go 接受的原始目录大小上限，单位字节。 */
export const skillMaxBytes = 8 * 1024 * 1024
/** Go 接受的普通文件数量上限。 */
export const skillMaxFiles = 128

/** 校验技能摘要的公开字段。
 * @param raw 未验证的 Go 响应。
 * @returns 公共摘要。
 * @throws 服务器字段或来源未知。
 */
function decodeSummary(raw: unknown): SkillSummary {
  const value = object(raw)
  if (
    typeof value?.id !== 'string' ||
    typeof value.name !== 'string' ||
    typeof value.description !== 'string' ||
    typeof value.revision !== 'string' ||
    typeof value.updatedAt !== 'number' ||
    (value.source !== SkillSource.Agent && value.source !== SkillSource.Imported)
  )
    throw new Error('Skill 信息格式无效')
  return {
    id: value.id,
    name: value.name,
    description: value.description,
    revision: value.revision,
    updatedAt: value.updatedAt,
    source: value.source
  }
}

/** 校验详情及相对文件路径的传输形式。
 * @param raw 未验证的 Go 响应。
 * @returns 元数据和文件列表。
 * @throws 服务器响应字段无效。
 */
function decodeDetail(raw: unknown): SkillDetail {
  const files = object(raw)?.files
  if (!Array.isArray(files) || !files.every((item): item is string => typeof item === 'string'))
    throw new Error('Skill 文件列表无效')
  return { ...decodeSummary(raw), files }
}

/** 读取个人库。
 * @param signal 页面读取的取消信号。
 * @returns 按修改时间排序的列表。
 * @throws 请求被取消、失败或响应无效。
 */
export async function readSkills(signal: AbortSignal): Promise<SkillSummary[]> {
  const result = await request(endpoint, Method.Get, signal)
  if (!Array.isArray(result)) throw new Error('Skill 列表格式无效')
  return result.map(decodeSummary)
}

/** 读取指定技能及文件列表。
 * @param id Go 返回的目录标识。
 * @param signal 详情读取的取消信号。
 * @returns 最新详情和修订。
 * @throws 资源不存在、请求失败或响应无效。
 */
export async function readSkill(id: string, signal: AbortSignal): Promise<SkillDetail> {
  return decodeDetail(await request(endpoint + '/' + encodeURIComponent(id), Method.Get, signal))
}

/** 校验用户选定或生成的目录，不改变已保存清单。
 * @param pack 待校验的整包数据。
 * @param signal 预览读取的取消信号。
 * @returns 以实际文件计算的元数据。
 * @throws 目录校验或请求失败。
 */
export async function previewSkill(pack: SkillPackage, signal: AbortSignal): Promise<SkillDetail> {
  return decodeDetail(await request(endpoint + '/preview', Method.Post, signal, pack, 20_000))
}

/** 发布新技能，同名目录由 Go 拒绝覆盖。
 * @param pack 已通过核对或导入确认的目录。
 * @param signal 调用方取消信号。
 * @returns 已保存技能详情。
 * @throws 校验、同名冲突或写入失败。
 */
export async function publishSkill(pack: SkillPackage, signal: AbortSignal): Promise<SkillDetail> {
  return decodeDetail(await request(endpoint, Method.Post, signal, pack, 20_000))
}

/** 生成同源文件地址。
 * @param id 技能目录标识。
 * @param file 相对文件路径。
 * @returns 已编码的接口地址。
 */
export function skillFileUrl(id: string, file: string): string {
  return endpoint + '/' + encodeURIComponent(id) + '/file?' + new URLSearchParams({ path: file })
}

/** 读取公开文件内容，二进制返回空值。
 * @param id 已保存的技能标识。
 * @param file 已登记的相对路径。
 * @param signal 当前文件读取的取消信号。
 * @param raw 为 true 时保留 Markdown 首部元数据，用于编辑。
 * @returns 可预览文本或 undefined。
 * @throws 读取、取消或协议出错。
 */
export async function readSkillFile(
  id: string,
  file: string,
  signal: AbortSignal,
  raw = false
): Promise<string | undefined> {
  const data = object(
    await request(skillFileUrl(id, file) + (raw ? '&raw=1' : ''), Method.Get, signal)
  )
  if (!data || (data.text !== undefined && typeof data.text !== 'string'))
    throw new Error('文件响应无效')
  return data.text
}

/** 按读到的修订保存 SKILL.md。
 * @param skill 已读取的技能标识和原修订。
 * @param text 最新完整 Markdown。
 * @param signal 请求生命周期。
 * @returns 服务端已原子替换主文件。
 * @throws 校验、并发修订冲突或写入失败。
 */
export async function editSkill(
  skill: SkillSummary,
  text: string,
  signal: AbortSignal
): Promise<void> {
  await request(endpoint + '/' + encodeURIComponent(skill.id), Method.Put, signal, {
    revision: skill.revision,
    text
  })
}

/** 按读到的修订删除技能和附带文件。
 * @param skill 用户已确认的目标及修订。
 * @param signal 请求生命周期。
 * @returns 文件库已移除该技能。
 * @throws 修订冲突或删除失败。
 */
export async function deleteSkill(skill: SkillSummary, signal: AbortSignal): Promise<void> {
  await request(endpoint + '/' + encodeURIComponent(skill.id), Method.Delete, signal, {
    revision: skill.revision
  })
}

/** 复用工作台的严格流协议请求选定 Agent，返回该轮完整正文。
 * @param taskId 本次创建任务的 UUID，同一任务多轮保持不变。
 * @param connection 用户实际配置并选中的 Agent。
 * @param action 本轮提示词策略。
 * @param history 已核对和待回答的对话历史。
 * @param signal 页面实例资源释放信号。
 * @param onText 交付逐步拼合的累计内容，用于澄清阶段显示。
 * @returns 本轮完整模型输出。
 * @throws 连接、响应、模型失败或取消。
 */
export async function runSkillTurn(
  taskId: string,
  connection: AIConnectionChoice,
  action: SkillAction,
  history: SkillExchange[],
  signal: AbortSignal,
  onText?: (text: string) => void
): Promise<string> {
  let text = ''
  const state = await postChatStream(
    endpoint + '/author/' + encodeURIComponent(taskId),
    {
      id: crypto.randomUUID(),
      provider: connection.provider,
      connectionId: connection.id,
      action,
      history
    },
    signal,
    (event) => {
      if (event.kind !== ChatEventKind.Delta) return
      text += event.text
      onText?.(text)
    },
    1
  )
  if (state !== BotTurnState.Completed || !text.trim())
    throw new Error('Agent 未完成本轮，请重试。')
  return text
}

/** 编码文件原字节，分块避免大文件转换超过调用栈限制。
 * @param bytes 浏览器已读取的文件字节。
 * @returns 标准带填充的 Base64 字符串。
 */
export function skillFileData(bytes: Uint8Array): string {
  // 每块长度可被 3 整除，拼接时只有最后一块可能产生填充。
  const chunk = 24_576
  const encoded: string[] = []
  for (let offset = 0; offset < bytes.length; offset += chunk)
    encoded.push(btoa(String.fromCharCode(...bytes.subarray(offset, offset + chunk))))
  return encoded.join('')
}
