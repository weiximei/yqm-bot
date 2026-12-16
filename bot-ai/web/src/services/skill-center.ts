/** 本地技能中心契约，Zod 核验服务响应，沿用本地请求层与调用者的取消信号。
 * @example
 * import { centerRead, targetList } from '@/services/skill-center'
 * const choices = await centerRead('/targets', targetList, new AbortController().signal)
 */
import { z } from 'zod'
import { ChatResourceOrigin } from './cli-skills'
import { Method, request } from './local-request'

/** 任务交付的原始领域，决定定位方式。 */
export enum TargetKind {
  /** 独立对话。 */ Bot = 'bot',
  /** 群对话。 */ Group = 'group',
  /** Agent 文字会话。 */ Agent = 'agent'
}
/** 本轮策略，省略表示兼容输入。 */
export enum SelectionMode {
  /** 手动选择已发布版本。 */ Explicit = 'explicit',
  /** 采用已展示的默认项。 */ Inherit = 'inherit',
  /** 本轮明确不用。 */ None = 'none'
}
/** 持久绑定方式。 */
export enum BindingMode {
  /** 仅手动可用。 */ Available = 'available',
  /** 只显示推荐。 */ Recommend = 'recommend',
  /** 预选，可移除。 */ Default = 'default',
  /** 当前范围拒绝。 */ Deny = 'deny'
}
/** 版本操作。 */
export enum ReleaseAction {
  /** 确认工作目录。 */ Publish = 'publish',
  /** 恢复指定历史快照。 */ Rollback = 'rollback',
  /** 恢复使用。 */ Enable = 'enable',
  /** 阻止新交付。 */ Disable = 'disable'
}
/** 本机用户的主观评价。 */
export enum SkillFeedback {
  /** 未评价。 */ Empty = '',
  /** 用户采纳。 */ Adopted = 'adopted',
  /** 需要纠正。 */ Corrected = 'corrected'
}
/** 交付终态与准备阶段。 */
export enum Delivery {
  /** 已选择。 */ Selected = 'selected',
  /** 已准备。 */ Prepared = 'prepared',
  /** 执行端已有响应。 */ Delivered = 'delivered',
  /** 准备失败。 */ Blocked = 'blocked',
  /** 准备中取消。 */ Cancelled = 'cancelled',
  /** 无法确认。 */ Unknown = 'unknown'
}
/** 公开的交付状态文案。 */
export const phases: Record<Delivery, string> = {
  [Delivery.Selected]: '已选择',
  [Delivery.Prepared]: '准备完成',
  [Delivery.Delivered]: '已交付',
  [Delivery.Blocked]: '已阻止',
  [Delivery.Cancelled]: '已取消',
  [Delivery.Unknown]: '交付未知'
}
/** 业务目标的最小身份。 */
export interface SkillTarget {
  /** 聊天所属 Bot 或 Agent 会话。 */ ownerId: string
  /** 群聊接收人。 */ memberId?: string
  /** 已有会话。 */ conversationId?: string
  /** Agent 文字会话。 */ agent?: boolean
}
/** 目标候选，由后端过滤归档与不可派发的终端。 */
export const targetList = z.array(
  z.object({
    /** 公开显示名称。 */ label: z.string(),
    /** 对话受理需要的身份。 */ target: z.object({
      /** 领域。 */ kind: z.enum(TargetKind),
      /** 所有者。 */ ownerId: z.string(),
      /** 群聊唯一成员。 */ memberIds: z.array(z.string()).length(1).optional(),
      /** 指定已有对话。 */ conversationId: z.string().optional(),
      /** 明确选择新 Agent 时沿用来源项目与连接。 */ newConversation: z.boolean().optional()
    })
  })
)
/** 发送时原样带入主对话的目标。 */
export type DispatchTarget = z.infer<typeof targetList>[number]['target']
/** 将派发对象转换为技能查询范围。
 * @param target 主对话候选。
 * @returns 服务端可重新核对的身份。
 */
export function skillTarget(target: DispatchTarget): SkillTarget {
  return {
    ownerId: target.ownerId,
    conversationId: target.conversationId,
    memberId: target.memberIds?.[0],
    agent: target.kind === TargetKind.Agent
  }
}
/** 传输引用仅含版本和目标，不带路径。 */
const reference = z.object({
  /** 系统包和个人包分别锁版。 */ origin: z.enum([
    ChatResourceOrigin.Platform,
    ChatResourceOrigin.Builtin
  ]),
  /** 技能稳定身份。 */ skillId: z.string(),
  /** 服务端已发布版本。 */ versionId: z.string(),
  /** 仅群聊需要。 */ memberId: z.string().optional()
})
/** 发送时锁定的选择。 */
export interface SkillSelection {
  /** 选择策略。 */ mode: SelectionMode
  /** 手选项，每位接收人最多一项。 */ items?: z.infer<typeof reference>[]
  /** 群内不同成员各自确认的预览。 */ memberPreviews?: Record<string, string>
  /** 预览指纹。 */ previewId?: string
}
/** 必需依赖，空串表示未声明。 */
const dependencies = z.object({
  /** 解释器名。 */ runtime: z.string(),
  /** 配置 ID 或旧平台引用。 */ mcp: z.string(),
  /** 必需工具，缺省不指定。 */ tool: z.string().default(''),
  /** 包内模板。 */ file: z.string()
})
/** 各聊天入口共享的策略结果。 */
export const skillCatalog = z.object({
  /** 对当前策略的确认。 */ previewId: z.string(),
  /** 有效绑定层级。 */ scopes: z.array(z.string()),
  /** 同级多个时要求显式选择。 */ defaults: z.array(reference),
  /** 公开候选。 */ items: z.array(
    reference.extend({
      /** 系统包稳定名。 */ packageId: z.string().optional(),
      /** 内置包版本。 */ packageVersion: z.string().optional(),
      /** 系统包声明和资源的完整摘要。 */ packageDigest: z.string().optional(),
      /** 公开名称。 */ name: z.string(),
      /** 用途说明。 */ description: z.string(),
      /** 工作目录名。 */ slug: z.string(),
      /** 适用规则。 */ mode: z.enum(BindingMode),
      /** 来源范围。 */ scope: z.string(),
      /** 禁用原因。 */ reason: z.string(),
      /** 版本依赖。 */ requires: dependencies
    })
  )
})
/** 完整包指纹和文件差异所需元数据，个人记录不含系统包标识。 */
const version = z.object({
  /** 系统包稳定名。 */ packageId: z.string().optional(),
  /** 内置包版本。 */ packageVersion: z.string().optional(),
  /** 系统包声明和资源的完整摘要。 */ packageDigest: z.string().optional(),
  /** 发布 ID。 */ versionId: z.string(),
  /** 包摘要。 */ bundleDigest: z.string(),
  /** 依赖。 */ requires: dependencies,
  /** 有序清单。 */ files: z.array(
    z.object({
      /** 包内相对路径。 */ path: z.string(),
      /** 是否目录。 */ directory: z.boolean(),
      /** 内容哈希。 */ hash: z.string(),
      /** 执行权限位。 */ mode: z.number(),
      /** 实际可执行标志。 */ executable: z.boolean()
    })
  )
})
/** 历史按最新发布优先。 */
export const versions = z.array(version)
/** 有效版本与工作区待发布差异。 */
export const indexSchema = z.array(
  version.extend({
    /** 旧响应未标注时按个人包读取。 */ origin: z
      .enum([ChatResourceOrigin.Platform, ChatResourceOrigin.Builtin])
      .default(ChatResourceOrigin.Platform),
    /** 只读主说明。 */ instructions: z.string().optional(),
    /** 公开标题，旧目录缺省时仅展示别名。 */ name: z.string().optional(),
    /** 兼容别名。 */ slug: z.string(),
    /** 稳定 ID。 */ skillId: z.string(),
    /** 停用标记。 */ enabled: z.boolean(),
    /** 完整包校验失败时禁止发布与配置。 */ invalid: z.boolean().optional(),
    /** 回滚时保留的不同工作副本，可再次发布。 */ retained: version.optional(),
    /** 待确认工作副本。 */ pending: version.optional()
  })
)
/** 每个范围独立并发控制。 */
export const policies = z.array(
  z.object({
    /** 适用范围。 */ scope: z.string(),
    /** 乐观锁。 */ revision: z.string(),
    /** 规则清单。 */ rules: z.array(
      z.object({
        /** 技能身份。 */ skillId: z.string(),
        /** 可选固定版本。 */ versionId: z.string().optional(),
        /** 默认或禁止等策略。 */ mode: z.enum(BindingMode)
      })
    )
  })
)
/** 用户可评价的交付历史。 */
export const uses = z.array(
  z.object({
    /** 调用 ID。 */ id: z.string(),
    /** 实际引用。 */ reference,
    /** 接收方身份。 */ target: z.object({
      /** 目标。 */ ownerId: z.string(),
      /** 可选群成员。 */ memberId: z.string().optional(),
      /** 原连接。 */ connection: z.string().optional()
    }),
    /** 实际交付阶段。 */ phase: z.enum(Delivery),
    /** 主观评价。 */ feedback: z.enum(SkillFeedback),
    /** 选择时间，Unix 毫秒。 */ time: z.number()
  })
)
/** 仅从本机服务读取，传入目标时按 POST 预检。
 * @param path 相对路径。
 * @param schema 预期响应。
 * @param signal 页面生命周期。
 * @param target 可选执行目标。
 * @returns 已验证的响应，失败时拒绝。
 * @throws 服务失败或字段不匹配。
 */
export async function centerRead<T>(
  path: string,
  schema: z.ZodType<T>,
  signal: AbortSignal,
  target?: SkillTarget
): Promise<T> {
  const value = await request(
    '/api/v2/skills' + path,
    target ? Method.Post : Method.Get,
    signal,
    target
  )
  const parsed = schema.safeParse(value)
  if (!parsed.success) throw new Error('技能中心数据已变化，请刷新')
  return parsed.data
}
/** 提交一次明确动作，失败时不自动重发。
 * @param path 相对接口路径。
 * @param body 由用户确认的字段。
 * @param signal 生命周期。
 * @returns 成功无响应体，冲突或失败时拒绝。
 * @throws 本机请求失败。
 */
export async function centerWrite(path: string, body: object, signal: AbortSignal): Promise<void> {
  await request(
    '/api/v2/skills' + path,
    path === '/bindings' ? Method.Put : Method.Post,
    signal,
    body
  )
}
